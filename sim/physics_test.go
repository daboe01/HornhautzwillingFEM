// Copyright © 2026 Prof. Dr. Daniel Böhringer, Klinik für Augenheilkunde, Universitätsklinikum Freiburg.
// Alle Rechte vorbehalten. Nur für Forschung sowie Aus- und Weiterbildung, kein Medizinprodukt.

package sim

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"hornhautzwilling/cornea"
	"hornhautzwilling/fem"
)

func build(t *testing.T, f func(c *cornea.Config)) (*cornea.Model, *cornea.Model) {
	t.Helper()
	c := cornea.Default()
	f(&c)
	m, err := cornea.Build(c)
	if err != nil {
		t.Fatal(err)
	}
	mp := m.Clone()
	if err := mp.ApplyInterventions(); err != nil {
		t.Fatal(err)
	}
	return m, mp
}

// Gesundes Auge: Topographie entspricht der Vorgabe, Apexhub bei Drucksteigerung plausibel.
func TestGesundesAuge(t *testing.T) {
	m, _ := build(t, func(c *cornea.Config) {})
	T := Topography(m, m.X)
	mean := (T.Ks + T.Kf) / 2
	if math.Abs(mean-43.5) > 0.6 || math.Abs(T.Cyl-0.5) > 0.3 {
		t.Fatalf("Sim-K %.2f, Zylinder %.2f – erwartet 43,5 / 0,5 dpt", mean, T.Cyl)
	}
	if math.Abs(T.CCT-545) > 20 {
		t.Fatalf("zentrale Dicke %.0f µm statt 545", T.CCT)
	}
}

// Goldmann: 520 µm → 15 mmHg (Kalibrierung). Gegen den intrakameralen Druck hängt der Messfehler kaum von der
// Dicke ab: Feltgen et al. 2001 (n = 73, 448–713 µm) 0,04 mmHg/10 µm, 95-%-KI −0,16 … +0,24; gesunde Augen in der
// Metaanalyse von Doughty & Zaman 2000 etwa 0,2 mmHg/10 µm.
func TestGATHornhautdicke(t *testing.T) {
	if testing.Short() {
		t.Skip("lang")
	}
	gat := func(cct float64) float64 {
		m, _ := build(t, func(c *cornea.Config) { c.Eye.AgeY = 40; c.Eye.CCTUm = cct; c.Eye.CylD = 0 })
		return GAT(m, m.X).IOP
	}
	g450, g520, g650 := gat(450), gat(520), gat(650)
	slope := (g650 - g450) / 20
	t.Logf("GAT: 450 µm %.1f, 520 µm %.1f, 650 µm %.1f mmHg; %.2f mmHg/10 µm", g450, g520, g650, slope)
	if math.Abs(g520-15) > 0.6 {
		t.Fatalf("Kalibrierung verloren: %.2f mmHg bei 520 µm", g520)
	}
	if slope < 0 || slope > 0.24 {
		t.Fatalf("Dickenabhängigkeit %.2f mmHg/10 µm außerhalb 0 … 0,24 (Feltgen 2001)", slope)
	}
}

// CXL nach ELZA-PACE am Keratokonus: Abflachung wie bei Frigelli et al. 2026 (3 Patienten: −1,50 … −1,76 dpt)
// und IOVS 2025 (17 Patienten: −1,38 ± 1,3 dpt klinisch, FEM −1,51 dpt).
func TestCXLFrigelli(t *testing.T) {
	m, mp := build(t, func(c *cornea.Config) {
		c.Eye.AgeY, c.Eye.KMeanD, c.Eye.CylD = 36, 45, 1.5
		c.Keratoconus.Enable, c.Keratoconus.Stage, c.Keratoconus.Alpha = true, 2.5, 2.36
		c.CXL.Enable, c.CXL.Protocol = true, "elza"
	})
	d := Topography(mp, mp.X).ZM3 - Topography(m, m.X).ZM3
	t.Logf("ΔKmaxZonalMean3 = %.2f dpt", d)
	if d > -1.0 || d < -2.2 {
		t.Fatalf("CXL-Abflachung %.2f dpt außerhalb −2,2 … −1,0", d)
	}
}

// Wirksamkeit der Protokolle: vordere Steifigkeit Dextran > Dresden > 30 mW/cm² (Lohmüller et al. 2025).
// Die Abflachung sättigt bei starker Versteifung (die vernetzte Kappe nähert sich ihrer spannungsfreien
// Form): 30 mW flacht weniger ab als Dresden, Dextran etwa gleich stark wie Dresden.
func TestCXLProtokolle(t *testing.T) {
	eff := func(p string) (float64, float64) {
		m, mp := build(t, func(c *cornea.Config) {
			c.Keratoconus.Enable = true
			c.CXL.Enable, c.CXL.Protocol = true, p
		})
		x, y := mp.CXLCenter()
		return Topography(mp, mp.X).ZM3 - Topography(m, m.X).ZM3, mp.AnteriorStiffRatio(x, y, 1.5)
	}
	dx, sx := eff("dextran")
	dr, sr := eff("dresden")
	a30, s30 := eff("acc30")
	t.Logf("ΔZM3: Dextran %.2f, Dresden %.2f, 30 mW %.2f dpt; vordere Steifigkeit ×%.1f/×%.1f/×%.1f", dx, dr, a30, sx, sr, s30)
	if !(sx > sr && sr > s30 && s30 > 1) {
		t.Fatal("Reihenfolge der Versteifung stimmt nicht")
	}
	if !(dr < a30 && a30 < 0 && math.Abs(dx-dr) < 0.25*math.Abs(dr)) {
		t.Fatal("Abflachung: 30 mW nicht schwächer als Dresden oder Dextran weit weg von Dresden")
	}
}

// Corvis: Normalauge im Bereich gesunder Augen (Li et al. 2022), nach CXL steifer.
func TestCorvisVorNachCXL(t *testing.T) {
	if testing.Short() {
		t.Skip("lang")
	}
	m, mp := build(t, func(c *cornea.Config) { c.Keratoconus.Enable = true; c.CXL.Enable = true })
	n, _ := build(t, func(c *cornea.Config) {})
	r := Corvis(n, n.X)
	t.Logf("normal: A1 %.2f ms, A2 %.2f ms, HC %.2f ms, DA %.3f mm, PD %.2f mm", r.A1T, r.A2T, r.HCT, r.DAmax, r.PD)
	if r.A1T < 7.0 || r.A1T > 7.9 || r.A2T < 20.5 || r.A2T > 23 || r.DAmax < 0.85 || r.DAmax > 1.25 {
		t.Fatal("Normalauge außerhalb des Normbereichs")
	}
	a, b := Corvis(m, m.X), Corvis(mp, mp.X)
	t.Logf("KC vor/nach CXL: A1 %.2f/%.2f ms, DA %.3f/%.3f mm, HC-Radius %.2f/%.2f mm", a.A1T, b.A1T, a.DAmax, b.DAmax, a.HCR, b.HCR)
	if !(b.A1T > a.A1T && b.DAmax < a.DAmax && b.HCR > a.HCR) {
		t.Fatal("nach CXL müsste die Hornhaut steifer reagieren (A1 später, DA kleiner, Radius größer)")
	}
}

// Corvis-IOP hängt von der Hornhautdicke ab, bIOP weniger.
func TestCorvisHornhautdicke(t *testing.T) {
	if testing.Short() {
		t.Skip("lang")
	}
	run := func(cct float64) *CorvisResult {
		m, _ := build(t, func(c *cornea.Config) { c.Eye.CCTUm = cct })
		return Corvis(m, m.X)
	}
	a, b := run(480), run(610)
	t.Logf("IOPnct %.1f → %.1f (%.1f mmHg/100 µm; Joda 2016: klinisch 3,06, FE etwa 3,4), bIOP %.1f → %.1f, Joda-korrigiert %.1f → %.1f mmHg (480 → 610 µm)",
		a.IOPnct, b.IOPnct, (b.IOPnct-a.IOPnct)/1.3, a.BIOP, b.BIOP, a.IOPJoda, b.IOPJoda)
	if sl := (b.IOPnct - a.IOPnct) / 1.3; sl < 1.5 || sl > 4.5 || math.Abs(b.BIOP-a.BIOP) > math.Abs(b.IOPnct-a.IOPnct)/2 {
		t.Fatal("Dickenabhängigkeit der Luftstoßtonometrie bzw. Korrektur unplausibel")
	}
}

// Nanoindentation: Spenderhornhaut wie Lohmüller 2025 (E_HZ bei 20 mmHg), Dresden-CXL erhöht E_HZ.
func TestNanoindentation(t *testing.T) {
	m, mp := build(t, func(c *cornea.Config) {
		c.Eye.AgeY, c.Eye.CCTUm, c.Eye.CylD = 75, 540, 0
		c.CXL.Enable, c.CXL.CenterOnCone = true, false
	})
	a, b := NanoIndent(m, m.X, 20, 0, 0), NanoIndent(mp, mp.X, 20, 0, 0)
	t.Logf("E_HZ 20 mmHg: %.1f → %.1f kPa; C_IT %.2f → %.2f %%", a.EHZ, b.EHZ, a.CIT, b.CIT)
	if math.Abs(a.EHZ-147.9) > 15 || b.EHZ-a.EHZ < 15 || b.EHZ-a.EHZ > 40 || b.CIT >= a.CIT {
		t.Fatal("Nanoindentation weicht von Lohmüller 2025 ab")
	}
	// Kriechen aus dem viskoelastischen Modell: über dem Druck (Tab. 2) und im Flatmount
	var s []string
	for k, p := range lohRCP {
		r := NanoIndent(m, m.X, p, 0, 0)
		s = append(s, fmt.Sprintf("%.0f mmHg: %.1f kPa / %.2f %%", p, r.EHZ, r.CIT))
		if math.Abs(r.EHZ-lohE[k]) > 12 || math.Abs(r.CIT-lohC[k]) > 1.2 {
			t.Fatalf("RCP %.0f: E_HZ %.1f (%.1f), C_IT %.2f (%.2f)", p, r.EHZ, lohE[k], r.CIT, lohC[k])
		}
	}
	f := NIFlatmountModel()
	t.Logf("%s; Flatmount %.1f kPa / %.2f %%", strings.Join(s, ", "), f.EHZ, f.CIT)
	if math.Abs(f.EHZ-NIEflat) > 5 || math.Abs(f.CIT-NIEflatCIT) > 3 {
		t.Fatal("Flatmount weicht von Lohmüller 2025 ab")
	}
}

// Relaxationsschnitte flachen den geschnittenen Meridian ab, Kompressionsnähte steilen ihren Meridian auf.
func TestSchnitteUndNaehte(t *testing.T) {
	m, mp := build(t, func(c *cornea.Config) { c.Eye.CylD = 2.5; c.Eye.CylAxisDeg = 90; c.Incisions.Enable = true })
	a, b := Topography(m, m.X), Topography(mp, mp.X)
	t.Logf("Schnitte: Zylinder %.2f × %.0f → %.2f × %.0f", a.Cyl, a.Axis, b.Cyl, b.Axis)
	if b.Cyl > a.Cyl-0.4 {
		t.Fatal("Relaxationsschnitte im steilen Meridian müssten den Astigmatismus senken")
	}
	_, mq := build(t, func(c *cornea.Config) {
		c.Eye.CylD = 2.5
		c.Eye.CylAxisDeg = 90
		c.Sutures.Enable = true
		c.Sutures.AxisDeg = 0
	})
	q := Topography(mq, mq.X)
	t.Logf("Nähte bei 0°: Zylinder %.2f × %.0f → %.2f × %.0f", a.Cyl, a.Axis, q.Cyl, q.Axis)
	if !(q.Cyl < a.Cyl-0.4 || math.Abs(math.Mod(q.Axis+90, 180)-90) > 60) {
		t.Fatal("Nähte im flachen Meridian müssten diesen aufsteilen")
	}
}

// LASIK flacht zentral ab; Ektasie nur bei hohem PTA, Keratokonus schreitet fort, CXL stoppt ihn.
func TestVerlauf(t *testing.T) {
	if testing.Short() {
		t.Skip("lang")
	}
	prog := func(f func(c *cornea.Config)) (ProgPoint, ProgPoint, float64) {
		c := cornea.Default()
		c.Measure = cornea.Measure{}
		f(&c)
		_, mp := build(t, f)
		ref, _ := HealthyRef(c)
		p := Progress(mp.Clone(), ref, 5)
		return p[0], p[len(p)-1], mp.PTA
	}
	a0, a5, _ := prog(func(c *cornea.Config) { c.Keratoconus.Enable = true })
	b0, b5, _ := prog(func(c *cornea.Config) { c.Keratoconus.Enable = true; c.CXL.Enable = true })
	l0, l5, pl := prog(func(c *cornea.Config) { c.Refractive.Enable = true; c.Refractive.CorrD = -4 })
	h0, h5, ph := prog(func(c *cornea.Config) { c.Refractive.Enable = true; c.Refractive.CorrD = -10 })
	t.Logf("KC: Kmax %.1f → %.1f; KC+CXL %.1f → %.1f; LASIK −4 (PTA %.0f %%) dünnste %.0f → %.0f; LASIK −10 (PTA %.0f %%) %.0f → %.0f",
		a0.Kmax, a5.Kmax, b0.Kmax, b5.Kmax, pl*100, l0.Thinnest, l5.Thinnest, ph*100, h0.Thinnest, h5.Thinnest)
	if a5.Kmax-a0.Kmax < 1 || b5.Kmax-b0.Kmax > 0.3 {
		t.Fatal("Keratokonusverlauf bzw. CXL-Wirkung unplausibel")
	}
	if l0.Thinnest-l5.Thinnest > 10 || h0.Thinnest-h5.Thinnest < 20 {
		t.Fatal("Ektasie nach LASIK: nur bei hohem PTA erwartet")
	}
}

// Rezidiv am Transplantatrand: Restkonus im Wirtsrand steilt über die Jahre am Rand auf.
func TestRezidivTransplantatrand(t *testing.T) {
	if testing.Short() {
		t.Skip("lang")
	}
	c := cornea.Default()
	c.Graft.Enable = true
	c.Keratoconus.Stage, c.Keratoconus.XMm, c.Keratoconus.YMm, c.Keratoconus.WidthMm = 3, 0, -3.6, 1.2
	m, err := cornea.Build(c)
	if err != nil {
		t.Fatal(err)
	}
	ref, _ := HealthyRef(c)
	p := Progress(m.Clone(), ref, 8)
	T := Topography(m, m.X)
	r := math.Hypot(T.KmaxX, T.KmaxY)
	t.Logf("Kmax bei r = %.1f mm: %.1f → %.1f dpt", r, p[0].Kmax, p[len(p)-1].Kmax)
	if math.Abs(r-c.Graft.DiamMm/2) > 1.0 || p[len(p)-1].Kmax-p[0].Kmax < 2 {
		t.Fatal("Rezidiv am Transplantatrand nicht reproduziert")
	}
}

// Jede Vorlage im Web zeigt, was sie verspricht – hier die Kernfälle der Engine.
func TestSimulateKurz(t *testing.T) {
	c := cornea.Default()
	c.Measure = cornea.Measure{}
	c.Keratoconus.Enable = true
	c.CXL.Enable = true
	r, err := Simulate(c)
	if err != nil {
		t.Fatal(err)
	}
	if !r.HasPost || r.MapsSVG == "" || r.SchematicSVG == "" || len(r.Metrics) < 8 {
		t.Fatal("Ergebnis unvollständig")
	}
}

// Druckreihe: Relaxationsschnitte wirken bei jedem Druck, Goldmann folgt dem wahren Druck.
func TestDruckreihe(t *testing.T) {
	c := cornea.Default()
	c.Measure = cornea.Measure{}
	c.Eye.CylD = 2.5
	c.Incisions.Enable = true
	c.Series = cornea.Series{FromMmHg: 10, ToMmHg: 30, StepMmHg: 10, Mode: "load"}
	r, err := Series(c)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range r.Points {
		d := p.Post.Cyl - p.Pre.Cyl
		t.Logf("IOP %.0f: Δ Zylinder %.2f dpt, Apex %.0f µm", p.IOP, d, p.Pre.ApexUm)
		if d > -0.4 {
			t.Fatal("Relaxationsschnitte müssten bei jedem Druck wirken")
		}
	}
	if r.Points[2].Pre.ApexUm <= r.Points[0].Pre.ApexUm || r.CSV == "" || r.SVG == "" {
		t.Fatal("Druckreihe unvollständig oder Apex wandert bei Drucksteigerung nicht nach vorn")
	}
}

// IOVS 2025 (Frigelli et al., Tab. 4/5, Abb. 5): individualisiertes CXL (ELZA-PACE) flacht deutlich stärker ab
// als Standard-CXL, die Bereiche außerhalb des Konus steilen relativ dazu auf; mehr Abflachung bei höherem IOP.
func TestCXLStandardVsIndividualisiert(t *testing.T) {
	run := func(f func(c *cornea.Config)) (float64, float64) {
		m, mp := build(t, func(c *cornea.Config) {
			c.Measure = cornea.Measure{}
			c.Keratoconus.Enable, c.Keratoconus.Stage, c.Keratoconus.Alpha, c.Keratoconus.YMm = true, 2.6, 2.33, -2.0
			c.Eye.AgeY = 28
			c.CXL.Enable = true
			f(c)
		})
		t0, t1 := Topography(m, m.X), Topography(mp, mp.X)
		off, _ := OffConeDZ(t0, t1)
		return t1.ZM3 - t0.ZM3, off
	}
	std, offS := run(func(c *cornea.Config) { c.CXL.Protocol = "acc9"; c.CXL.CenterOnCone = false })
	elza, offE := run(func(c *cornea.Config) { c.CXL.Protocol = "elza" })
	lo, _ := run(func(c *cornea.Config) { c.CXL.Protocol = "elza"; c.Eye.IOPMmHg = 13 })
	hi, _ := run(func(c *cornea.Config) { c.CXL.Protocol = "elza"; c.Eye.IOPMmHg = 20 })
	t.Logf("ΔZM3 Standard 9 mW %.2f, ELZA %.2f (Verhältnis %.2f); außerhalb des Konus %+.2f / %+.2f dpt; ELZA bei 13/20 mmHg %.2f/%.2f",
		std, elza, std/elza, offS, offE, lo, hi)
	if std/elza > 0.75 || elza > -1.0 || hi >= lo {
		t.Fatal("Verhältnis Standard/individualisiert bzw. Druckabhängigkeit wie IOVS 2025 nicht reproduziert")
	}
	if offS > 0 || offE < offS+0.3 {
		t.Fatal("Krümmung außerhalb des Konus: Standard soll abflachen, ELZA relativ dazu aufsteilen")
	}
}

// Hydratation während CXL (Lohmüller 2025 Tab. 4, Frigelli et al. Sci Rep 2024): Dextran-Riboflavin entquillt,
// bei 420 µm Stroma warnt das Programm vor < 400 µm; HPMC-Riboflavin (Dresden) nicht.
func TestCXLHydratation(t *testing.T) {
	warn := func(p string) bool {
		_, mp := build(t, func(c *cornea.Config) {
			c.Measure = cornea.Measure{}
			c.Eye.CCTUm = 470
			c.CXL.Enable, c.CXL.Protocol = true, p
		})
		for _, w := range mp.Warn {
			if strings.Contains(w, "entquillt") {
				return true
			}
		}
		return false
	}
	if !warn("dextran") || warn("dresden") {
		t.Fatal("Entquellungswarnung bei Dextran fehlt oder erscheint bei HPMC")
	}
}

// Viskoelastizität im Luftstoß (Kling et al. 2014: Anteil 0,3, τ = 10 ms): Die Hornhaut reagiert sofort steifer
// (A1 später, geringere Deformation bei gleichem Stoß) und federt verzögert zurück (Restdeformation am Ende).
func TestCorvisViskositaet(t *testing.T) {
	if testing.Short() {
		t.Skip("lang")
	}
	run := func(pct float64) *CorvisResult {
		c := cornea.Default()
		c.Measure.ViscFracPct = pct
		m, err := cornea.Build(c)
		if err != nil {
			t.Fatal(err)
		}
		return Corvis(m, m.X)
	}
	e, v := run(0), run(30)
	re, rv := e.Def[len(e.Def)-1], v.Def[len(v.Def)-1]
	t.Logf("elastisch: A1 %.2f ms, DA %.3f mm, Rest %.3f mm; viskoelastisch: A1 %.2f ms, DA %.3f mm, Rest %.3f mm", e.A1T, e.DAmax, re, v.A1T, v.DAmax, rv)
	if !e.Ok || !v.Ok || v.A1T <= e.A1T || v.DAmax >= e.DAmax || rv < re+0.01 {
		t.Fatal("Viskoelastizität wirkt nicht wie erwartet")
	}
}

// Ratenabhängigkeit im Inflationsversuch mit dem langsamen Glied aus der Nanoindentation (τ ≈ 91 s):
// Druckrampen wie bei Elsheikh 2007/Whitford 2018 (3,75 und 37,5 mmHg/min) – schneller ist steifer.
func TestInflationRate(t *testing.T) {
	if testing.Short() {
		t.Skip("lang")
	}
	m, _ := build(t, func(c *cornea.Config) { c.Eye.AgeY, c.Measure = 75, cornea.Measure{} })
	qs := InflationApex(m, 15, 45, 0)
	slow := InflationApex(m, 15, 45, 3.75)
	fast := InflationApex(m, 15, 45, 37.5)
	t.Logf("Apexhub 15 → 45 mmHg: Gleichgewicht %.1f µm, 3,75 mmHg/min %.1f µm, 37,5 mmHg/min %.1f µm (Steifigkeit ×%.2f)", qs, slow, fast, slow/fast)
	if !(fast < slow && slow < qs) || slow/fast < 1.1 {
		t.Fatal("Ratenabhängigkeit fehlt")
	}
}

// Hornhautödem: Trotz dickerer Hornhaut misst Goldmann zu wenig, und der Fehler wächst mit dem wahren Druck
// (Kontadakis et al. 2020: Schweineaugen, Stroma ≈ 915 µm, 17/33/50 mmHg → 7,7/14,6/17,4 mmHg;
// Neuburger et al. 2013; Whitacre & Stein 1993: Epithelödem unterschätzt deutlich).
func TestGATOedem(t *testing.T) {
	if testing.Short() {
		t.Skip("lang")
	}
	gat := func(iop, d float64, epi bool) float64 {
		c := cornea.Default()
		c.Eye.IOPMmHg = iop
		c.Measure = cornea.Measure{GAT: true}
		c.Edema.Enable, c.Edema.StromaUm, c.Edema.Epithelial = true, d, epi
		m, err := cornea.Build(c)
		if err != nil {
			t.Fatal(err)
		}
		return GAT(m, m.X).IOP
	}
	var s []string
	ref := []float64{7.7, 14.6, 17.4}
	for k, p := range []float64{17, 33, 50} {
		g := gat(p, 370, false)
		s = append(s, fmt.Sprintf("%.0f → %.1f (%.1f)", p, g, ref[k]))
		if math.Abs(g-ref[k]) > 4 {
			t.Fatalf("starkes Ödem bei %.0f mmHg: GAT %.1f, Kontadakis %.1f", p, g, ref[k])
		}
	}
	m100, e100 := gat(15, 100, false), gat(15, 100, true)
	t.Logf("Stroma +370 µm: %s mmHg; +100 µm bei 15 mmHg: %.1f, mit Epithelödem %.1f", strings.Join(s, ", "), m100, e100)
	if !(m100 < 15 && e100 < m100) {
		t.Fatal("mäßiges Ödem bzw. Epithelödem müsste den Druck unterschätzen")
	}
}

// Korrekturgleichung von Joda et al. 2016: Für die Corvis-IOP ihres FE-Modells bei wahren 15 mmHg
// (Abb. 5b: 13,8 / 16,7 / 20,5 mmHg bei 445 / 545 / 645 µm) liefert Gl. (1) wieder etwa 15 mmHg.
func TestJodaGleichung(t *testing.T) {
	for _, c := range [][2]float64{{13.8, 445}, {16.7, 545}, {20.5, 645}} {
		v := JodaIOP(c[0], c[1], 50)
		if math.Abs(v-15) > 1 {
			t.Fatalf("Joda-Gleichung: CVS %.1f bei %.0f µm → %.1f mmHg", c[0], c[1], v)
		}
	}
}

// Neuburger et al. 2013: acht ödematöse Spenderhornhäute (616 µm, 86 Jahre) in der künstlichen Vorderkammer,
// Druck manometrisch festgehalten; Perkins bei 10–50 mmHg: 10,4 / 16,5 / 21,9 / 29,8 / 35,1 mmHg.
// Modell: Stroma +71 µm gegenüber 545 µm, Rand fest eingespannt.
func TestGATNeuburger(t *testing.T) {
	if testing.Short() {
		t.Skip("lang")
	}
	GATManometric = true
	defer func() { GATManometric = false }()
	ref := []float64{10.4, 16.5, 21.9, 29.8, 35.1}
	var s []string
	for k, p := range []float64{10, 20, 30, 40, 50} {
		c := cornea.Default()
		c.Eye.IOPMmHg, c.Eye.AgeY, c.Eye.CylD = p, 86, 0
		c.Numerics.Boundary = "fixed"
		c.Measure = cornea.Measure{GAT: true}
		c.Edema.Enable, c.Edema.StromaUm = true, 71
		m, err := cornea.Build(c)
		if err != nil {
			t.Fatal(err)
		}
		g := GAT(m, m.X).IOP
		s = append(s, fmt.Sprintf("%.0f → %.1f (%.1f)", p, g, ref[k]))
		if math.Abs(g-ref[k]) > 3 {
			t.Fatalf("%.0f mmHg: GAT %.1f, Neuburger %.1f", p, g, ref[k])
		}
	}
	t.Logf("Perkins/GAT: %s mmHg", strings.Join(s, ", "))
}

// Descemet-Falten: In der Organkultur quillt die Hornhaut auf etwa 1100–1200 µm (Wolf 2009, Schnitzler 2016);
// die Hinterfläche schrumpft, die Descemet-Membran knickt. Mildes Ödem in vivo (+71 µm) und eine
// entquollene Hornhaut (510 µm) bleiben glatt.
func TestDescemetFalten(t *testing.T) {
	if testing.Short() {
		t.Skip("lang")
	}
	run := func(cct, d float64, oc bool) *DMResult {
		c := cornea.Default()
		c.Eye.AgeY, c.Eye.CylD, c.Eye.CCTUm = 75, 0, cct
		c.Measure = cornea.Measure{}
		c.Edema.Enable, c.Edema.StromaUm, c.Edema.OrganCult = true, d, oc
		m, err := cornea.Build(c)
		if err != nil {
			t.Fatal(err)
		}
		r, err := DescemetFolds(m, m.X)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	oc, mild, dry := run(545, 649, true), run(545, 71, false), run(510, 0, true)
	t.Logf("Organkultur 1194 µm: Stauchung %.1f %% (kritisch %.1f %%), Falten %.0f %%, Abstand %.0f µm; mild +71 µm: %.1f %% / %.1f %%; entquollen 510 µm: %.1f %%",
		oc.MaxCompr, oc.CritPct, 100*oc.FoldFrac, oc.WaveUm, mild.MaxCompr, mild.CritPct, dry.MaxCompr)
	if oc.FoldFrac < 0.5 || mild.FoldFrac > 0 || dry.FoldFrac > 0 {
		t.Fatal("Descemet-Falten nicht wie erwartet")
	}
}

// Feltgen et al. 2001 nachgerechnet: 73 Augen vor Operation, 448–713 µm, mittleres Alter 41 Jahre, intrakameral
// im Mittel 19,5 mmHg. Steigung von (Applanation − intrakameral) über der Dicke: 3,8 mmHg/mm,
// 95-%-KI etwa −16 … +24 mmHg/mm.
func TestGATFeltgen(t *testing.T) {
	if testing.Short() {
		t.Skip("lang")
	}
	var x, y []float64
	for _, cct := range []float64{450, 520, 580, 650, 710} {
		m, _ := build(t, func(c *cornea.Config) {
			c.Eye.AgeY, c.Eye.CCTUm, c.Eye.CylD, c.Eye.IOPMmHg = 41, cct, 0, 19.5
			c.Measure = cornea.Measure{GAT: true}
		})
		x = append(x, cct/1000)
		y = append(y, GAT(m, m.X).IOP-19.5)
	}
	var mx, my float64
	for i := range x {
		mx += x[i] / float64(len(x))
		my += y[i] / float64(len(y))
	}
	var sxy, sxx float64
	for i := range x {
		sxy += (x[i] - mx) * (y[i] - my)
		sxx += (x[i] - mx) * (x[i] - mx)
	}
	b := sxy / sxx
	t.Logf("Applanation − wahr bei 450/520/580/650/710 µm: %.1f / %.1f / %.1f / %.1f / %.1f mmHg; Steigung %.1f mmHg/mm (Feltgen 3,8; KI −16 … +24)", y[0], y[1], y[2], y[3], y[4], b)
	if b < -16 || b > 24 {
		t.Fatal("Dickenabhängigkeit außerhalb des Konfidenzintervalls von Feltgen 2001")
	}
}

// Transplantatlage: Eine gleichmäßige Verdrehung des Spenders erzeugt aus Symmetriegründen keinen Zylinder.
// Ein Versatz einzelner Kardinalnähte (horizontale Torsion nach Seitz) erzeugt einen schrägen Zylinder,
// linear im Versatz, bei festem Versatz in mm kaum abhängig vom Transplantatdurchmesser.
func TestTransplantatTorsion(t *testing.T) {
	if testing.Short() {
		t.Skip("lang")
	}
	jv := func(T *Topo) (float64, float64) {
		ax := T.Axis * math.Pi / 180
		return T.Cyl * math.Cos(2*ax), T.Cyl * math.Sin(2*ax)
	}
	ind := func(d float64, f func(g *cornea.Graft, deg float64)) float64 {
		m, mp := build(t, func(c *cornea.Config) {
			c.Graft.Enable, c.Graft.HostKC, c.Graft.DiamMm = true, false, d
			f(&c.Graft, 0.1/(d/2)*180/math.Pi) // 0,1 mm am Rand
		})
		A, B := Topography(m, m.X), Topography(mp, mp.X)
		a0, a1 := jv(A)
		b0, b1 := jv(B)
		return math.Hypot(b0-a0, b1-a1)
	}
	tw := ind(7.5, func(g *cornea.Graft, e float64) { g.TwistDeg = 2 * e })
	one := ind(7.5, func(g *cornea.Graft, e float64) { g.Card2Deg = e })
	pair := ind(7.5, func(g *cornea.Graft, e float64) { g.Card3Deg, g.Card4Deg = e, e })
	anti := ind(7.5, func(g *cornea.Graft, e float64) { g.Card3Deg, g.Card4Deg = e, -e })
	small := ind(6.5, func(g *cornea.Graft, e float64) { g.Card2Deg = e })
	large := ind(8.5, func(g *cornea.Graft, e float64) { g.Card2Deg = e })
	t.Logf("Verdrehung 0,2 mm: %.2f; Naht 2 0,1 mm: %.2f; Paar 3+4: %.2f; 3/−4: %.2f; Ø 6,5/8,5: %.2f/%.2f dpt", tw, one, pair, anti, small, large)
	if tw > 0.1 {
		t.Fatalf("gleichmäßige Verdrehung erzeugt %.2f dpt Zylinder – erwartet ≈ 0", tw)
	}
	if one < 0.8 || one > 3 {
		t.Fatalf("Naht 2 um 0,1 mm versetzt: %.2f dpt induzierter Zylinder – erwartet 1–3", one)
	}
	if math.Abs(pair/one-2) > 0.3 || anti > 0.3*one {
		t.Fatalf("Überlagerung: Paar %.2f (erwartet ≈ 2 × %.2f), gegenläufig %.2f (erwartet klein)", pair, one, anti)
	}
	if math.Abs(small/large-1) > 0.2 {
		t.Fatalf("Durchmesser 6,5/8,5 mm bei gleichem Versatz in mm: %.2f/%.2f dpt – erwartet ähnlich", small, large)
	}
	// Unregelmäßigkeit: gemischte Nahtfehler, zentrale 3 mm – kleine Transplantate deutlich unregelmäßiger
	// (Seitz 2003, zitiert in Seitz 2005: Nettoastigmatismus gleich, Irregularität höher bei kleinen Transplantaten)
	irr := func(d float64) (float64, float64) {
		e := 0.1 / (d / 2) * 180 / math.Pi
		m, mp := build(t, func(c *cornea.Config) {
			c.Graft.Enable, c.Graft.HostKC, c.Graft.DiamMm = true, false, d
			c.Graft.Card2Deg, c.Graft.Card3Deg, c.Graft.Card4Deg = e, -e, 0.5*e
		})
		B := Topography(mp, mp.X)
		_ = m
		return IrregRMS(B, 1.5), B.Cyl
	}
	i65, c65 := irr(6.5)
	i85, c85 := irr(8.5)
	t.Logf("gemischte Fehler: Ø 6,5 irregulär %.2f, Zyl %.2f; Ø 8,5 irregulär %.2f, Zyl %.2f dpt", i65, c65, i85, c85)
	if i65 < 1.3*i85 || math.Abs(c65/c85-1) > 0.25 {
		t.Fatalf("Ø 6,5/8,5: irregulär %.2f/%.2f (erwartet deutlich höher bei 6,5), Zylinder %.2f/%.2f (erwartet ähnlich)", i65, i85, c65, c85)
	}
}

// Passung: ovale Empfängeröffnung erzeugt Zylinder, bei kleinen Transplantaten stärker; Übergröße steilt auf,
// Untergröße flacht ab; eine Verkippung des Trepans erzeugt keinen Zylinder.
func TestTransplantatPassung(t *testing.T) {
	if testing.Short() {
		t.Skip("lang")
	}
	run := func(d float64, f func(g *cornea.Graft)) (float64, float64) {
		m, mp := build(t, func(c *cornea.Config) {
			c.Graft.Enable, c.Graft.HostKC, c.Graft.DiamMm, c.Eye.CylD = true, false, d, 0
			f(&c.Graft)
		})
		A, B := Topography(m, m.X), Topography(mp, mp.X)
		return (B.Ks + B.Kf - A.Ks - A.Kf) / 2, B.Cyl
	}
	_, o65 := run(6.5, func(g *cornea.Graft) { g.HostOvalMm = 0.2 })
	_, o85 := run(8.5, func(g *cornea.Graft) { g.HostOvalMm = 0.2 })
	kOver, _ := run(7.5, func(g *cornea.Graft) { g.OversizeMm = 0.25 })
	kUnder, _ := run(7.5, func(g *cornea.Graft) { g.OversizeMm = -0.25 })
	_, tilt := run(7.5, func(g *cornea.Graft) { g.HostTiltDeg = 5 })
	t.Logf("oval 0,2 mm: Zyl %.2f (6,5) / %.2f (8,5) dpt; Über-/Untergröße 0,25 mm: ΔSimK %+.2f / %+.2f; Trepan 5° gekippt: Zyl %.2f", o65, o85, kOver, kUnder, tilt)
	if o85 < 0.8 || o65 < 1.5*o85 {
		t.Fatalf("ovale Öffnung: Zylinder %.2f/%.2f dpt – erwartet deutlich, größer bei 6,5 mm", o65, o85)
	}
	if kOver < 0.3 || kUnder > -0.3 {
		t.Fatalf("Übergröße %+.2f, Untergröße %+.2f dpt – erwartet steiler bzw. flacher", kOver, kUnder)
	}
	if tilt > 0.2 {
		t.Fatalf("gekippter Trepan: Zylinder %.2f dpt – erwartet ≈ 0", tilt)
	}
}

// Transplantatnaht: symmetrische Naht ohne Zylinder, flacht kleine Transplantate stärker ab; kleine Asymmetrien
// erzeugen Zylinder.
func TestTransplantatNaht(t *testing.T) {
	if testing.Short() {
		t.Skip("lang")
	}
	run := func(d float64, asym bool) (float64, float64) {
		m, mp := build(t, func(c *cornea.Config) {
			c.Graft.Enable, c.Graft.HostKC, c.Graft.DiamMm, c.Eye.CylD = true, false, d, 0
			c.Numerics.Meridians = 48
			c.Graft.Suture.Kind = "double"
			if asym {
				c.Graft.Suture.SDPosDeg, c.Graft.Suture.SDLenMm, c.Graft.Suture.SDDepthPct = 2, 0.1, 10
			}
		})
		A, B := Topography(m, m.X), Topography(mp, mp.X)
		return (B.Ks + B.Kf - A.Ks - A.Kf) / 2, B.Cyl
	}
	k65, c65 := run(6.5, false)
	k85, c85 := run(8.5, false)
	_, ca := run(7.5, true)
	t.Logf("symmetrisch: ΔSimK %+.2f (6,5) / %+.2f (8,5), Zyl %.2f/%.2f; mit Asymmetrien (7,5): Zyl %.2f dpt", k65, k85, c65, c85, ca)
	if c65 > 0.1 || c85 > 0.1 {
		t.Fatalf("symmetrische Naht erzeugt Zylinder %.2f/%.2f dpt", c65, c85)
	}
	if k65 > -1 || math.Abs(k85) > math.Abs(k65)/2 {
		t.Fatalf("Abflachung durch die Naht: %+.2f (6,5) / %+.2f (8,5) dpt – erwartet deutlich bei 6,5, schwächer bei 8,5", k65, k85)
	}
	if ca < 0.2 {
		t.Fatalf("Asymmetrien erzeugen nur %.2f dpt Zylinder", ca)
	}
}

// Kreuzstich nach Hoffmann: Die gegensinnig geschrägten Fäden heben das Drehmoment auf; ungleiche Spannung der
// beiden Fäden erzeugt keinen Zylinder (jeder Faden ist für sich 8-zählig symmetrisch).
func TestKreuzstich(t *testing.T) {
	if testing.Short() {
		t.Skip("lang")
	}
	c := cornea.Default()
	c.Graft.Enable, c.Graft.HostKC, c.Eye.CylD = true, false, 0
	c.Numerics.Meridians = 48
	m, err := cornea.Build(c)
	if err != nil {
		t.Fatal(err)
	}
	run := func(f func(s *cornea.PKSuture)) (rot, cyl float64) {
		mp := m.Clone()
		s := &mp.Cfg.Graft.Suture
		s.Kind, s.DepthPct = "double", 70
		f(s)
		if err := mp.ApplyInterventions(); err != nil {
			t.Fatal(err)
		}
		n := 0
		for i := 1; i < m.Mesh.N; i++ {
			if r := math.Hypot(m.X[i][0], m.X[i][1]); math.Abs(r-1.9) < 0.2 {
				d := (math.Atan2(mp.X[i][1], mp.X[i][0]) - math.Atan2(m.X[i][1], m.X[i][0])) * 180 / math.Pi
				rot += math.Mod(d+540, 360) - 180
				n++
			}
		}
		return rot / float64(n), Topography(mp, mp.X).Cyl
	}
	rX, _ := run(func(s *cornea.PKSuture) {})
	rS, _ := run(func(s *cornea.PKSuture) { s.Kind, s.Bites = "running", 16 })
	_, cI := run(func(s *cornea.PKSuture) { s.Thread2Pct = 150 })
	t.Logf("Drehung Kreuzstich %.3f°, einfach fortlaufend %.3f°; Faden 2 mit 150 %%: Zylinder %.2f dpt", rX, rS, cI)
	if math.Abs(rX) > 0.1 || math.Abs(rS) < 0.15 || cI > 0.05 {
		t.Fatalf("Kreuzstich: Drehung %.3f° (einfach %.3f°), Zylinder bei ungleicher Spannung %.2f dpt", rX, rS, cI)
	}
}

// Femto-Trepanation: das Stufenprofil allein ist passgenau; Astigmatismus entsteht aus dem Andocken an einer
// torischen Hornhaut (Ovalität), einer ungleichen Stufe und vor allem aus von Hand nachgeschnittenen Sektoren.
func TestFemtoStufen(t *testing.T) {
	if testing.Short() {
		t.Skip("lang")
	}
	run := func(d float64, f func(g *cornea.Graft)) (float64, float64, float64) {
		m, mp := build(t, func(c *cornea.Config) {
			c.Graft.Enable, c.Graft.HostKC, c.Graft.DiamMm, c.Eye.CylD = true, false, d, 0
			c.Graft.Femto.Profile, c.Graft.Femto.PostMm = "tophat", d+1
			f(&c.Graft)
		})
		A, B := Topography(m, m.X), Topography(mp, mp.X)
		return (B.Ks + B.Kf - A.Ks - A.Kf) / 2, B.Cyl, IrregRMS(B, 1.5)
	}
	k0, c0, _ := run(8, func(g *cornea.Graft) {})
	g := cornea.Graft{DiamMm: 8, Femto: cornea.PKFemto{Profile: "tophat", Applanation: "flat", DockCylD: 3, DistortPct: 100}}
	ovFlat := g.FemtoOval()
	g.Femto.Applanation = "curved"
	ovCurved := g.FemtoOval()
	_, cDock, _ := run(8, func(g *cornea.Graft) { g.Femto.DockCylD, g.Femto.DistortPct = 3, 100 })
	kStep, cStep, _ := run(8, func(g *cornea.Graft) { g.Femto.StepErrMm = 0.1 })
	kMush, cMush, _ := run(8, func(g *cornea.Graft) { g.Femto.Profile, g.Femto.StepErrMm = "mushroom", 0.1 })
	_, cMan, iMan := run(8, func(g *cornea.Graft) { g.Femto.ManualDeg, g.Femto.ManualGapMm = 60, 0.1 })
	_, cMan65, iMan65 := run(6.5, func(g *cornea.Graft) { g.Femto.ManualDeg, g.Femto.ManualGapMm = 60, 0.1 })
	_, cAng, _ := run(8, func(g *cornea.Graft) { g.Femto.ManualDeg, g.Femto.ManualCutDeg = 60, 20 })
	kRund, _, _ := run(7.5, func(g *cornea.Graft) { g.Femto.ManualDeg, g.Femto.ManualGapMm = 360, 0.125 })
	kUnder, _, _ := run(7.5, func(g *cornea.Graft) { g.OversizeMm = -0.25 })
	t.Logf("Profil ohne Fehler: ΔSimK %+.2f Zyl %.2f; Andocken 3 dpt plan: Oval %.3f mm (gekrümmt %.3f) → Zyl %.2f; Stufe 0,1 mm: Tophat ΔSimK %+.2f Zyl %.2f, Mushroom ΔSimK %+.2f Zyl %.2f",
		k0, c0, ovFlat, ovCurved, cDock, kStep, cStep, kMush, cMush)
	t.Logf("Handschnitt 2 Uhrzeiten, Spalt 0,1 mm: Zyl %.2f Irr %.2f (8,0) / Zyl %.2f Irr %.2f (6,5); nur Winkel 20°: Zyl %.2f; rundum 0,125 mm: ΔSimK %+.2f, Untergröße 0,25: %+.2f",
		cMan, iMan, cMan65, iMan65, cAng, kRund, kUnder)
	if math.Abs(k0) > 0.1 || c0 > 0.1 {
		t.Fatalf("passgenaues Profil: ΔSimK %+.2f, Zylinder %.2f – erwartet ≈ 0", k0, c0)
	}
	if math.Abs(ovFlat-0.063) > 0.01 || math.Abs(ovCurved-ovFlat/4) > 1e-9 {
		t.Fatalf("Ovalität beim Andocken %.3f mm (plan) / %.3f (gekrümmt) – erwartet 0,063 / ein Viertel", ovFlat, ovCurved)
	}
	if cDock < 0.3 || cDock > 1.5 {
		t.Fatalf("Andocken an 3 dpt: Zylinder %.2f – erwartet einige Zehntel dpt", cDock)
	}
	if cStep > 0.1 || cMush > 0.1 || kStep >= 0 {
		t.Fatalf("gleichmäßiger Stufenfehler: Zylinder %.2f/%.2f, ΔSimK %+.2f – erwartet kein Zylinder, flacher", cStep, cMush, kStep)
	}
	if cMan < 2 || iMan < 0.3 || cAng > cMan/3 {
		t.Fatalf("Handschnitt: Zylinder %.2f, Irregularität %.2f, nur Winkel %.2f – erwartet mehrere dpt, unregelmäßig, Spalt wichtiger als Winkel", cMan, iMan, cAng)
	}
	if math.Abs(kRund-kUnder) > 0.3*math.Abs(kUnder) {
		t.Fatalf("Spalt rundum %+.2f dpt statt wie Untergröße %+.2f", kRund, kUnder)
	}
}

// s(θ): Bogenlänge vom Apex (in x0) bis zu dem Gewebepunkt, der in der Lage xd den Grundrissradius a hat.
func arcAt(m *cornea.Model, x0, xd []fem.Vec, a float64) []float64 {
	me := m.Mesh
	out := make([]float64, me.NM)
	for j := 0; j < me.NM; j++ {
		s := 0.0
		prevR := 0.0
		for i := 1; i < me.NR; i++ {
			n0, n1 := me.Node(i-1, j), me.Node(i, j)
			ds := math.Sqrt(sq(x0[n1][0]-x0[n0][0]) + sq(x0[n1][1]-x0[n0][1]) + sq(x0[n1][2]-x0[n0][2]))
			r := math.Hypot(xd[n1][0], xd[n1][1])
			if r >= a {
				out[j] = s + ds*(a-prevR)/math.Max(r-prevR, 1e-12)
				break
			}
			s += ds
			prevR = r
		}
	}
	return out
}
func sq(v float64) float64 { return v * v }

func fourier(s []float64, k int) (float64, float64) {
	c, d := 0.0, 0.0
	for j, v := range s {
		th := 2 * math.Pi * float64(j) / float64(len(s))
		c += v * math.Cos(float64(k)*th)
		d += v * math.Sin(float64(k)*th)
	}
	n := float64(len(s))
	if k == 0 {
		return c / n, 0
	}
	return 2 * c / n, 2 * d / n
}

type cut struct {
	mean, a1, a2, ph2 float64
	rc, depth         float64
}

func applan(t *testing.T, f func(c *cornea.Config), a, targetRc float64) (cut, cut) {
	m, _ := build(t, f)
	x0 := m.X
	mc := m.Clone()
	md := mc.Md
	md.Fried = false
	ant := m.Anterior(x0)
	off := make([]float64, len(ant))
	for i := range ant {
		off[i] = ant[i][2] - x0[i][2]
	}
	apexZ := ant[0][2]
	md.Plate = &fem.Plate{Z: apexZ, Kpen: 1000, AntOff: off}
	x := fem.Copy(x0)
	rc, d := 0.0, 0.0
	for d = 0.1; d < 3.0 && rc < targetRc; d += 0.05 {
		md.Plate.Z = apexZ - d
		_, res := md.Solve(x, 60, 1e-5)
		rc = contactRadius(mc, x, off, md.Plate.Z)
		if math.IsNaN(res) {
			t.Fatalf("NaN bei d=%.2f", d)
		}
	}
	mk := func(s []float64) cut {
		m0, _ := fourier(s, 0)
		c1, s1 := fourier(s, 1)
		c2, s2 := fourier(s, 2)
		return cut{m0, math.Hypot(c1, s1), math.Hypot(c2, s2), math.Atan2(s2, c2) / 2 * 180 / math.Pi, rc, d}
	}
	return mk(arcAt(m, x0, x, a)), mk(arcAt(m, x0, x0, a))
}

// Femto-Applanation mit planer Platte (reibungsfrei, Limbus fest): Form der Schnittränder im Gewebe gegen den
// senkrechten Schnitt (Excimer, GTS), für Spender, torischen Empfänger und Keratokonus.
func TestFemtoApplanation(t *testing.T) {
	if testing.Short() {
		t.Skip("lang")
	}
	const a, rc = 4.0, 4.3
	fD, vD := applan(t, func(c *cornea.Config) { c.Graft.Enable = false; c.Eye.KMeanD, c.Eye.CylD = 43, 0 }, a, rc)
	fT, vT := applan(t, func(c *cornea.Config) {
		c.Graft.Enable = false
		c.Eye.KMeanD, c.Eye.CylD, c.Eye.CylAxisDeg = 43, 6, 90
	}, a, rc)
	fK, vK := applan(t, func(c *cornea.Config) { c.Graft.Enable = false; c.Keratoconus.Enable, c.Keratoconus.Stage = true, 3 }, a, rc)
	ovF, ovV := 4*fT.a2, 4*vT.a2
	g := cornea.Graft{DiamMm: 2 * a, Femto: cornea.PKFemto{Profile: "tophat", Applanation: "flat", DockCylD: 6, DistortPct: 100}}
	t.Logf("torisch 6 dpt: Oval senkrecht %.3f mm (analytisch %.3f), Femto %.3f mm = %.0f %% (Kontakt %.2f mm)", ovV, g.FemtoOval(), ovF, 100*ovF/ovV, fT.rc)
	dF, dV := 2*(fK.mean-fD.mean), 2*(vK.mean-vD.mean)
	t.Logf("Keratokonus St. 3: Öffnung größer als Spender %.3f mm (Femto) / %.3f mm (senkrecht); Versatz %.3f / %.3f mm; Oval %.3f / %.3f mm",
		dF, dV, fK.a1, vK.a1, 4*fK.a2, 4*vK.a2)
	if math.Abs(ovV-g.FemtoOval()) > 0.02 {
		t.Fatalf("senkrechter Schnitt: Oval %.3f mm statt analytisch %.3f", ovV, g.FemtoOval())
	}
	if ovF < 0.1*ovV || ovF > ovV {
		t.Fatalf("Femto-Oval %.3f mm – erwartet zwischen 10 und 100 %% des senkrechten (%.3f)", ovF, ovV)
	}
	if math.Abs(dF-dV) > 0.06 || fK.a1-vK.a1 > 0.01 {
		t.Fatalf("Keratokonus: Femto weicht vom senkrechten Schnitt um %.3f mm (Größe) / %.3f mm (Versatz) ab – erwartet klein", dF-dV, fK.a1-vK.a1)
	}
}

// Fadenzug: Zylinder mit Fäden, nach Fadenzug bei frischer Narbe (Referenz unverändert) und bei umgebauter Narbe
// (Narbenband spannungsfrei in der Lage mit Fäden), je für drei Narbensteifigkeiten.
func TestFadenzugNarbe(t *testing.T) {
	if testing.Short() {
		t.Skip("lang")
	}
	type res struct{ s, a, b float64 }
	out := map[string][]res{}
	cases := []struct {
		name string
		f    func(g *cornea.Graft)
	}{
		{"Oval 0,2 mm", func(g *cornea.Graft) { g.HostOvalMm, g.HostOvalAxDeg = 0.2, 90 }},
		{"Femto 2 Uhrzeiten 0,1 mm", func(g *cornea.Graft) {
			g.Femto.Profile, g.Femto.PostMm, g.Femto.ManualDeg, g.Femto.ManualGapMm = "tophat", 9, 60, 0.1
		}},
		{"Kardinalnaht 0,1 mm", func(g *cornea.Graft) { g.Card2Deg = 0.1 / 4.0 * 180 / math.Pi }},
	}
	for _, cs := range cases {
		for _, sf := range []float64{0.2, 0.5, 1.0} {
			_, mp := build(t, func(c *cornea.Config) {
				c.Graft.Enable, c.Graft.HostKC, c.Graft.DiamMm, c.Eye.CylD = true, false, 8, 0
				c.Graft.Suture.Kind = "double"
				c.Graft.ScarFactor = sf
				cs.f(&c.Graft)
			})
			Bs := Topography(mp, mp.X)
			xs := fem.Copy(mp.X)
			// a) frische Narbe: Fäden raus, Referenz unverändert
			ma := mp.Clone()
			ma.Md.Tendons = nil
			xa := fem.Copy(xs)
			ma.Md.Solve(xa, 80, 1e-6)
			Ba := Topography(ma, xa)
			// b) umgebaute Narbe: Narbenband spannungsfrei in der Lage mit Fäden
			mb := mp.Clone()
			md := mb.Md
			R := 4.0
			for e, tr := range md.M.Tris {
				cx := (xs[tr[0]][0] + xs[tr[1]][0] + xs[tr[2]][0]) / 3
				cy := (xs[tr[0]][1] + xs[tr[1]][1] + xs[tr[2]][1]) / 3
				if math.Abs(math.Hypot(cx, cy)-R) < 0.3 {
					md.ElemRef(e, xs[tr[0]], xs[tr[1]], xs[tr[2]], md.El[e].FibG)
				}
			}
			md.Tendons = nil
			xb := fem.Copy(xs)
			md.Solve(xb, 80, 1e-6)
			Bb := Topography(mb, xb)
			out[cs.name] = append(out[cs.name], res{Bs.Cyl, Ba.Cyl, Bb.Cyl})
			t.Logf("%-26s Narbe %.1f: mit Fäden Zyl %.2f Irr %.2f | Fadenzug frisch Zyl %.2f Irr %.2f | umgebaut Zyl %.2f Irr %.2f",
				cs.name, sf, Bs.Cyl, IrregRMS(Bs, 1.5), Ba.Cyl, IrregRMS(Ba, 1.5), Bb.Cyl, IrregRMS(Bb, 1.5))
		}
	}
	ov, fe := out["Oval 0,2 mm"], out["Femto 2 Uhrzeiten 0,1 mm"]
	if ov[1].a < ov[1].s+0.5 {
		t.Fatalf("Oval: Fadenzug sollte den Zylinder erhöhen (%.2f → %.2f)", ov[1].s, ov[1].a)
	}
	for name, r := range out {
		if math.Abs(r[2].a-r[0].a) > 0.3 {
			t.Fatalf("%s: Narbensteifigkeit ändert den Zylinder nach Fadenzug um %.2f dpt – erwartet wenig", name, r[2].a-r[0].a)
		}
		if math.Abs(r[1].b-r[1].a) > 1.2 || r[1].a-r[1].s > 1.5 {
			t.Fatalf("%s: Fadenzug/Umbau ändern den Zylinder um mehr als gut 1 dpt (%.2f / %.2f / %.2f)", name, r[1].s, r[1].a, r[1].b)
		}
	}
	if fe[1].a < 4 {
		t.Fatalf("Femto-Sektor nach Fadenzug %.2f dpt – erwartet mehrere dpt", fe[1].a)
	}
}

// Weiche Narbe in einem Sektor: nach dem Fadenzug trägt die Wunde über 2 Uhrzeiten nur einen Bruchteil
// (ganze Dicke oder nur hintere Hälfte, Wunde dicht). Elastisch bleibt der Zylinder klein.
func TestNarbeSektor(t *testing.T) {
	if testing.Short() {
		t.Skip("lang")
	}
	_, mp := build(t, func(c *cornea.Config) {
		c.Graft.Enable, c.Graft.HostKC, c.Graft.DiamMm, c.Eye.CylD = true, false, 8, 0
		c.Graft.Suture.Kind = "double"
		c.Graft.ScarFactor = 0.5
	})
	xs := fem.Copy(mp.X)
	cyl := func(f float64, post bool) float64 {
		m := mp.Clone()
		md := m.Md
		for e, tr := range md.M.Tris {
			cx := (xs[tr[0]][0] + xs[tr[1]][0] + xs[tr[2]][0]) / 3
			cy := (xs[tr[0]][1] + xs[tr[1]][1] + xs[tr[2]][1]) / 3
			d := math.Abs(math.Remainder(math.Atan2(cy, cx)-math.Pi/2, 2*math.Pi)) * 180 / math.Pi
			if math.Abs(math.Hypot(cx, cy)-4) >= 0.3 || d > 30 {
				continue
			}
			L := m.Lay[e]
			for l := range L {
				if !post || l >= len(L)/2 {
					L[l].Mult *= f
					L[l].MultMu *= f
				}
			}
		}
		m.UpdateMaterial()
		md.Tendons = nil
		x := fem.Copy(xs)
		md.Solve(x, 80, 1e-6)
		B := Topography(m, x)
		t.Logf("Sektor 60° Steifigkeit %.2f hinten %v: Zyl nach Fadenzug %.2f Achse %.0f Irr %.2f", f, post, B.Cyl, B.Axis, IrregRMS(B, 1.5))
		return B.Cyl
	}
	c0 := cyl(1, false)
	c1, c2, c3 := cyl(0.3, false), cyl(0.1, false), cyl(0.03, false)
	p3 := cyl(0.03, true)
	if !(c1 > c0 && c2 > c1 && c3 > c2) {
		t.Fatalf("weichere Narbe sollte mehr Zylinder geben: %.2f %.2f %.2f %.2f", c0, c1, c2, c3)
	}
	if c3-c0 > 1 || p3-c0 > 0.5 {
		t.Fatalf("weicher Sektor gibt elastisch %.2f / %.2f dpt – erwartet unter 1 dpt", c3-c0, p3-c0)
	}
}

// Stufentiefe (Femto): Transplantatrand höher oder tiefer als der Wirt, rundum oder in einem Sektor.
// Die Stufe wirkt in der Schale als S-förmiger Knick im Nahtstreifen und gibt kaum Zylinder.
func TestStufentiefe(t *testing.T) {
	if testing.Short() {
		t.Skip("lang")
	}
	run := func(mm, deg float64) (dk, cs, cf float64) {
		m, mp := build(t, func(c *cornea.Config) {
			c.Graft.Enable, c.Graft.HostKC, c.Graft.DiamMm, c.Eye.CylD = true, false, 8, 0
			c.Graft.Suture.Kind = "double"
			c.Graft.Femto.Profile, c.Graft.Femto.PostMm = "tophat", 9
			c.Graft.Femto.SeatMm, c.Graft.Femto.SeatDeg, c.Graft.Femto.SeatPosDeg = mm, deg, 90
		})
		A, B := Topography(m, m.X), Topography(mp, mp.X)
		ma := mp.Clone()
		ma.Md.Tendons = nil
		x := fem.Copy(mp.X)
		ma.Md.Solve(x, 80, 1e-6)
		C := Topography(ma, x)
		t.Logf("Rand %+.2f mm, Sektor %3.0f°: mit Fäden Zyl %.2f | nach Fadenzug ΔSimK %+.2f Zyl %.2f Achse %.0f Irr %.2f",
			mm, deg, B.Cyl, (C.Ks+C.Kf-A.Ks-A.Kf)/2, C.Cyl, C.Axis, IrregRMS(C, 1.5))
		return (C.Ks + C.Kf - A.Ks - A.Kf) / 2, B.Cyl, C.Cyl
	}
	kUp, _, cUp := run(0.1, 0)
	kDn, _, _ := run(-0.1, 0)
	_, s60, c60 := run(0.1, 60)
	_, _, m60 := run(-0.1, 60)
	_, _, c90 := run(0.1, 90)
	if cUp > 0.05 || kUp <= 0 || kDn >= 0 {
		t.Fatalf("Stufe rundum: Zylinder %.2f, ΔSimK %+.2f/%+.2f – erwartet kein Zylinder, vorstehend steiler, versenkt flacher", cUp, kUp, kDn)
	}
	if c60 > 0.3 || m60 > 0.3 || c90 > 0.3 || s60 > 0.3 {
		t.Fatalf("Stufe 0,1 mm im Sektor: Zylinder %.2f/%.2f/%.2f (mit Fäden %.2f) – erwartet unter 0,3 dpt", c60, m60, c90, s60)
	}
}

// Spender beim Schnitt noch gequollen: gleichmäßig wie Untergröße (flacher, kein Zylinder), ein stärker gequollener
// Sektor wie ein weiter geschnittener Sektor (Zylinder schon mit Fäden).
func TestSpenderQuellung(t *testing.T) {
	if testing.Short() {
		t.Skip("lang")
	}
	run := func(u, s, deg float64) (dk, cs, cf float64) {
		m, mp := build(t, func(c *cornea.Config) {
			c.Graft.Enable, c.Graft.HostKC, c.Graft.DiamMm, c.Eye.CylD = true, false, 8, 0
			c.Graft.Suture.Kind = "double"
			c.Graft.DonorSwellPct, c.Graft.DonorSwellSecPct, c.Graft.DonorSwellSecDeg, c.Graft.DonorSwellSecPosDeg = u, s, deg, 90
		})
		A, B := Topography(m, m.X), Topography(mp, mp.X)
		ma := mp.Clone()
		ma.Md.Tendons = nil
		x := fem.Copy(mp.X)
		ma.Md.Solve(x, 80, 1e-6)
		C := Topography(ma, x)
		t.Logf("Fläche %.0f %%, Sektor %.0f %% über %.0f°: mit Fäden Zyl %.2f | nach Fadenzug ΔSimK %+.2f Zyl %.2f Irr %.2f",
			u, s, deg, B.Cyl, (C.Ks+C.Kf-A.Ks-A.Kf)/2, C.Cyl, IrregRMS(C, 1.5))
		return (C.Ks + C.Kf - A.Ks - A.Kf) / 2, B.Cyl, C.Cyl
	}
	k1, _, c1 := run(1, 0, 0)
	_, s1, f1 := run(0, 1, 60)
	_, s2, f2 := run(0, 2, 60)
	if c1 > 0.05 || k1 > -0.3 {
		t.Fatalf("gleichmäßig 1 %%: Zylinder %.2f, ΔSimK %+.2f – erwartet kein Zylinder, flacher", c1, k1)
	}
	if f1 < 1 || f2 < 1.7*f1 || s1 < 0.7*f1 || s2 < 0.7*f2 {
		t.Fatalf("Sektor 1/2 %%: Zylinder nach Fadenzug %.2f/%.2f, mit Fäden %.2f/%.2f – erwartet mehrere dpt, etwa linear, schon mit Fäden", f1, f2, s1, s2)
	}
}

// Tophat: lamelläres Interface zwischen hinterem Flansch und Wirtsstufe (4,0–4,5 mm) schlecht verheilt. Ungebundene
// Lamellen tragen Zug, aber kaum Biegung (Modellannahme: Biegung und Membran im Sektor herabgesetzt, nach Fadenzug).
func TestInterfaceSektor(t *testing.T) {
	if testing.Short() {
		t.Skip("lang")
	}
	_, mp := build(t, func(c *cornea.Config) {
		c.Graft.Enable, c.Graft.HostKC, c.Graft.DiamMm, c.Eye.CylD = true, false, 8, 0
		c.Graft.Suture.Kind = "double"
		c.Graft.Femto.Profile, c.Graft.Femto.PostMm = "tophat", 9
	})
	xs := fem.Copy(mp.X)
	run := func(deg, fD, fM float64) float64 {
		m := mp.Clone()
		md := m.Md
		for e, tr := range md.M.Tris {
			cx := (xs[tr[0]][0] + xs[tr[1]][0] + xs[tr[2]][0]) / 3
			cy := (xs[tr[0]][1] + xs[tr[1]][1] + xs[tr[2]][1]) / 3
			d := math.Abs(math.Remainder(math.Atan2(cy, cx)-math.Pi/2, 2*math.Pi)) * 180 / math.Pi
			if r := math.Hypot(cx, cy); r < 4.0 || r > 4.5 || (deg < 360 && d > deg/2) {
				continue
			}
			md.El[e].D *= fD
			md.El[e].Mm *= fM
			md.El[e].K1m *= fM
		}
		md.UpdateBending()
		md.Tendons = nil
		x := fem.Copy(xs)
		md.Solve(x, 80, 1e-6)
		C := Topography(m, x)
		t.Logf("Interface %3.0f°: Biegung ×%.2f, Membran ×%.2f → Zyl nach Fadenzug %.2f Irr %.2f", deg, fD, fM, C.Cyl, IrregRMS(C, 1.5))
		return C.Cyl
	}
	if c := math.Max(math.Max(run(360, 0.25, 1), run(60, 0.25, 1)), math.Max(run(60, 0.05, 0.2), run(120, 0.05, 0.2))); c > 0.5 {
		t.Fatalf("schwaches Interface gibt %.2f dpt – erwartet unter 0,5 dpt", c)
	}
}

// quellfeld: Quellung (Schnittrand = 1) einer Spenderhornhaut in Organkultur, die Wasser über den skleralen Schnittrand
// aufnimmt und über die Flächen abgibt: Δe = e/λ², Rand 8 mm um (off, 0), je Scherenschnitt {Mitte °, Breite °, mm schmaler}.
func quellfeld(off float64, cuts [][3]float64, lam float64) func(x, y float64) float64 {
	const n, d = 191, 0.1
	e := make([]float64, n*n)
	in := make([]bool, n*n)
	for i := 0; i < n; i++ {
		for j := 0; j < n; j++ {
			x, y := -9.5+float64(i)*d-off, -9.5+float64(j)*d
			rb := 8.0
			for _, c := range cuts {
				if math.Abs(math.Remainder(math.Atan2(y, x)*180/math.Pi-c[0], 360)) <= c[1]/2 {
					rb = 8 - c[2]
				}
			}
			e[i*n+j] = 1
			in[i*n+j] = math.Hypot(x, y) < rb
		}
	}
	for it, w := 0, 1.93; it < 600; it++ {
		for i := 1; i < n-1; i++ {
			for j := 1; j < n-1; j++ {
				if k := i*n + j; in[k] {
					e[k] += w * ((e[k-1]+e[k+1]+e[k-n]+e[k+n])/(4+d*d/lam/lam) - e[k])
				}
			}
		}
	}
	return func(x, y float64) float64 {
		a, b := (x+9.5)/d, (y+9.5)/d
		i, j := int(a), int(b)
		p, q := a-float64(i), b-float64(j)
		return (1-p)*(1-q)*e[i*n+j] + p*(1-q)*e[(i+1)*n+j] + (1-p)*q*e[i*n+j+1] + p*q*e[(i+1)*n+j+1]
	}
}

// Ungleich gequollener Spender als ortsabhängige Eigendehnung: nach dem Entquellen schrumpft jedes Element um ε(x, y).
// Dezentrierte Exzision gibt fast nur einen cos-θ-Anteil (kaum Zylinder), Scherenschnitte einen cos-2θ-Anteil.
func TestQuellfeld(t *testing.T) {
	if testing.Short() {
		t.Skip("lang")
	}
	m0, mp := build(t, func(c *cornea.Config) {
		c.Graft.Enable, c.Graft.HostKC, c.Graft.DiamMm, c.Eye.CylD = true, false, 8, 0
		c.Graft.Suture.Kind = "double"
	})
	A := Topography(m0, m0.X)
	run := func(name string, eps func(x, y float64) float64) (dk, cs, cf float64) {
		m := mp.Clone()
		md := m.Md
		x := fem.Copy(mp.X)
		for st := 1; st <= 3; st++ {
			for e, tr := range md.M.Tris {
				cx, cy := m.Centroid(e)
				if math.Hypot(cx, cy) >= 4 {
					continue
				}
				f := 1 - eps(cx, cy)*float64(st)/3
				a, b, c := m.Ref[tr[0]], m.Ref[tr[1]], m.Ref[tr[2]]
				md.ElemRef(e, a, fem.Add(a, fem.Scale(fem.Sub(b, a), f)), fem.Add(a, fem.Scale(fem.Sub(c, a), f)), md.El[e].FibG)
			}
			md.Solve(x, 80, 1e-6)
		}
		B := Topography(m, x)
		md.Tendons = nil
		md.Solve(x, 80, 1e-6)
		C := Topography(m, x)
		dk = (C.Ks + C.Kf - A.Ks - A.Kf) / 2
		t.Logf("%-32s mit Fäden Zyl %.2f | nach Fadenzug ΔSimK %+.2f Zyl %.2f", name, B.Cyl, dk, C.Cyl)
		return dk, B.Cyl, C.Cyl
	}
	k1, _, c1 := run("gleichmäßig 1 %", func(x, y float64) float64 { return 0.01 })
	if math.Abs(k1+0.56) > 0.15 || c1 > 0.05 {
		t.Fatalf("gleichmäßig 1 %%: ΔSimK %+.2f, Zylinder %.2f – erwartet wie TestSpenderQuellung", k1, c1)
	}
	// Schnittrand nur in 2 Uhrzeiten gequollen (3 % lateral), Eindringweg senkrecht / Tophat aus der Diffusionsrechnung
	rim := func(w float64) func(x, y float64) float64 {
		return func(x, y float64) float64 {
			if math.Abs(math.Remainder(math.Atan2(y, x)-math.Pi/2, 2*math.Pi)) > math.Pi/6 {
				return 0
			}
			return 0.03 * math.Exp(-(4-math.Hypot(x, y))/w)
		}
	}
	_, _, v := run("Randsektor senkrecht 0,23 mm", rim(0.231))
	_, _, h := run("Randsektor Tophat 0,38 mm", rim(0.381))
	if h < v || h-v > 1 {
		t.Fatalf("Randsektor: senkrecht %.2f, Tophat %.2f dpt", v, h)
	}
	scale := func(g func(x, y float64) float64) func(x, y float64) float64 {
		return func(x, y float64) float64 { return 0.05 * g(x, y) }
	}
	_, _, dez := run("1 mm dezentriert", scale(quellfeld(1, nil, 2)))
	_, _, s1 := run("Schere 90°, 1,5 mm schmaler", scale(quellfeld(0, [][3]float64{{90, 90, 1.5}}, 2)))
	_, _, s2 := run("Schere 2 × 60° gegenüber", scale(quellfeld(0, [][3]float64{{90, 60, 1.5}, {270, 60, 1.5}}, 2)))
	if dez > 0.2 || s1 < 2*dez || s2 < s1 || s2 > 2 {
		t.Fatalf("Exzision: dezentriert %.2f, Schere %.2f, zwei Scherenschnitte %.2f dpt", dez, s1, s2)
	}
}

// Spender mit Descemet-Falten geschnitten: Das Stroma quillt nur in der Dicke, die Hinterfläche ist beim Schnitt um c
// gestaucht. Nach dem Entquellen ist der Spender hinten um c·R weiter, vorn gleich (Mittel c·R/2, Winkel atan(c·R/t)).
func TestFaltenSchnitt(t *testing.T) {
	if testing.Short() {
		t.Skip("lang")
	}
	const tw = 0.6 // Wunddicke (mm)
	run := func(name string, f func(g *cornea.Graft)) (cs, cf float64) {
		_, mp := build(t, func(c *cornea.Config) {
			c.Graft.Enable, c.Graft.HostKC, c.Graft.DiamMm, c.Eye.CylD = true, false, 8, 0
			c.Graft.Suture.Kind = "double"
			c.Graft.Femto.Profile, c.Graft.Femto.PostMm, c.Graft.Femto.ManualPosDeg = "tophat", 9, 90
			f(&c.Graft)
		})
		ma := mp.Clone()
		ma.Md.Tendons = nil
		x := fem.Copy(mp.X)
		ma.Md.Solve(x, 80, 1e-6)
		cs, cf = Topography(mp, mp.X).Cyl, Topography(ma, x).Cyl
		t.Logf("%-16s mit Fäden Zyl %.2f | nach Fadenzug %.2f", name, cs, cf)
		return
	}
	c := 0.02
	gp, al := c*4/2, math.Atan(c*4/tw)*180/math.Pi
	_, r := run("rundum 2 %", func(g *cornea.Graft) { g.DonorCutDeg = al })
	_, s := run("Sektor 60° 2 %", func(g *cornea.Graft) {
		g.Femto.ManualDeg, g.Femto.ManualGapMm, g.Femto.ManualCutDeg = 60, -gp, -al
	})
	o0, o := run("oval 2 %", func(g *cornea.Graft) { g.HostOvalMm, g.HostOvalAxDeg = 2*gp, 0 })
	if r > 0.05 || o < 0.5 || o > 1.5 || s < 1.2 || s > 3 || o < o0 {
		t.Fatalf("Falten beim Schnitt: rundum %.2f, Sektor %.2f, oval %.2f → %.2f dpt", r, s, o0, o)
	}
}

// dezOval: Ovalität (mm, lang − kurz) einer Öffnung, deren Schnittkreis (Radius a) um dx gegen den Hornhautscheitel
// versetzt ist. xd = Lage beim Schnitt (angedockt oder frei). Die Schnittpunkte werden ins Ausgangsauge x0 übertragen und
// als Bogen vom eigenen Mittelpunkt auf der angepassten Kugel gemessen.
func dezOval(m *cornea.Model, x0, xd []fem.Vec, a, dx float64) float64 {
	const n = 72
	me := m.Mesh
	R := 7.8
	pts := make([]fem.Vec, n)
	var c fem.Vec
	apex := x0[me.Node(0, 0)]
	ctr := fem.Vec{apex[0], apex[1], apex[2] - R}
	for k := range pts {
		f := 2 * math.Pi * float64(k) / n
		px, py := dx+a*math.Cos(f), a*math.Sin(f)
		r, u := math.Hypot(px, py), math.Atan2(py, px)/(2*math.Pi)*float64(me.NM)
		if u < 0 {
			u += float64(me.NM)
		}
		j, w := int(u)%me.NM, u-math.Floor(u)
		var p fem.Vec
		for q, col := range []int{j, (j + 1) % me.NM} {
			wq := w
			if q == 0 {
				wq = 1 - w
			}
			for i := 1; i < me.NR; i++ {
				n0, n1 := me.Node(i-1, col), me.Node(i, col)
				r0, r1 := math.Hypot(xd[n0][0], xd[n0][1]), math.Hypot(xd[n1][0], xd[n1][1])
				if r1 >= r {
					l := (r - r0) / math.Max(r1-r0, 1e-12)
					p = fem.Add(p, fem.Scale(fem.Add(fem.Scale(x0[n0], 1-l), fem.Scale(x0[n1], l)), wq))
					break
				}
			}
		}
		pts[k] = fem.Sub(p, ctr)
		c = fem.Add(c, fem.Scale(pts[k], 1.0/n))
	}
	nrm := func(v fem.Vec) fem.Vec { return fem.Scale(v, 1/math.Sqrt(fem.Dot(v, v))) }
	c = nrm(c)
	s := make([]float64, n)
	e1 := nrm(fem.Vec{c[2], 0, -c[0]})
	e2 := fem.Vec{c[1]*e1[2] - c[2]*e1[1], c[2]*e1[0] - c[0]*e1[2], c[0]*e1[1] - c[1]*e1[0]}
	var c2, s2 float64
	for k, p := range pts {
		q := nrm(p)
		s[k] = R * math.Acos(math.Min(1, fem.Dot(q, c)))
		th := math.Atan2(fem.Dot(q, e2), fem.Dot(q, e1))
		c2 += 2 * s[k] * math.Cos(2*th) / n
		s2 += 2 * s[k] * math.Sin(2*th) / n
	}
	return 4 * math.Hypot(c2, s2)
}

// Dezentriertes Andocken: Der Schnittkreis liegt um dx neben dem Scheitel (Kontaktfläche zentriert); Vergleich mit einem
// ebenso versetzten senkrechten Schnitt und einem gekippten Trepan. Zylinder aus der Ovalität im Zwilling.
func TestDezentriertesAndocken(t *testing.T) {
	if testing.Short() {
		t.Skip("lang")
	}
	m, _ := build(t, func(c *cornea.Config) { c.Graft.Enable = false; c.Eye.KMeanD, c.Eye.CylD = 43, 0 })
	x0 := m.X
	mc := m.Clone()
	ant := m.Anterior(x0)
	off := make([]float64, len(ant))
	for i := range ant {
		off[i] = ant[i][2] - x0[i][2]
	}
	mc.Md.Fried = false
	mc.Md.Plate = &fem.Plate{Z: ant[0][2], Kpen: 1000, AntOff: off}
	x := fem.Copy(x0)
	for d, rc := 0.1, 0.0; d < 3 && rc < 4.3; d += 0.05 {
		mc.Md.Plate.Z = ant[0][2] - d
		mc.Md.Solve(x, 60, 1e-5)
		rc = contactRadius(mc, x, off, mc.Md.Plate.Z)
	}
	cyl := func(f func(g *cornea.Graft)) (float64, float64) {
		_, mp := build(t, func(c *cornea.Config) {
			c.Graft.Enable, c.Graft.HostKC, c.Graft.DiamMm, c.Eye.CylD = true, false, 8, 0
			c.Graft.Suture.Kind = "double"
			f(&c.Graft)
		})
		ma := mp.Clone()
		ma.Md.Tendons = nil
		y := fem.Copy(mp.X)
		ma.Md.Solve(y, 80, 1e-6)
		return Topography(mp, mp.X).Cyl, Topography(ma, y).Cyl
	}
	if o := dezOval(m, x0, x, 4, 0); o > 0.005 {
		t.Fatalf("zentriert: Oval %.4f mm – erwartet 0", o)
	}
	for _, dx := range []float64{0.25, 0.5, 1} {
		oF, oV := dezOval(m, x0, x, 4, dx), dezOval(m, x0, x0, 4, dx)
		sF, cF := cyl(func(g *cornea.Graft) { g.HostOvalMm = oF })
		_, cV := cyl(func(g *cornea.Graft) { g.HostOvalMm = oV })
		t.Logf("Versatz %.2f mm: Oval Femto %.3f mm, senkrecht %.3f mm → Zylinder Femto %.2f mit Fäden / %.2f nach Fadenzug, senkrecht %.2f", dx, oF, oV, sF, cF, cV)
		if cF > 1.5 || oF > oV+0.01 {
			t.Fatalf("Versatz %.2f mm: Femto-Oval %.3f gegen %.3f mm, Zylinder %.2f – erwartet nicht größer als senkrecht", dx, oF, oV, cF)
		}
	}
	for _, a := range []float64{5, 10} {
		s, c := cyl(func(g *cornea.Graft) { g.HostTiltDeg = a })
		t.Logf("Schnitt um %.0f° gekippt: Zylinder mit Fäden %.2f, nach Fadenzug %.2f", a, s, c)
	}
}

// Torischer Spender in rundem Wirt: Die Ruhelage (Elemente, Gelenke) des Spenders stammt aus einem Auge mit Zylinder.
// Gleiche Maschen im Grundriss = senkrecht rund geschnitten, der Bogen ist im steilen Meridian also länger. Dazu ein Schnitt
// im gequollenen Zustand: Hinterfläche je Meridian um Δ·κ(θ) gestaucht (nur Krümmungsunterschied) oder zusätzlich ungleiche
// Quellung parallel bzw. quer zum steilen Meridian (90°), als affine Streckung ±k wie in applyGraftFit.
func TestSpenderAstigmatismus(t *testing.T) {
	if testing.Short() {
		t.Skip("lang")
	}
	_, mp := build(t, func(c *cornea.Config) {
		c.Graft.Enable, c.Graft.HostKC, c.Graft.DiamMm, c.Eye.CylD = true, false, 8, 0
		c.Graft.Suture.Kind = "double"
	})
	own := 0.0
	run := func(cyl, k float64) (float64, float64) {
		d, _ := build(t, func(c *cornea.Config) { c.Graft.Enable = false; c.Eye.CylD, c.Eye.CylAxisDeg = cyl, 90 })
		own = Topography(d, d.X).Cyl
		m := mp.Clone()
		md := m.Md
		in := func(n int) bool { return math.Hypot(m.Ref[n][0], m.Ref[n][1]) < 4-1e-6 }
		x := fem.Copy(mp.X)
		th0 := append([]float64(nil), md.Theta0...)
		pos := func(n int, f float64) fem.Vec {
			p := fem.Add(fem.Scale(m.Ref[n], 1-f), fem.Scale(d.Ref[n], f))
			return fem.Vec{p[0] * (1 - f*k), p[1] * (1 + f*k), p[2]}
		}
		for st := 1; st <= 3; st++ {
			f := float64(st) / 3
			for e, tr := range md.M.Tris {
				if cx, cy := m.Centroid(e); math.Hypot(cx, cy) < 4 {
					md.ElemRef(e, pos(tr[0], f), pos(tr[1], f), pos(tr[2], f), md.El[e].FibG)
				}
			}
			for h, hg := range m.Mesh.Hinges {
				if in(hg.E0) && in(hg.E1) && in(hg.O0) && in(hg.O1) {
					md.Theta0[h] = th0[h] + f*(d.Md.Theta0[h]-th0[h])
				}
			}
			md.UpdateBending()
			md.Solve(x, 80, 1e-6)
		}
		B := Topography(m, x)
		md.Tendons = nil
		md.Solve(x, 80, 1e-6)
		return B.Cyl, Topography(m, x).Cyl
	}
	z0, z1 := run(0, 0)
	if z0 > 0.05 || z1 > 0.05 {
		t.Fatalf("runder Spender: Zylinder %.2f/%.2f – erwartet 0", z0, z1)
	}
	const q = 0.005 // 2 % Unterschied der hinteren Stauchung: ±0,02 mm Radius bei 4 mm
	for _, c := range []float64{0, 1, 2, 3} {
		a0, a1 := run(c, 0)
		t.Logf("Spender %.0f dpt (im eigenen Auge %.2f): mit Fäden %.2f, nach Fadenzug %.2f", c, own, a0, a1)
		if c > 0 && (a1 < 0.3*c || a1 > 2*c) {
			t.Fatalf("Spender %.0f dpt: nach Fadenzug %.2f dpt", c, a1)
		}
		for _, du := range []float64{0.1, 0.3} {
			b0, b1 := run(c, du*c/337.5*4/2/2/4) // Δ·Δκ·R / 2 (Mittel über die Dicke) / 2 (Amplitude) / R
			t.Logf("   + Restquellung %.0f µm, rundum gleich dick: %.2f / %.2f", du*1000, b0, b1)
			if math.Abs(b1-a1) > 0.3 {
				t.Fatalf("Krümmungsunterschied allein ändert den Zylinder um %.2f dpt", b1-a1)
			}
		}
		p0, p1 := run(c, q)
		n0, n1 := run(c, -q)
		t.Logf("   + ungleiche Quellung 2 %% (≈ 130 µm): steil stärker %.2f / %.2f, flach stärker %.2f / %.2f", p0, p1, n0, n1)
		if c > 0 && !(p1 > a1 && n1 < p1) {
			t.Fatalf("Spender %.0f dpt: gleichsinnig %.2f, gegensinnig %.2f", c, p1, n1)
		}
	}
}

// Prüfstand 1: Wie stark hängen die Empfindlichkeiten der Fehlpassung (8 mm, ohne Naht) am Netz und an der Steifigkeit?
// Ovale Öffnung 0,2 mm, eine Kardinalnaht um 0,1 mm versetzt, Sektor von 2 Uhrzeiten 0,04 mm weiter, Übergröße 0,25 mm.
func TestPruefstandFehlpassung(t *testing.T) {
	if testing.Short() {
		t.Skip("lang")
	}
	run := func(name string, v func(c *cornea.Config)) [4]float64 {
		one := func(f func(g *cornea.Graft)) (float64, float64) {
			m, mp := build(t, func(c *cornea.Config) {
				c.Graft.Enable, c.Graft.HostKC, c.Graft.DiamMm, c.Eye.CylD = true, false, 8, 0
				v(c)
				f(&c.Graft)
			})
			A, B := Topography(m, m.X), Topography(mp, mp.X)
			return (B.Ks + B.Kf - A.Ks - A.Kf) / 2, B.Cyl
		}
		var r [4]float64
		_, r[0] = one(func(g *cornea.Graft) { g.HostOvalMm = 0.2 })
		_, r[1] = one(func(g *cornea.Graft) { g.Card2Deg = 0.1 / 4 * 180 / math.Pi })
		_, r[2] = one(func(g *cornea.Graft) {
			g.Femto.Profile, g.Femto.PostMm, g.Femto.ManualPosDeg, g.Femto.ManualDeg, g.Femto.ManualGapMm = "tophat", 9, 90, 60, 0.04
		})
		r[3], _ = one(func(g *cornea.Graft) { g.OversizeMm = 0.25 })
		t.Logf("%-18s oval %.2f | Kardinalnaht %.2f | Sektor %.2f | Übergröße ΔSimK %+.2f", name, r[0], r[1], r[2], r[3])
		return r
	}
	s := run("Netz 20×40", func(c *cornea.Config) {})
	f := run("Netz 30×60", func(c *cornea.Config) { c.Numerics.Rings, c.Numerics.Meridians = 30, 60 })
	w := run("Steifigkeit ×0,5", func(c *cornea.Config) { c.Eye.Stiffness = 0.5 })
	h := run("Steifigkeit ×2", func(c *cornea.Config) { c.Eye.Stiffness = 2 })
	for i := 0; i < 3; i++ {
		if math.Abs(f[i]/s[i]-1) > 0.15 {
			t.Fatalf("Netz: Größe %d ändert sich um %.0f %% (%.2f → %.2f)", i, 100*(f[i]/s[i]-1), s[i], f[i])
		}
		if math.Abs(w[i]/s[i]-1) > 0.3 || math.Abs(h[i]/s[i]-1) > 0.3 {
			t.Fatalf("Steifigkeit: Größe %d %.2f / %.2f / %.2f", i, w[i], s[i], h[i])
		}
	}
	// Übergröße: Randomisierte Studie (Shoja 2007, Keratokonus): 0,25 mm mehr Übergröße = 0,7 dpt steilere Keratometrie.
	// Der Zwilling liegt beim 1,5- bis 3-Fachen; hier nur als Spanne festgehalten.
	if s[3] < 0.7 || s[3] > 2.5 {
		t.Fatalf("Übergröße 0,25 mm: ΔSimK %+.2f dpt – erwartet 0,7 bis 2,5", s[3])
	}
}

// Prüfstand 2: Fadenspannung. Der Zylinder aus der Naht hängt stark an der Spannung und daran, ob sie um den Umfang gleich
// ist. 1,25 g je Stich trägt bei 16 Stichen gerade die Wandspannung (p·R/2 · Umfang ≈ 20 g bei 15 mmHg).
// Danach: Wie viel bleibt nach dem Fadenzug, wenn das Gewebe um die Wunde in der Lage mit Fäden spannungsfrei umgebaut ist?
func TestPruefstandNaht(t *testing.T) {
	if testing.Short() {
		t.Skip("lang")
	}
	res := map[float64][3]float64{}
	for _, g := range []float64{0.5, 1.25} {
		_, mp := build(t, func(c *cornea.Config) {
			c.Graft.Enable, c.Graft.HostKC, c.Graft.DiamMm, c.Eye.CylD = true, false, 8, 0
			c.Numerics.Meridians = 48
			c.Graft.Suture.Kind, c.Graft.Suture.TensionG = "double", g
		})
		set := func(f func(i int, th float64) float64) (*cornea.Model, []fem.Vec, float64) {
			m := mp.Clone()
			for i := range m.Md.Tendons {
				td := &m.Md.Tendons[i]
				p := m.X[m.Md.M.Tris[td.TA][0]]
				td.T *= f(i, math.Atan2(p[1], p[0]))
			}
			x := fem.Copy(mp.X)
			m.Md.Solve(x, 120, 1e-6)
			return m, x, Topography(m, x).Cyl
		}
		_, _, loose := set(func(i int, th float64) float64 {
			if i == 0 {
				return 0
			}
			return 1
		})
		_, _, tight := set(func(i int, th float64) float64 {
			if i == 0 {
				return 2
			}
			return 1
		})
		m, xs, un := set(func(i int, th float64) float64 { return 1 + 0.2*math.Cos(2*th) })
		// Umbau: Elemente und Gelenke bis 1 mm beidseits der Wunde spannungsfrei in der Lage mit Fäden, dann Fadenzug
		md := m.Md
		in := func(p fem.Vec) bool { return math.Abs(math.Hypot(p[0], p[1])-4) < 1 }
		for e, tr := range md.M.Tris {
			if in(fem.Scale(fem.Add(fem.Add(xs[tr[0]], xs[tr[1]]), xs[tr[2]]), 1.0/3)) {
				md.ElemRef(e, xs[tr[0]], xs[tr[1]], xs[tr[2]], md.El[e].FibG)
			}
		}
		for h, hg := range md.M.Hinges {
			if in(fem.Scale(fem.Add(xs[hg.E0], xs[hg.E1]), 0.5)) {
				md.Theta0[h] = fem.Dihedral(xs[hg.O0], xs[hg.O1], xs[hg.E0], xs[hg.E1])
			}
		}
		md.UpdateBending()
		md.Tendons = nil
		x := fem.Copy(xs)
		md.Solve(x, 120, 1e-6)
		rest := Topography(m, x).Cyl
		t.Logf("Spannung %.2f g: ein Stich locker %.2f, ein Stich doppelt %.2f, ±20 %% zwischen zwei Meridianen %.2f dpt; nach Umbau und Fadenzug %.2f dpt (%.0f %%)",
			g, loose, tight, un, rest, 100*rest/un)
		res[g] = [3]float64{loose, un, rest / un}
	}
	lo, hi := res[0.5], res[1.25]
	if lo[1] < 0.8 || hi[1] < 3*lo[1] || hi[0] < 2 {
		t.Fatalf("ungleiche Spannung: %.2f dpt bei 0,5 g, %.2f bei 1,25 g; lockerer Stich %.2f – erwartet deutlich und überproportional", lo[1], hi[1], hi[0])
	}
	if hi[2] < 0.1 || hi[2] > 0.6 {
		t.Fatalf("nach Umbau bleiben %.0f %% – erwartet ein Teil (10 bis 60 %%)", 100*hi[2])
	}
}
