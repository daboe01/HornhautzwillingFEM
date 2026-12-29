// Copyright © 2026 Prof. Dr. Daniel Böhringer, Klinik für Augenheilkunde, Universitätsklinikum Freiburg.
// Alle Rechte vorbehalten. Nur für Forschung sowie Aus- und Weiterbildung, kein Medizinprodukt.

package penta

import (
	"errors"
	"image"
	"math"
	"testing"
)

func printout(s float64, front, thickness func(x, y float64) float64) image.Image {
	return Synthetic(Print{Front: front, Thick: thickness, BFSmm: 7.45, ThickTop: 380, ThickStep: 5, Scale: s, ApexUm: thickness(0, 0), MinUm: 497})
}

func cone(h, sd, x0, y0 float64) func(x, y float64) float64 {
	return func(x, y float64) float64 {
		return h*math.Exp(-((x-x0)*(x-x0)+(y-y0)*(y-y0))/(2*sd*sd)) + .8*(x*x-y*y) - 6
	}
}

func pachy(x, y float64) float64 { return 520 + 7*(x*x+y*y) - 25*math.Exp(-(x*x+(y+.8)*(y+.8))/2) }

// TestSynthetic: bekannte Flächen kommen in zwei Bildgrößen auf wenige µm genau zurück, ein Kegel bleibt erhalten.
func TestSynthetic(t *testing.T) {
	for _, s := range []float64{1, .72} {
		for _, h := range []float64{0, 15, 35, 60} {
			f := cone(h, 1.2, .4, -.9)
			r, err := Read(printout(s, f, pachy), Options{})
			if err != nil {
				t.Fatal(err)
			}
			if !r.Front.OK || !r.Thick.OK {
				t.Fatalf("Größe %.2f Kegel %.0f: vorn %q (%d/%d), Dicke %q (%d/%d)", s, h, r.Front.Reason, r.Front.Numbers, r.Front.Checked, r.Thick.Reason, r.Thick.Numbers, r.Thick.Checked)
			}
			if r.BFSmm != 7.45 {
				t.Errorf("BFS %.2f statt 7,45", r.BFSmm)
			}
			ef, et := rms(r.Front.fit, f, 2.5), rms(r.Thick.fit, pachy, 2.5)
			t.Logf("Größe %.2f, Kegel %2.0f µm: Fehler vorn %.2f µm, Dicke %.2f µm; Stufen %.1f/%.1f; Zahlen %d/%d", s, h, ef, et, r.Front.StepUm, r.Thick.StepUm, r.Front.Numbers, r.Front.Checked)
			if r.Front.StepUm != 2.5 || r.Thick.StepUm != 5 {
				t.Errorf("Farbstufe %.1f/%.1f statt 2,5/5 µm", r.Front.StepUm, r.Thick.StepUm)
			}
			if ef > 1.2 || et > 3 {
				t.Errorf("Fehler zu groß: vorn %.2f µm, Dicke %.2f µm", ef, et)
			}
		}
	}
}

func rms(a, b func(x, y float64) float64, r float64) float64 {
	s, m, n := 0., 0., 0.
	for i := 0; i < gridN*gridN; i++ {
		if x, y := gridXY(i); math.Hypot(x, y) <= r {
			d := a(x, y) - b(x, y)
			s, m, n = s+d*d, m+d, n+1
		}
	}
	return math.Sqrt(s/n - m/n*m/n)
}

// TestRejects: Überlauf der Farbskala und fremde Bilder werden mit Begründung abgelehnt.
func TestRejects(t *testing.T) {
	r, err := Read(printout(1, cone(230, 1.6, 0, 0), pachy), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if r.Front.OK || r.Front.Reason == "" {
		t.Errorf("überlaufende Vorderfläche nicht abgelehnt")
	}
	t.Log(r.Front.Reason)
	if _, err := Read(image.NewRGBA(image.Rect(0, 0, 1600, 1100)), Options{}); !errors.Is(err, ErrLayout) {
		t.Errorf("leeres Bild: %v", err)
	}
}

// TestSeite: OD/OS wird ohne fremde Texterkennung gelesen; ohne Beschriftung bleibt die Seite leer.
func TestSeite(t *testing.T) {
	for _, s := range []float64{1, .72, .6} {
		for _, eye := range []string{"R", "L", ""} {
			im := toRGB(Synthetic(Print{Front: cone(20, 1.2, .4, -.9), Thick: pachy, BFSmm: 7.45, ThickTop: 380, ThickStep: 5, Scale: s, Eye: eye}))
			L, ok := locate(im)
			if !ok {
				t.Fatal("Karten nicht gefunden")
			}
			if g := readSide(im, L); g != eye {
				t.Errorf("Größe %.2f: Seite %q statt %q", s, g, eye)
			}
		}
	}
}
