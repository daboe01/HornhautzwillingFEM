// Copyright © 2026 Prof. Dr. Daniel Böhringer, Klinik für Augenheilkunde, Universitätsklinikum Freiburg.
// Alle Rechte vorbehalten. Nur für Forschung sowie Aus- und Weiterbildung, kein Medizinprodukt.

package sim

import (
	"math"
	"testing"

	"hornhautzwilling/cornea"
)

// Quellung und Entquellung gegen Wolf et al. 2009 (Cornea 28:524): 1194 ± 227 µm nach im Median 19 Tagen Organkultur,
// 601 ± 99 µm nach 22 h und 513 ± 49 µm nach 44 h in 5 % Dextran. Angepasst sind nur Dextran-Druck und ruhende Schicht
// (an die beiden Mittelwerte der Entquellung); Quellung und Streuung nach 22 h sind Vorhersagen.
func TestOrgankulturWolf(t *testing.T) {
	c := cornea.Default().Culture
	ti := newCulTissue(545, 50)
	run := func(start, T, pump, pd, layer float64) float64 {
		H := make([]float64, CulCells)
		for i := range H {
			H[i] = CulHVivo
			if start > 0 {
				H[i] = ti.hydration(start)
			}
		}
		return culRun(ti, H, T, pump, pd, layer, 100, 1)[1]
	}
	const h = 3600.0
	pd := c.ColloidII * 1000
	swell := run(0, 19*24*h, 0, 0, 0)
	d22, d44 := run(1194, 22*h, 0, pd, c.LayerMm), run(1194, 44*h, 0, pd, c.LayerMm)
	sd := (run(1421, 22*h, 0, pd, c.LayerMm) - run(967, 22*h, 0, pd, c.LayerMm)) / 2
	fast := run(1194, 6*h, 0, pd, 0)
	pump := run(0, 7*24*h, 4900, 0, 0)
	t.Logf("Quellung 19 Tage %.0f µm (1194 ± 227); Entquellung 22 h %.0f (601), 44 h %.0f (513); Streuung 22 h ± %.0f (± 99); ohne ruhende Schicht nach 6 h schon %.0f; mit Pumpe 4,9 kPa Tag 7 %.0f", swell, d22, d44, sd, fast, pump)
	if math.Abs(swell-1194) > 227 || math.Abs(d22-601) > 15 || math.Abs(d44-513) > 15 || sd < 60 || sd > 130 {
		t.Fatal("weicht von Wolf 2009 ab")
	}
	if fast > 600 || math.Abs(pump-620) > 25 {
		t.Fatal("ruhende Schicht oder Pumpe wirken nicht wie erwartet")
	}
	// Gleichgewicht: ohne Schicht muss der Quelldruck dem Dextran-Druck entsprechen
	eq := run(1194, 72*h, 0, pd, 0)
	if want := (ti.epi + ti.hd*(1+CulRhoDry*math.Log(CulGammaPa/pd))) * 1e6; math.Abs(eq-want) > 1 {
		t.Fatalf("Gleichgewicht %.1f statt %.1f µm", eq, want)
	}
}

// Gezählte Zelldichte: Die Hinterfläche wird beim Entquellen größer, die gezählte Dichte sinkt ohne Zelltod um einige
// Prozent; Wolf 2009 zählte nach 24 h 7,0 % und nach 30 h 7,4 % weniger.
func TestOrgankulturZelldichte(t *testing.T) {
	if testing.Short() {
		t.Skip("lang")
	}
	c := cornea.Default()
	c.Eye.AgeY = 70
	c.Culture.Enable, c.Culture.DaysI, c.Culture.StartIIUm = true, 0, 1194
	d := c
	c.Culture.FoldsAbsorb = false // glatte Hinterfläche
	r, err := RunCulture(c)
	if err != nil {
		t.Fatal(err)
	}
	at := func(h float64) float64 { return 100 * (1 - linInterp(r.HII, r.CountII, h)/r.CountII[0]) }
	t.Logf("scheinbarer Verlust 24 h %.1f %%, 30 h %.1f %%, 72 h %.1f %%; Falten ab %.0f µm, verschwinden nach %.0f h", at(24), at(30), at(72), r.FoldUm, r.FoldEndH)
	if at(24) < 6 || at(24) > 13 || at(30) < at(24) || at(72) > 15 {
		t.Fatal("scheinbarer Zellverlust außerhalb der erwarteten Größenordnung")
	}
	if r.FoldUm < 800 || r.FoldUm > 950 || r.FoldEndH < 6 || r.FoldEndH > 16 {
		t.Fatal("Faltenbeginn nicht wie erwartet")
	}
	// Standard: Falten nehmen die überschüssige Fläche auf, die Dichte auf ebenen Stellen hängt nicht von der Dicke ab
	r, err = RunCulture(d)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(r.CountII) - 1; r.CountII[n] != r.CountII[0] {
		t.Fatal("mit Falten darf die Dicke die Dichte auf ebenen Stellen nicht ändern")
	}
}

// Fläche in Falten gegen eigene Endothelbilder (Hornhautbank, ab 2019): angepasst sind Medium I und der Tag nach dem Umsetzen,
// der Tag des Umsetzens (Abnahme um 25 %, Aufnahme laut Arbeitsanweisung nach wenigstens 4–6 h) ist Vorhersage.
func TestOrgankulturFalten(t *testing.T) {
	c := cornea.Default()
	c.Eye.AgeY = 70
	c.Culture.Enable, c.Culture.DaysI, c.Culture.PumpKPa = true, 7, 4.9
	r, err := RunCulture(c)
	if err != nil {
		t.Fatal(err)
	}
	at := func(h float64) float64 { return linInterp(r.HII, r.FoldII, h) }
	drop := func(h float64) float64 { return 100 * (1 - at(h)/at(0)) }
	t.Logf("Medium I %.0f µm: %.1f %% (Bilder 24,4); nach 24 h %.1f %% (12,6); Abnahme nach 3 / 4 / 5 / 6 h %.0f / %.0f / %.0f / %.0f %% (Bilder 25 %%, nicht angepasst); Filmtheorie: Ende nach %.0f h", r.StartUm, at(0), at(24), drop(3), drop(4), drop(5), drop(6), r.FoldEndH)
	if math.Abs(at(0)-24.4) > 1 || math.Abs(at(24)-12.6) > 0.5 {
		t.Fatal("angepasste Faltenfläche verfehlt")
	}
	if drop(4) < 15 || drop(4) > 40 {
		t.Fatal("Tag des Umsetzens passt nicht zu den Bildern")
	}
	if culFoldArea(1194) > 80 || culFoldArea(1194) < culFoldArea(700) {
		t.Fatal("Fortschreibung unplausibel")
	}
}
