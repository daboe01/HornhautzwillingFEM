// Copyright © 2026 Prof. Dr. Daniel Böhringer, Klinik für Augenheilkunde, Universitätsklinikum Freiburg.
// Alle Rechte vorbehalten. Nur für Forschung sowie Aus- und Weiterbildung, kein Medizinprodukt.

package sim

import (
	"math"
	"math/rand"
	"testing"

	"hornhautzwilling/cornea"
)

// Ruhendes Mosaik (Form am Rechenmodell; Abgleich mit Messungen in TestEndothelHandzaehlung) und Wundschluss gegen Bhogal 2016 (1-mm-Streifen, ohne
// Zusätze oder angereichert: 39 bzw. 31 % offen nach 2 Tagen, zu nach 4 Tagen, 719 Zellen/mm² in der Wunde).
func TestEndothelMosaikUndWunde(t *testing.T) {
	c := cornea.Default().Culture
	c.CellsPerMm, c.WoundMm, c.DeathPct = 1500, 1, 0
	r := RunCells(c)
	o2 := linInterp(r.WDay, r.WOpen, 2)
	t.Logf("Form %.3f, Sechsecke %.0f %%, Streuung %.2f; Wunde nach 2 Tagen %.0f %% offen, zu nach %.1f Tagen, Dichte %.0f", r.Shape, r.Hex, r.CV, o2, r.WCloseD, r.WDens)
	if math.Abs(r.Shape-3.80) > 0.02 || r.Hex < 55 || r.Hex > 72 {
		t.Fatal("Zellform weicht ab")
	}
	if r.WCloseD < 3 || r.WCloseD > 4.8 || o2 < 20 || o2 > 45 || math.Abs(r.WDens-719) > 150 {
		t.Fatal("Wundschluss weicht von Bhogal 2016 ab")
	}
	if n := len(r.Loss) - 1; r.Loss[n] != 0 || r.Flat[n] != 0 {
		t.Fatal("ohne Zelltod darf sich im verklemmten Mosaik nichts ändern")
	}
}

// TestEndothelHandzaehlung: Das ruhende Mosaik, mit den gemessenen Zählfehlern gezählt, gegen Handzählungen der Hornhautbank
// (96 gleiche Bilder, Mittel der auswertbaren: Streuung 0,208, Sechsecke 47,8 %, Form 3,912, Versatz 9,0 %; zweite Handzählung
// 0,219 und 45,7 %). Die Schwelle EndoJam ist an diese Werte angepasst; der Test hält die Anpassung fest, er beweist sie nicht.
func TestEndothelHandzaehlung(t *testing.T) {
	rng := rand.New(rand.NewSource(11))
	const w = 11.0
	H := [][2]float64{{-w / 2, -w / 2}, {w / 2, -w / 2}, {w / 2, w / 2}, {-w / 2, w / 2}}
	m := func(jam float64) (z [4]float64) {
		s := refSheet(mosRest, jam, 3000, rng)
		const K = 200
		for k := 0; k < K; k++ {
			for a, v := range statOf(openMosaic(s.window(H, w, handErr, rng))).vec() {
				z[a] += v / K
			}
		}
		return
	}
	z, old := m(EndoJam), m(0.065)
	t.Logf("Schwelle %.3f: Form %.3f, Sechsecke %.1f %%, Streuung %.3f, Versatz %.1f %%; frühere Schwelle 0,065: %.3f, %.1f %%, %.3f, %.1f %%",
		EndoJam, z[0], 100*z[1], z[2], 100*z[3], old[0], 100*old[1], old[2], 100*old[3])
	if math.Abs(z[2]-0.213) > 0.02 || math.Abs(z[1]-0.468) > 0.04 || math.Abs(z[0]-3.912) > 0.02 || math.Abs(z[3]-0.09) > 0.01 {
		t.Error("ruhendes Mosaik passt nicht mehr zu den Handzählungen")
	}
	if old[2] < 0.25 {
		t.Error("frühere Schwelle müsste zu ungleiche Zellen ergeben")
	}
}

// Zelltod an Falten: verklemmt sieht die Zählung auf flachen Stellen nur einen Teil, fließend fast alles.
func TestEndothelFalten(t *testing.T) {
	c := cornea.Default().Culture
	c.DeathPct = 0.5
	a := RunCells(c)
	c.Flow = true
	b := RunCells(c)
	n, k := len(a.Loss)-1, len(b.Loss)-1
	t.Logf("verklemmt: wirklich %.1f, gezählt %.1f %%; fließend: %.1f, %.1f %%", a.Loss[n], a.Flat[n], b.Loss[k], b.Flat[k])
	if q := a.Flat[n] / a.Loss[n]; q > 0.7 || q < 0.2 {
		t.Fatal("verklemmtes Mosaik: Verhältnis nicht wie erwartet")
	}
	if q := b.Flat[k] / b.Loss[k]; q < 0.8 || q > 1.1 {
		t.Fatal("fließendes Mosaik: Dichte gleicht sich nicht aus")
	}
}
