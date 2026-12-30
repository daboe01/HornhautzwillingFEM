// Copyright © 2026 Prof. Dr. Daniel Böhringer, Klinik für Augenheilkunde, Universitätsklinikum Freiburg.
// Alle Rechte vorbehalten. Nur für Forschung sowie Aus- und Weiterbildung, kein Medizinprodukt.

package sim

import (
	"math"
	"math/rand"
	"testing"
)

// TestMosaikZustand: Fotos aus neuen Mosaiken in bekanntem Zustand (andere Zufallszahlen als die Vergleichsmosaike), mit
// Klickfehler 5 %. Gezählt wird, wie oft der Zustand stimmt, offen bleibt oder falsch ist.
func TestMosaikZustand(t *testing.T) {
	rng := rand.New(rand.NewSource(77))
	in, all := 0, 0
	for _, f := range []struct {
		n    string
		kind int
		v    float64
		want string
	}{{"fließend (10 Schritte)", mosFlow, 10, "fliessend"}, {"fließend (100 Schritte)", mosFlow, 100, "fliessend"}, {"eingerastet", mosRest, 0, "eingerastet"},
		{"frischer Verlust 25 %", mosMove, .25, "bewegung"}, {"frischer Verlust 55 %", mosMove, .55, "bewegung"}} {
		sheet := refSheet(f.kind, f.v, 2000, rng)
		for _, w := range []float64{9, 13} {
			H := [][2]float64{{-w / 2, -w / 2}, {w / 2, -w / 2}, {w / 2, w / 2}, {-w / 2, w / 2}}
			got := map[string]int{}
			lo, hi := 0.0, 0.0
			const K = 8
			for k := 0; k < K; k++ {
				X, Y := sheet.window(H, w, 0.05, rng)
				q := MosaicRequest{ClickPx: 0.05 * 40, UmPerPx: 0.5}
				for i := range X {
					q.Points = append(q.Points, [2]float64{X[i]*40 + 500, Y[i]*40 + 500})
				}
				r, err := AnalyzeMosaic(q)
				if err != nil {
					t.Fatal(err)
				}
				got[r.State]++
				lo, hi = lo+r.LossLo/K, hi+r.LossHi/K
				if r.DensityCI[0] <= 2500 && r.DensityCI[1] >= 2500 {
					in++
				}
				all++
			}
			wrong := K - got[f.want] - got["unklar"]
			t.Logf("%-24s Kante %2.0f Zellen: %v; Verlust %.0f–%.0f %%", f.n, w, got, lo, hi)
			if wrong > 1 || w > 10 && got[f.want] < 6 {
				t.Errorf("%s: %d von %d richtig, %d falsch", f.n, got[f.want], K, wrong)
			}
		}
	}
	t.Logf("wahre mittlere Dichte im angegebenen Bereich: %d von %d", in, all)
	if in < all*8/10 {
		t.Error("Bereich der Dichte zu eng")
	}
}

// TestMosaikBeispiele: Die Beispiele der Oberfläche müssen auch ohne gemessenen Klickfehler den genannten Zustand ergeben.
func TestMosaikBeispiele(t *testing.T) {
	for _, z := range []string{"fliessend", "eingerastet", "bewegung"} {
		n := 0
		for k := int64(0); k < 6; k++ {
			_, p, um, _, _ := MosaicExample(z, 40+k)
			r, err := AnalyzeMosaic(MosaicRequest{Points: p, UmPerPx: um})
			if err != nil {
				t.Fatal(err)
			}
			if r.State == z {
				n++
			} else {
				t.Logf("%s → %s %v", z, r.State, r.Weights)
				if r.State != "unklar" {
					t.Errorf("Beispiel %s als %s gedeutet", z, r.State)
				}
			}
		}
		if t.Logf("%s: %d von 6", z, n); n < 5 {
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
