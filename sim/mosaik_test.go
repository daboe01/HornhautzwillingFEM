// Copyright © 2026 Prof. Dr. Daniel Böhringer, Klinik für Augenheilkunde, Universitätsklinikum Freiburg.
// Alle Rechte vorbehalten. Nur für Forschung sowie Aus- und Weiterbildung, kein Medizinprodukt.

package sim

import (
	"math"
	"math/rand"
	"testing"
)

// passt: „ausgeglichen“ ist für ruhende und fließende Mosaike richtig, aber weniger genau.
func passt(state, want string) bool {
	return state == want || state == "ausgeglichen" && (want == "fliessend" || want == "eingerastet")
}

// TestMosaikZustand: Fotos aus neuen Mosaiken in bekanntem Zustand (andere Zufallszahlen als die Vergleichsmosaike), einmal
// sorgfältig geklickt (Klickfehler 5 % gemessen, nichts vergessen), einmal mit den Zählfehlern der Routine. Falsche Aussagen
// müssen selten sein; mit Routinefehlern darf das Ergebnis offen bleiben.
func TestMosaikZustand(t *testing.T) {
	rng := rand.New(rand.NewSource(77))
	const K, w = 12, 13.0
	H := [][2]float64{{-w / 2, -w / 2}, {w / 2, -w / 2}, {w / 2, w / 2}, {-w / 2, w / 2}}
	var sum [2]struct{ exakt, passt, unklar, falsch, n int }
	in := 0
	for _, f := range []struct {
		n    string
		kind int
		v    float64
		want string
	}{{"fließend (100 Schritte)", mosFlow, 100, "fliessend"}, {"eingerastet", mosRest, EndoJam, "eingerastet"}, {"eingerastet, ungleicher", mosRest, .03, "eingerastet"},
		{"frischer Verlust 25 %", mosMove, .25, "bewegung"}, {"frischer Verlust 55 %", mosMove, .55, "bewegung"}} {
		sheet := refSheet(f.kind, f.v, 2000, rng)
		for m, e := range []countErr{{click: 0.05}, handErr} {
			got := map[string]int{}
			for k := 0; k < K; k++ {
				X, Y := sheet.window(H, w, e, rng)
				q := MosaicRequest{UmPerPx: 0.5}
				if m == 0 {
					q.ClickPx = e.click * 40
				}
				for i := range X {
					q.Points = append(q.Points, [2]float64{X[i]*40 + 500, Y[i]*40 + 500})
				}
				r, err := AnalyzeMosaic(q)
				if err != nil {
					t.Fatal(err)
				}
				got[r.State]++
				S := &sum[m]
				S.n++
				switch {
				case r.State == f.want:
					S.exakt++
				case passt(r.State, f.want):
					S.passt++
				case r.State == "unklar":
					S.unklar++
				default:
					S.falsch++
				}
				if m == 0 && r.DensityCI[0] <= 2500 && r.DensityCI[1] >= 2500 {
					in++
				}
			}
			t.Logf("%-24s %-10s %v", f.n, []string{"sorgfältig", "Routine"}[m], got)
		}
	}
	for m, S := range sum {
		t.Logf("%s: %d Fotos, genau %d, ausgeglichen (richtig) %d, unklar %d, falsch %d", []string{"sorgfältig", "Routine"}[m], S.n, S.exakt, S.passt, S.unklar, S.falsch)
		if S.falsch > S.n/12 {
			t.Error("zu viele falsche Aussagen")
		}
	}
	if sum[0].exakt+sum[0].passt < sum[0].n*6/10 {
		t.Error("sorgfältig geklickte Fotos zu selten zugeordnet")
	}
	t.Logf("wahre mittlere Dichte im angegebenen Bereich: %d von %d", in, sum[0].n)
	if in < sum[0].n*8/10 {
		t.Error("Bereich der Dichte zu eng")
	}
}

// TestMosaikBeispiele: Die Beispiele der Oberfläche (mit bekanntem Klickfehler) dürfen nicht falsch gedeutet werden.
func TestMosaikBeispiele(t *testing.T) {
	for _, z := range []string{"fliessend", "eingerastet", "bewegung"} {
		n := 0
		for k := int64(0); k < 6; k++ {
			_, p, um, click, _, _ := MosaicExample(z, 40+k)
			r, err := AnalyzeMosaic(MosaicRequest{Points: p, UmPerPx: um, ClickPx: click})
			if err != nil {
				t.Fatal(err)
			}
			if passt(r.State, z) {
				n++
			} else if r.State != "unklar" {
				t.Errorf("Beispiel %s als %s gedeutet", z, r.State)
			}
		}
		if t.Logf("%s: %d von 6", z, n); n < 4 {
			t.Errorf("Beispiel %s nur %d-mal erkannt", z, n)
		}
	}
}

// TestMosaikGedaechtnis: Kommt das Mosaik nach einem Verlust zur Ruhe, ist der Verlust an der Form nicht mehr zu sehen.
func TestMosaikGedaechtnis(t *testing.T) {
	rng := rand.New(rand.NewSource(5))
	W := math.Sqrt(1500 / 2700e-6)
	form := func(loss float64) mosStat {
		s := newEndoSheet(2700, W, W, rng)
		s.L = 80
		s.keep(func(int) bool { return rng.Float64() >= loss })
		for k := 0; k < 200; k++ {
			s.sweep(EndoJam, EndoStep)
		}
		return statOf(openMosaic(s.x, s.y))
	}
	a, b := form(0), form(0.4)
	t.Logf("ohne Verlust: Form %.3f, Sechsecke %.0f %%, Streuung %.2f; 40 %% Verlust, beruhigt: %.3f, %.0f %%, %.2f", a.Q, 100*a.Hex, a.CV, b.Q, 100*b.Hex, b.CV)
	if math.Abs(a.Q-b.Q) > 0.015 || math.Abs(a.Hex-b.Hex) > 0.06 || math.Abs(a.CV-b.CV) > 0.05 {
		t.Error("Form nach beruhigtem Verlust verändert")
	}
}

// TestMosaikUnsinn: zufällige Punkte sind kein Endothel, zu wenige werden abgelehnt.
func TestMosaikUnsinn(t *testing.T) {
	rng := rand.New(rand.NewSource(9))
	var q MosaicRequest
	for i := 0; i < 200; i++ {
		q.Points = append(q.Points, [2]float64{rng.Float64() * 900, rng.Float64() * 900})
	}
	r, err := AnalyzeMosaic(q)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%s, Anpassung %.1g", r.Title, r.Fit)
	if r.State != "fremd" {
		t.Error("Zufallspunkte als Endothel gedeutet")
	}
	if _, err := AnalyzeMosaic(MosaicRequest{Points: q.Points[:20]}); err == nil {
		t.Error("20 Punkte angenommen")
	}
	q.Points[3][0] = math.NaN()
	if _, err := AnalyzeMosaic(q); err == nil {
		t.Error("NaN angenommen")
	}
}
