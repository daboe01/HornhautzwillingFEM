// Copyright © 2026 Prof. Dr. Daniel Böhringer, Klinik für Augenheilkunde, Universitätsklinikum Freiburg.
// Alle Rechte vorbehalten. Nur für Forschung sowie Aus- und Weiterbildung, kein Medizinprodukt.

package pentacam

import (
	"bytes"
	"image/png"
	"math"
	"testing"

	"hornhautzwilling/cornea"
)

// TestRundlauf: Auge mit bekannten Werten → künstlicher Ausdruck → gelesene Karten → angepasstes Auge. Die Werte müssen
// zurückkommen; ein gesundes Auge darf keinen Konus bekommen.
func TestRundlauf(t *testing.T) {
	for _, f := range []struct{ kmax, thin, x, y, cyl, ax float64 }{{0, 0, 0, 0, 1, 90}, {52, 460, .5, -.9, 1.5, 70}, {58, 410, -.6, -1.1, 2.5, 20}} {
		c := cornea.Default()
		c.Eye.CylD, c.Eye.CylAxisDeg = f.cyl, f.ax
		thin := c.Eye.CCTUm
		if f.kmax > 0 {
			k := &c.Keratoconus
			k.Enable, k.KmaxD, k.ThinnestUm, k.XMm, k.YMm = true, f.kmax, f.thin, f.x, f.y
			_, th := cornea.Surface(c, 7.8)
			thin = 1e9
			for x := -3.0; x <= 3; x += .05 {
				for y := -3.0; y <= 3; y += .05 {
					thin = math.Min(thin, th(x, y))
				}
			}
		}
		var buf bytes.Buffer
		if err := png.Encode(&buf, Demo(c, 1)); err != nil {
			t.Fatal(err)
		}
		B, err := AnalyzeFile(buf.Bytes(), DefaultOptions())
		if err != nil {
			t.Fatal(err)
		}
		b := B[0]
		if !b.OK || !b.Geometry {
			t.Fatalf("Kmax %.0f: %s %v", f.kmax, b.Reason, b.Warnings)
		}
		g := b.Config
		t.Logf("Soll Kmax %.0f, dünnste %.0f, Konus (%.1f; %.1f), K %.1f, Zyl %.1f/%.0f°", f.kmax, thin, f.x, f.y, c.Eye.KMeanD, f.cyl, f.ax)
		t.Logf("Ist  Kmax %.1f, dünnste %.0f (%s), Konus %v (%.2f; %.2f) σ %.2f, K %.2f, Zyl %.2f/%.0f°, Q %.2f, CCT %.0f + %.0f; Rest %.1f/%.1f µm; Zelltod %.2f %%",
			b.Fit.KmaxD, b.ThinnestUm, b.ThinnestSrc, b.Fit.Cone, g.Keratoconus.XMm, g.Keratoconus.YMm, g.Keratoconus.WidthMm, g.Eye.KMeanD, g.Eye.CylD, g.Eye.CylAxisDeg, g.Eye.Q, g.Eye.CCTUm, g.Eye.PeriphUm, b.Fit.RestUm, b.Fit.RestDicke, b.CXL.LossPct)
		if math.Abs(b.ThinnestUm-thin) > 3 {
			t.Errorf("dünnste Stelle %.0f statt %.0f µm", b.ThinnestUm, thin)
		}
		if math.Abs(g.Eye.KMeanD-c.Eye.KMeanD) > .5 {
			t.Errorf("K %.2f statt %.2f dpt", g.Eye.KMeanD, c.Eye.KMeanD)
		}
		if d := math.Hypot(g.Eye.CylD*math.Cos(g.Eye.CylAxisDeg*math.Pi/90)-f.cyl*math.Cos(f.ax*math.Pi/90), g.Eye.CylD*math.Sin(g.Eye.CylAxisDeg*math.Pi/90)-f.cyl*math.Sin(f.ax*math.Pi/90)); d > .5 {
			t.Errorf("Zylinder %.2f/%.0f° statt %.2f/%.0f°", g.Eye.CylD, g.Eye.CylAxisDeg, f.cyl, f.ax)
		}
		if b.Fit.Cone != (f.kmax > 0) {
			t.Errorf("Konus %v", b.Fit.Cone)
		}
		if f.kmax > 0 && (math.Abs(b.Fit.KmaxD-f.kmax) > 1.5 || math.Hypot(g.Keratoconus.XMm-f.x, g.Keratoconus.YMm-f.y) > .25) {
			t.Errorf("Konus: Kmax %.1f statt %.1f dpt bei (%.2f; %.2f)", b.Fit.KmaxD, f.kmax, g.Keratoconus.XMm, g.Keratoconus.YMm)
		}
	}
}

// TestGrenze: die Grenze hängt widerspruchsfrei an der Dicke, und genau an ihr liegt der hinnehmbare Zelltod.
func TestGrenze(t *testing.T) {
	o := DefaultOptions()
	l := Evaluate(450, o).LimitPrintUm
	at := Evaluate(l, o)
	t.Logf("Grenze im Ausdruck %.0f µm: Zelltod %.2f %%, Stroma vor UV %.0f, bei UV %.0f µm", l, at.LossPct, at.StromaUm, at.StromaUVUm)
	if math.Abs(at.LossPct-o.LossMaxPct) > .02 {
		t.Errorf("Zelltod an der Grenze %.2f %%", at.LossPct)
	}
	prev := 101.0
	for d := 300.0; d <= 600; d += 10 {
		r := Evaluate(d, o)
		if r.LossPct > prev {
			t.Errorf("Zelltod steigt mit der Dicke bei %.0f µm", d)
		}
		if prev = r.LossPct; r.Individual != (r.MaxMin >= r.FullMin-1e-6) && math.Abs(d-l) > 1 {
			t.Errorf("%.0f µm: Grenze und Höchstdauer widersprechen sich", d)
		}
	}
}

// TestGleicherZelltod: Grenzrechnung und Simulation müssen für dasselbe Auge denselben Zelltod nennen.
func TestGleicherZelltod(t *testing.T) {
	o := DefaultOptions()
	c := cornea.Default()
	c.Keratoconus.Enable, c.Keratoconus.KmaxD, c.Keratoconus.ThinnestUm = true, 52, 430
	c.CXL.Enable, c.CXL.SoakUm = true, o.SoakUm
	m, err := cornea.Build(c)
	if err != nil {
		t.Fatal(err)
	}
	if err := m.ApplyInterventions(); err != nil {
		t.Fatal(err)
	}
	a, b := Evaluate(m.StromaMin+c.Eye.EpiUm, o), m.Plan
	t.Logf("Stroma %.0f → %.0f µm: Grenzrechnung %.2f %%, Modell %.2f %%", m.StromaMin, b.UVStartUm, a.LossPct, b.B.EndoLossPct())
	if math.Abs(a.LossPct-b.B.EndoLossPct()) > .01 || a.LossPct < 1 || math.Abs(m.StromaMin-380) > 4 {
		t.Errorf("Zelltod %.2f gegen %.2f %%, dünnstes Stroma %.1f µm", a.LossPct, b.B.EndoLossPct(), m.StromaMin)
	}
}

func TestAblehnung(t *testing.T) {
	if _, err := AnalyzeFile([]byte("kein Bild"), DefaultOptions()); err != ErrFormat {
		t.Error(err)
	}
	for _, f := range []func(*Options){func(o *Options) { o.Protocol = "gibtsnicht" }, func(o *Options) { o.Protocol = "epion" }, func(o *Options) { o.EpiUm = math.NaN() }, func(o *Options) { o.SoakUm = 900 }} {
		o := DefaultOptions()
		if f(&o); o.Check() == nil {
			t.Errorf("angenommen: %+v", o)
		}
	}
	if err := DefaultOptions().Check(); err != nil {
		t.Error(err)
	}
}
