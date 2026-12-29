// Copyright © 2026 Prof. Dr. Daniel Böhringer, Klinik für Augenheilkunde, Universitätsklinikum Freiburg.
// Alle Rechte vorbehalten. Nur für Forschung sowie Aus- und Weiterbildung, kein Medizinprodukt.

package sim

import (
	"math"
	"math/rand"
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
	return RunCXLEndo(mp), mp
}

// Eichung der Schadenskurve an der Serie von Kymionis et al. 2012: 14 Augen, dünnstes Stroma nach Abrasio
// 373,9 ± 22,9 µm (340 bis 399), Dresden-CXL ohne Quellung; zentrale Zelldichte nach einem Jahr im Mittel −10,7 %
// (2733 → 2441), das schlechteste Auge 1448 Zellen/mm² (etwa −45 %). Unter Dextran-Riboflavin wird das Stroma vor der
// Bestrahlung etwa 55 µm dünner (Kaya 2012). Gerechnet wird jedes Auge der Serie: Bei einer steilen Kurve bestimmen
// die dünnsten Augen den Mittelwert, ein Auge mittlerer Dicke allein träfe ihn nicht. Annahmen: Dicken normalverteilt
// im berichteten Bereich; das schlechteste Auge ist das dünnste.
func TestCXLEndothelEichung(t *testing.T) {
	pr := cornea.ProtocolByKey("dresden")
	loss := func(st float64) float64 {
		return cornea.NewPlan(cornea.Default().CXL, pr, st-cornea.CXLSoakThinUm).B.EndoLossPct()
	}
	const n = 400
	sum, w := 0.0, 0.0
	for i := 0; i < n; i++ {
		st := 340 + (399-340)*(float64(i)+0.5)/n
		g := math.Exp(-0.5 * math.Pow((st-373.9)/22.9, 2))
		sum, w = sum+g*loss(st), w+g
	}
	mean, duenn, mittel, dick := sum/w, loss(340), loss(373.9), loss(399)
	t.Logf("Serie: Mittel %.1f %% (gemessen 10,7), dünnstes Auge %.0f %% (gemessen etwa 45), Auge mittlerer Dicke %.1f %%, dickstes %.1f %%", mean, duenn, mittel, dick)
	if math.Abs(mean-10.7) > 1.5 || duenn < 38 || duenn > 52 {
		t.Fatal("Schadenskurve passt nicht mehr zur Serie von Kymionis 2012")
	}
	if mittel > 0.7*mean || dick > 2 {
		t.Fatal("die dünnsten Augen müssen den Mittelwert bestimmen")
	}
	// Mit hypoosmolarer Quellung fanden Raiskup 2011, Gu 2014 und Nassaralla 2013 keine Abnahme.
	for _, c := range []struct {
		n      string
		st, sw float64
	}{{"Raiskup 2011", 337, 452}, {"Gu 2014", 381, 444}, {"Nassaralla 2013", 330, 418}} {
		x := cornea.Default().CXL
		x.SwellToUm = c.sw
		p := cornea.NewPlan(x, pr, c.st)
		t.Logf("%s: UV %.2f J/cm², photodynamisch %.2f, Zelltod an der dünnsten Stelle %.2f %%", c.n, p.B.EndoDose(), p.B.EndoPDT(), p.B.EndoLossPct())
		if p.B.EndoLossPct() > 1 {
			t.Fatalf("%s: %.1f %% Zelltod, gemessen wurde keine Abnahme", c.n, p.B.EndoLossPct())
		}
	}
}

// Karte und Punktrechnung müssen dasselbe sagen: An der dünnsten Stelle der Karte steht die Stromadicke des Plans,
// und dort stirbt der Anteil, den die Punktrechnung nennt. Auf Zellebene bleibt die Dichte nach teilweisem Zelltod
// örtlich vermindert: Das Mosaik verklemmt von selbst, ohne dass eine Regel dafür vorgegeben wäre.
func TestCXLEndothelKarte(t *testing.T) {
	r, mp := kcEndo(t, func(c *cornea.Config) { c.Eye.CCTUm = 350 })
	pl := mp.Plan
	_, sn := endoKill(mp, 0)
	duenn := math.Inf(1)
	for _, v := range sn {
		duenn = math.Min(duenn, v)
	}
	n := len(r.Center) - 1
	d := 100 * (r.Center[n]/r.Rho0 - 1)
	t.Logf("dünnstes Stroma: Plan %.1f µm, Karte %.1f µm; Zelltod dort: Plan %.1f %%, Karte %.1f %%; %d Zellen, zentrale Dichte %.0f → %.0f → %.0f (%.1f %%), Ruhe nach %.2f Tagen, über 10 %% Zelltod auf %.1f mm², ganzes Endothel −%.1f %%",
		pl.StromaUm, duenn, pl.B.EndoLossPct(), r.KillThin, r.Cells, r.Rho0, r.Center[0], r.Center[n], d, r.RestDay, r.KillArea, r.LossPct)
	if math.Abs(duenn-pl.StromaUm) > 2 {
		t.Fatalf("Stromadicke der Karte (%.1f µm) weicht vom Plan (%.1f µm) ab", duenn, pl.StromaUm)
	}
	if math.Abs(r.KillThin-pl.B.EndoLossPct()) > 0.1*pl.B.EndoLossPct()+0.5 {
		t.Fatal("Zelltod an der dünnsten Stelle: Karte und Punktrechnung widersprechen sich")
	}
	if pl.B.EndoLossPct() < 15 || math.Abs(-d-r.KillCenter) > 3 {
		t.Fatal("die zentrale Dichte muss um den Anteil abgestorbener Zellen sinken")
	}
	if r.RestDay < 0 || math.Abs(r.Center[n]/r.Center[0]-1) > 0.03 || r.Open[0] > 0.1 {
		t.Fatal("bei teilweisem Zelltod muss das Mosaik rasch ruhen und die Dichte örtlich vermindert bleiben")
	}
	if r.LossPct >= -d/2 {
		t.Fatal("der Schaden muss örtlich begrenzt sein: Verlust des ganzen Endothels deutlich kleiner als zentral")
	}
}

// Sehr dünne Hornhaut ohne Quellung: Wo fast alle Zellen sterben, liegt die Descemet-Membran frei. Die Zellen am Rand
// der Lücke wandern nach der Schwerpunktregel ein und breiten sich aus, bis das Mosaik ruht. Ob die Lücke gedeckt
// wird, hängt allein daran, wie weit sich eine Zelle ausbreiten kann (EndoCoverMin): bis 350 Zellen/mm² wird sie
// gedeckt, bleibt die Zelle so klein wie in der Wunde nach vier Tagen (700/mm²), bleibt sie offen.
// Vorgegeben ist nur die Ausbreitung der einzelnen Zelle, nicht das Verhalten der Lücke.
func TestCXLEndothelMigration(t *testing.T) {
	if testing.Short() {
		t.Skip("lang")
	}
	r, mp := kcEndo(t, func(c *cornea.Config) { c.Eye.CCTUm = 310 })
	n := len(r.Day) - 1
	t.Logf("dünnstes Stroma %.0f µm: freie Descemet-Membran %.2f → %.2f mm², kleinste Dichte %.0f → %.0f, zentral %.0f → %.0f, gedeckt nach %.1f, Ruhe nach %.1f Tagen",
		mp.Plan.StromaUm, r.Open[0], r.Open[n], r.MinAfter, r.MinEnd, r.Center[0], r.Center[n], r.CloseDay, r.RestDay)
	if r.Open[0] < 1 || r.Open[n] > 0.2*r.Open[0] || r.CloseDay <= 0 {
		t.Fatal("Lücke entsteht nicht oder wird nicht gedeckt")
	}
	if r.MinEnd <= r.MinAfter || r.Center[n] > 0.2*r.Rho0 {
		t.Fatal("Zellen müssen einwandern, die Dichte muss weit unter der normalen bleiben")
	}
	if r.RestDay <= 0 || r.RestDay > 30 {
		t.Fatal("das Mosaik muss in überschaubarer Zeit ruhen")
	}
	// Bis wohin eine Zelle decken kann, entscheidet über das Ergebnis – und nicht eine Regel über Lücken.
	eng, _ := kcEndo(t, func(c *cornea.Config) { c.Eye.CCTUm = 310; c.CXL.EndoCoverMin = 700 })
	t.Logf("nur bis 700/mm² deckbar (Zelle wie in der Wunde nach 4 Tagen): %.2f → %.2f mm² bleiben frei", eng.Open[0], eng.Open[len(eng.Day)-1])
	if eng.Open[len(eng.Day)-1] < 1 || eng.CloseDay >= 0 {
		t.Fatal("mit enger Ausbreitungsgrenze muss die Lücke offen bleiben")
	}
	s, _ := kcEndo(t, func(c *cornea.Config) { c.Eye.CCTUm = 310; c.CXL.SwellToUm = 420 })
	if s.MinAfter < 0.9*s.Rho0 || s.Open[0] > 0.05 {
		t.Fatal("nach Quellung auf 420 µm darf keine Lücke entstehen")
	}
}

// Reserve statt Zelltod an der dünnsten Stelle: Die Höchstdauer richtet sich danach, dass in der Pupille und außerhalb
// eine vorgegebene Zelldichte erhalten bleibt. Mehr Zellen vorher, eine kleinere Vorgabe oder eine Pupille abseits
// des Konus erlauben längere Bestrahlung.
func TestCXLReserve(t *testing.T) {
	mins := func(f func(c *cornea.Config)) float64 {
		c := cornea.Default()
		c.Keratoconus.Enable, c.Keratoconus.Stage = true, 3
		c.Eye.CCTUm = 330
		c.CXL.Enable, c.CXL.EndoByReserve = true, true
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
		return ReserveMinutes(mp)
	}
	base := mins(func(c *cornea.Config) {})
	mehr := mins(func(c *cornea.Config) { c.CXL.EndoCellsPerMm = 3200 })
	wenig := mins(func(c *cornea.Config) { c.CXL.EndoCellsPerMm = 2100 })
	mild := mins(func(c *cornea.Config) { c.CXL.EndoReservePupil = 1500 })
	weg := mins(func(c *cornea.Config) { c.CXL.PupilMm, c.CXL.PupilYMm = 3, 2 })
	t.Logf("Höchstdauer: 2700 Zellen %.1f min, 3200 %.1f, 2100 %.1f; Vorgabe 1500 statt 2000 %.1f; kleine Pupille abseits des Konus %.1f", base, mehr, wenig, mild, weg)
	if !(wenig < base && base < mehr && base < mild && base < weg) {
		t.Fatal("Reihenfolge der Höchstdauern stimmt nicht")
	}
	if wenig > 30 || base <= 0 {
		t.Fatal("bei 2100 Zellen/mm² und 280 µm darf das volle Protokoll die Reserve nicht einhalten")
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
	if ribo.B.EndoLossPct() > 0.2 || ribo.B.EndoLossPct() > ohne.B.EndoLossPct()/10 {
		t.Fatal("Quellung mit Riboflavin muss den Zelltod deutlich senken")
	}
	// Steriles Wasser fügt kein Riboflavin hinzu und nimmt keines weg: am Endothel kommt gleich viel UV an wie ohne
	// Quellung, es trifft dort aber auf verdünntes Riboflavin.
	if math.Abs(wasser.B.EndoDose()/ohne.B.EndoDose()-1) > 0.01 {
		t.Fatal("mit sterilem Wasser muss gleich viel UV am Endothel ankommen wie ohne Quellung")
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

// Deckung: Eine ungeordnete Zellschicht der Dichte rho deckt die Fläche gerade dann, wenn die Zellen bis
// EndoDeckung/√rho reichen. Im Modell gemessen; der Wert entspricht dem Sechseck-Ideal 620,4, die Unordnung kostet
// also nichts. Daraus folgt, was EndoCoverMin bedeutet, und dass die 24 µm des Kulturmodells bis etwa 670 Zellen/mm²
// decken – gerade die Dichte, die Bhogal 2016 in der geschlossenen Wunde fand (719).
func TestEndothelDeckung(t *testing.T) {
	frei := func(rho, L float64) float64 {
		rng := rand.New(rand.NewSource(7))
		W := math.Max(1500, 30*math.Sqrt(1e6/rho))
		s := newEndoSheet(rho, W, W, rng)
		s.L = L
		a := newActiveSheet(s)
		for k := 0; k < 4000; k++ {
			if a.sweep(EndoJam, EndoStep) == 0 {
				break
			}
		}
		ar := 0.0
		for _, c := range s.geo(nil) {
			ar += c.area
		}
		return 100 * math.Max(W*W-ar, 0) / (W * W)
	}
	for _, rho := range []float64{350, 700} {
		L := EndoRadiusFor(rho)
		auf, zu, knapp := frei(rho, 0.85*L), frei(rho, L), frei(rho, 0.97*L)
		t.Logf("%4.0f/mm²: bei %.1f µm %.1f %% frei, bei %.1f µm (−3 %%) %.1f %%, bei %.1f µm (−15 %%) %.1f %%", rho, L, zu, 0.97*L, knapp, 0.85*L, auf)
		if zu > 0.6 || auf < 3 {
			t.Fatal("Deckungsradius stimmt nicht mehr")
		}
	}
	if math.Abs(EndoRadiusFor(667)-EndoLUm) > 1 {
		t.Fatalf("die %.0f µm des Kulturmodells decken nicht bis etwa 670 Zellen/mm²", EndoLUm)
	}
}
