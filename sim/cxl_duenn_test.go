// Copyright © 2026 Prof. Dr. Daniel Böhringer, Klinik für Augenheilkunde, Universitätsklinikum Freiburg.
// Alle Rechte vorbehalten. Nur für Forschung sowie Aus- und Weiterbildung, kein Medizinprodukt.

package sim

import (
	"math"
	"testing"

	"hornhautzwilling/cornea"
)

// plan: CXL-Plan für ein dünnstes Stroma von stromaUm.
func plan(f func(c *cornea.CXL)) cornea.Plan {
	c := cornea.Default().CXL
	c.Protocol = "dresden"
	f(&c)
	return cornea.NewPlan(c, cornea.ProtocolByKey("dresden"), 340)
}

// kcEndo: Keratokonus Stadium 3 mit Dresden-CXL, Endothel ortsaufgelöst über ein Jahr.
func kcEndo(t *testing.T, f func(c *cornea.Config)) (*EndoMapResult, *cornea.Model) {
	c := cornea.Default()
	c.Keratoconus.Enable, c.Keratoconus.Stage = true, 3
	c.CXL.Enable = true
	c.Measure = cornea.Measure{}
	f(&c)
	m, err := cornea.Build(c)
	if err != nil {
		t.Fatal(err)
	}
	mp := m.Clone()
	if err := mp.ApplyInterventions(); err != nil {
		t.Fatal(err)
	}
	return RunCXLEndo(mp, 365), mp
}

// Zelltod am Endothel gegen die veröffentlichten Serien. Ohne Quellung sah Kymionis et al. 2012 bei 374 µm dünnstem
// Stroma (unter Dextran-Riboflavin etwa 55 µm dünner, Kaya 2012) nach einem Jahr −10,7 % zentrale Zelldichte; daran
// ist die Steilheit der Kurve angepasst (verklemmtes Mosaik: die zentrale Dichte bleibt, wie sie nach dem Schaden
// ist). Mit hypoosmolarer Quellung fanden Raiskup 2011, Gu 2014 und Nassaralla 2013 keine Abnahme.
func TestCXLEndothelKarte(t *testing.T) {
	r, mp := kcEndo(t, func(c *cornea.Config) { c.Eye.CCTUm = 369 })
	n := len(r.Center) - 1
	d := 100 * (r.Center[n]/r.Rho0 - 1)
	t.Logf("Kymionis 2012: dünnstes Stroma %.0f µm, zentrale Dichte %.1f %% (gemessen −10,7 %%), Zelltod über 10 %% auf %.1f mm², ganzes Endothel −%.1f %%",
		mp.Plan.StromaUm, d, r.KillArea, r.LossPct)
	if math.Abs(mp.Plan.StromaUm-319) > 6 || d > -7 || d < -15 {
		t.Fatalf("zentrale Dichte %.1f %% bei %.0f µm passt nicht zu Kymionis 2012", d, mp.Plan.StromaUm)
	}
	if r.LossPct >= -d/2 {
		t.Fatal("der Schaden muss örtlich begrenzt sein: Verlust des ganzen Endothels deutlich kleiner als zentral")
	}
	// fließendes Mosaik: die Dichte gleicht sich aus, zentral bleibt nur der Verlust des ganzen Endothels
	f, _ := kcEndo(t, func(c *cornea.Config) { c.Eye.CCTUm = 369; c.CXL.EndoFlow = true })
	df := 100 * (f.Center[len(f.Center)-1]/f.Rho0 - 1)
	t.Logf("fließend: zentrale Dichte nach einem Jahr %.1f %%", df)
	if df < d+3 || df > -f.LossPct+1.5 {
		t.Fatal("fließend muss sich die zentrale Dichte dem Gesamtverlust nähern")
	}
	for _, c := range []struct {
		n      string
		st, sw float64
	}{{"Raiskup 2011", 337, 452}, {"Gu 2014", 381, 444}, {"Nassaralla 2013", 330, 418}} {
		x := cornea.Default().CXL
		x.SwellToUm = c.sw
		p := cornea.NewPlan(x, cornea.ProtocolByKey("dresden"), c.st)
		t.Logf("%s: UV %.2f J/cm², photodynamisch %.2f, Zelltod an der dünnsten Stelle %.1f %%", c.n, p.B.EndoDose(), p.B.EndoPDT(), p.B.EndoLossPct())
		if p.B.EndoLossPct() > 1 {
			t.Fatalf("%s: %.1f %% Zelltod, gemessen wurde keine Abnahme", c.n, p.B.EndoLossPct())
		}
	}
}

// Sehr dünne Hornhaut ohne Quellung: Fällt die Dichte unter 719 Zellen/mm², deckt das Mosaik nicht mehr; Zellen
// wandern vom Rand ein, bis die Lücke zu ist, und die Dichte bleibt dort bei 719 (wie in der Wunde, Bhogal 2016).
// Die Zellzahl bleibt beim Wandern erhalten. Mit Quellung entsteht keine Lücke.
func TestCXLEndothelMigration(t *testing.T) {
	r, mp := kcEndo(t, func(c *cornea.Config) { c.Eye.CCTUm = 310 })
	t.Logf("dünnstes Stroma %.0f µm: kleinste Dichte %.0f → %.0f, Lücke zu nach %.0f Tagen, zentral %.0f → %.0f", mp.Plan.StromaUm, r.MinAfter, r.MinEnd, r.CloseDay, r.Center[0], r.Center[len(r.Center)-1])
	if r.MinAfter >= EndoCover || r.CloseDay <= 0 || math.Abs(r.MinEnd-EndoCover) > 15 {
		t.Fatal("Lücke entsteht nicht oder schließt sich nicht bei 719 Zellen/mm²")
	}
	g := meshGraph(mp.Mesh)
	a, b := 0.0, 0.0
	for i := range r.After {
		a, b = a+r.After[i]*g.area[i], b+r.End[i]*g.area[i]
	}
	if math.Abs(a/b-1) > 1e-6 {
		t.Fatalf("Zellzahl nicht erhalten: %.6f", a/b)
	}
	s, _ := kcEndo(t, func(c *cornea.Config) { c.Eye.CCTUm = 310; c.CXL.SwellToUm = 420 })
	if s.MinAfter < 0.97*s.Rho0 || s.CloseDay != 0 {
		t.Fatal("nach Quellung auf 420 µm darf keine Lücke entstehen")
	}
}

// Streifenwunde in Organkultur (Bhogal 2016): 1 mm breit, nach 2 Tagen noch 31–39 % offen, nach 4 Tagen zu,
// 719 Zellen/mm² in der Wunde. Das Feldmodell trifft den zweiten Tag und die Dichte; der Schluss kommt später.
func TestCXLEndothelWunde(t *testing.T) {
	const h, L, w = 0.02, 3.5, 1.0
	g := chainGraph(L, int(L/h))
	rho, buf := make([]float64, len(g.area)), make([]float64, len(g.area))
	in := func(i int) bool { return math.Abs((float64(i)+0.5)*h-L/2) < w/2 }
	for i := range rho {
		if !in(i) {
			rho[i] = 2700
		}
	}
	open := func() (a float64) {
		for i, v := range rho {
			if v < 0.98*EndoCover {
				a += g.area[i] * (1 - v/EndoCover)
			}
		}
		return 100 * a / w
	}
	o2, zu := -1.0, 0.0
	for d := 0.0; d < 30 && zu == 0; d += g.dt {
		if o2 < 0 && d >= 2 {
			o2 = open()
		}
		if open() < 5 {
			zu = d
		}
		g.step(rho, buf, false)
	}
	s, n := 0.0, 0.0
	for i := range rho {
		if in(i) {
			s, n = s+rho[i], n+1
		}
	}
	t.Logf("nach 2 Tagen %.0f %% offen, zu nach %.1f Tagen, Dichte in der Wunde %.0f", o2, zu, s/n)
	if o2 < 25 || o2 > 42 || zu < 3 || zu > 9 || math.Abs(s/n-719) > 60 {
		t.Fatal("Streifenwunde weicht von Bhogal 2016 ab")
	}
}

// Dünne Hornhaut: Quellen schützt das Endothel, kostet aber vernetzte Tiefe. Steriles Wasser verdünnt das
// Riboflavin und schützt kaum. Geht die Quellung während der Bestrahlung zurück (Nassaralla 2013), steigt die
// Dosis; wird nachgetropft, bleibt sie am niedrigsten.
func TestCXLDuenneHornhaut(t *testing.T) {
	ohne := plan(func(c *cornea.CXL) {})
	ribo := plan(func(c *cornea.CXL) { c.SwellToUm = 420 })
	halt := plan(func(c *cornea.CXL) { c.SwellToUm, c.SwellHalfMin = 420, 0 })
	wasser := plan(func(c *cornea.CXL) { c.SwellToUm, c.SwellRibo = 420, false })
	t.Logf("340 µm, UV-Dosis/photodynamisch/Zelltod – ohne %.2f/%.2f J (%.1f %%), Riboflavin %.2f/%.2f (%.1f %%), nachgetropft %.2f/%.2f (%.1f %%), Wasser %.2f/%.2f (%.1f %%)",
		ohne.B.EndoDose(), ohne.B.EndoPDT(), ohne.B.EndoLossPct(), ribo.B.EndoDose(), ribo.B.EndoPDT(), ribo.B.EndoLossPct(),
		halt.B.EndoDose(), halt.B.EndoPDT(), halt.B.EndoLossPct(), wasser.B.EndoDose(), wasser.B.EndoPDT(), wasser.B.EndoLossPct())
	if !(halt.B.EndoPDT() < ribo.B.EndoPDT() && ribo.B.EndoPDT() < wasser.B.EndoPDT() && wasser.B.EndoPDT() < ohne.B.EndoPDT()) {
		t.Fatal("Reihenfolge der photodynamischen Dosis stimmt nicht")
	}
	if ribo.B.EndoLossPct() > 1 || ohne.B.EndoLossPct() < 3 {
		t.Fatal("Quellung mit Riboflavin muss den Zelltod deutlich senken")
	}
	// Steriles Wasser verdünnt das Riboflavin: mehr UV am Endothel als ohne Quellung, aber weniger Riboflavin dort
	if wasser.B.EndoDose() <= ohne.B.EndoDose() {
		t.Fatal("mit sterilem Wasser muss mehr UV am Endothel ankommen")
	}
	t.Logf("vernetzte Tiefe nach dem Entquellen: ohne %.0f, Riboflavin %.0f µm (Saum %.0f → %.0f)",
		ohne.FinalUm, ribo.FinalUm, ohne.MarginUm, ribo.MarginUm)
	if ribo.FinalUm >= ohne.FinalUm-20 || ribo.MarginUm <= ohne.MarginUm {
		t.Fatal("Quellen muss Saum vergrößern und vernetzte Tiefe nach dem Entquellen verkleinern")
	}
	if math.Abs(ribo.KFactor-cornea.CXLSwellEff) > 1e-9 {
		t.Fatalf("Wirksamkeit nach Quellung %.2f statt %.2f (Kling 2015)", ribo.KFactor, cornea.CXLSwellEff)
	}
}

// sub400 (Hafezi 2021): Statt zu quellen wird die Bestrahlung verkürzt, bis über dem Endothel 70 µm unvernetzt
// bleiben. Die Dauer des Zwillings wird gegen das veröffentlichte Nomogramm geprüft.
func TestCXLSub400(t *testing.T) {
	p := plan(func(c *cornea.CXL) {})
	s := plan(func(c *cornea.CXL) { c.Minutes = p.SafeMin })
	t.Logf("340 µm: %.1f min statt 30; Saum %.0f → %.0f µm, Verlust %.1f → %.1f %%, Tiefe %.0f → %.0f µm",
		p.SafeMin, p.MarginUm, s.MarginUm, p.B.EndoLossPct(), s.B.EndoLossPct(), p.DepthUm, s.DepthUm)
	if s.MarginUm < cornea.CXLMarginUm-2 || s.B.EndoLossPct() > 2 || s.DepthUm >= p.DepthUm {
		t.Fatal("sub400-Dauer hält den Saum nicht ein oder vernetzt nicht flacher")
	}
	// Das übernommene Nomogramm (Hafezi 2021, Tab. 2) und die Optik des Zwillings sind zwei verschiedene Wege;
	// beide müssen mit der Dicke steigen, das Nomogramm ist durchweg kürzer (dort ist Sauerstoff mitgerechnet).
	last, lastN := 0.0, 0.0
	for _, r := range [][2]float64{{250, 3}, {300, 7}, {340, 14}, {380, 23}, {400, 29}} {
		p := cornea.NewPlan(cornea.Default().CXL, cornea.ProtocolByKey("dresden"), r[0])
		t.Logf("  %3.0f µm: Nomogramm %4.1f min (Tab. %2.0f), Optik des Zwillings %4.1f min", r[0], p.Sub400Min, r[1], p.SafeMin)
		if math.Abs(p.Sub400Min-r[1]) > 0.1 {
			t.Fatalf("%.0f µm: Nomogrammwert %.1f statt %.1f min", r[0], p.Sub400Min, r[1])
		}
		if p.Sub400Min <= lastN || p.SafeMin <= last || p.Sub400Min > p.SafeMin {
			t.Fatal("Dauern müssen mit der Dicke steigen, das Nomogramm muss kürzer sein")
		}
		last, lastN = p.SafeMin, p.Sub400Min
	}
	if cornea.Sub400Minutes(200) != 0 || cornea.Sub400Minutes(450) != 0 {
		t.Fatal("außerhalb der Tabelle muss 0 zurückkommen")
	}
}

// Individuelle Grenze statt der pauschalen 400-µm-Regel: Aus Protokoll, Dicke, Quellung und hinnehmbarem Zelltod
// folgt, bis zu welcher Stromadicke das volle Protokoll vertretbar ist und wie lange hier höchstens bestrahlt
// werden darf. Die 400-µm-Regel liegt im Band, das die Unsicherheit der Schadensschwelle aufspannt.
func TestCXLIndividuelleGrenze(t *testing.T) {
	pr := cornea.ProtocolByKey("dresden")
	grenze := func(f func(c *cornea.CXL)) cornea.Plan {
		x := cornea.Default().CXL
		f(&x)
		return cornea.NewPlan(x, pr, 340)
	}
	p := grenze(func(c *cornea.CXL) {})
	t.Logf("Dresden, höchstens %.0f %% Zelltod: sicher bis %.0f µm (Band %.0f…%.0f µm); bei 340 µm höchstens %.1f min statt %.0f, vernetzt %.0f statt %.0f µm",
		p.LossMax, p.SafeUm, p.SafeUmLo, p.SafeUmHi, p.EndoMin, p.B.Minutes, p.EndoDepthUm, p.FinalUm)
	if p.SafeUm < 330 || p.SafeUm > 400 {
		t.Fatalf("individuelle Grenze %.0f µm unplausibel", p.SafeUm)
	}
	if !(p.SafeUmLo < 400 && 400 < p.SafeUmHi) {
		t.Fatal("die 400-µm-Regel muss im Unsicherheitsband liegen")
	}
	if p.EndoMin >= p.B.Minutes || p.EndoDepthUm >= p.FinalUm {
		t.Fatal("unter der Grenze muss kürzer bestrahlt und flacher vernetzt werden")
	}
	// Die beiden Rechnungen müssen zusammenpassen: genau an der Grenze ist die volle Protokolldauer zulässig.
	q := cornea.NewPlan(cornea.Default().CXL, pr, p.SafeUm)
	if math.Abs(q.EndoMin-q.B.Minutes) > 0.5 {
		t.Fatalf("an der Grenze %.0f µm wären %.1f statt %.0f min zulässig", p.SafeUm, q.EndoMin, q.B.Minutes)
	}
	// strenger ⇒ dickeres Stroma nötig; Quellung ⇒ viel dünneres zulässig
	streng, mild := grenze(func(c *cornea.CXL) { c.EndoLossMaxPct = 0.5 }), grenze(func(c *cornea.CXL) { c.EndoLossMaxPct = 5 })
	quell := grenze(func(c *cornea.CXL) { c.SwellToUm = 420 })
	t.Logf("0,5 %% → %.0f µm, 5 %% → %.0f µm, mit Quellung auf 420 µm → %.0f µm", streng.SafeUm, mild.SafeUm, quell.SafeUm)
	if !(mild.SafeUm < p.SafeUm && p.SafeUm < streng.SafeUm) || quell.SafeUm > 250 {
		t.Fatal("Reihenfolge der Grenzen stimmt nicht")
	}
	// Gleiche Fluenz, andere Bestrahlungsstärke: dieselbe Grenze, aber entsprechend kürzere Höchstdauer
	for _, k := range []string{"acc9", "acc30"} {
		a := cornea.NewPlan(cornea.Default().CXL, cornea.ProtocolByKey(k), 340)
		t.Logf("%s: sicher bis %.0f µm, bei 340 µm höchstens %.1f von %.0f min", k, a.SafeUm, a.EndoMin, a.B.Minutes)
		if math.Abs(a.SafeUm-p.SafeUm) > 3 || a.EndoMin/a.B.Minutes > p.EndoMin/p.B.Minutes+0.05 {
			t.Fatalf("%s passt nicht zur Grenze des Standardprotokolls", k)
		}
	}
}
