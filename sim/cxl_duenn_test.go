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

// Endotheldosis und Zellverlust gegen die veröffentlichten Serien. Ohne Quellung sah Kymionis et al. 2012 bei
// 374 µm dünnstem Stroma (nach Dextran-Riboflavin dünner) −10,7 % Zellen; mit hypoosmolarer Quellung fanden
// Raiskup 2011 (337 → 452 µm), Gu 2014 (381 → 444) und Nassaralla 2013 (330 → 418) keine Abnahme.
func TestCXLEndothelLiteratur(t *testing.T) {
	dose := func(st, swell float64, ribo bool) (float64, float64) {
		c := cornea.Default().CXL
		c.SwellToUm, c.SwellRibo = swell, ribo
		p := cornea.NewPlan(c, cornea.ProtocolByKey("dresden"), st)
		return p.B.EndoDose(), p.B.EndoLossPct()
	}
	d, v := dose(374*0.853, 0, true) // Dextran-Riboflavin entquillt vor der Bestrahlung
	t.Logf("Kymionis 2012: %.2f J/cm², Verlust %.1f %% (gemessen −10,7 %%)", d, v)
	if v < 6 || v > 18 {
		t.Fatalf("Zellverlust %.1f %% passt nicht zu Kymionis 2012", v)
	}
	for _, c := range []struct {
		n      string
		st, sw float64
	}{{"Raiskup 2011", 337, 452}, {"Gu 2014", 381, 444}, {"Nassaralla 2013", 330, 418}} {
		d, v := dose(c.st, c.sw, true)
		t.Logf("%s: %.2f J/cm², Verlust %.1f %%", c.n, d, v)
		if v > 1 {
			t.Fatalf("%s: %.1f %% Verlust, gemessen wurde keine Abnahme", c.n, v)
		}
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
	t.Logf("340 µm – ohne %.2f J (%.1f %%), Riboflavin %.2f J (%.1f %%), nachgetropft %.2f J (%.1f %%), Wasser %.2f J (%.1f %%)",
		ohne.B.EndoDose(), ohne.B.EndoLossPct(), ribo.B.EndoDose(), ribo.B.EndoLossPct(),
		halt.B.EndoDose(), halt.B.EndoLossPct(), wasser.B.EndoDose(), wasser.B.EndoLossPct())
	if !(halt.B.EndoDose() < ribo.B.EndoDose() && ribo.B.EndoDose() < ohne.B.EndoDose()) {
		t.Fatal("Reihenfolge der Endotheldosis stimmt nicht")
	}
	if ribo.B.EndoLossPct() > 1 || ohne.B.EndoLossPct() < 3 {
		t.Fatal("Quellung mit Riboflavin muss den Zellverlust deutlich senken")
	}
	if wasser.B.EndoDose() <= ohne.B.EndoDose() {
		t.Fatal("steriles Wasser darf das Endothel nicht schützen")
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
	if s.MarginUm < cornea.CXLMarginUm-2 || s.B.EndoLossPct() > 1 || s.DepthUm >= p.DepthUm {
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
