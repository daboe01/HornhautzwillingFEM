// Copyright © 2026 Prof. Dr. Daniel Böhringer, Klinik für Augenheilkunde, Universitätsklinikum Freiburg.
// Alle Rechte vorbehalten. Nur für Forschung sowie Aus- und Weiterbildung, kein Medizinprodukt.

package sim

import (
	"math"
	"os"
	"testing"

	"hornhautzwilling/cornea"
	"hornhautzwilling/fem"
)

// Kalibrierung der empirischen Konstanten (nur auf Anforderung: HHZ_KALIBRIERUNG=1 go test -run Kalibrierung -v ./sim).
// Gibt die Werte aus, die in tonometry.go, corvis.go und ni.go eingetragen werden.

func lsq(X [][]float64, y []float64) []float64 {
	n := len(X[0])
	A := make([][]float64, n)
	for i := range A {
		A[i] = make([]float64, n+1)
	}
	for r := range X {
		for i := 0; i < n; i++ {
			for j := 0; j < n; j++ {
				A[i][j] += X[r][i] * X[r][j]
			}
			A[i][n] += X[r][i] * y[r]
		}
	}
	for c := 0; c < n; c++ {
		for r := 0; r < n; r++ {
			if r != c {
				f := A[r][c] / A[c][c]
				for k := c; k <= n; k++ {
					A[r][k] -= f * A[c][k]
				}
			}
		}
	}
	out := make([]float64, n)
	for i := range out {
		out[i] = A[i][n] / A[i][i]
	}
	return out
}

func skipCal(t *testing.T) {
	if os.Getenv("HHZ_KALIBRIERUNG") == "" {
		t.Skip("nur mit HHZ_KALIBRIERUNG=1")
	}
}

func TestKalibrierungGAT(t *testing.T) {
	skipCal(t)
	c := cornea.Default()
	c.Eye.AgeY, c.Eye.CCTUm, c.Eye.CylD = 40, 520, 0
	m, _ := cornea.Build(c)
	old := GATTearN
	GATTearN = 0
	g := GAT(m, m.X)
	GATTearN = old
	A := math.Pi * 1.53 * 1.53
	t.Logf("GATTearN = %.5f N", (g.IOP-15)*A*cornea.MMHG)
}

func TestKalibrierungCorvis(t *testing.T) {
	skipCal(t)
	var X1, X2 [][]float64
	var y1, y2 []float64
	for _, p := range [][3]float64{{10, 545, 35}, {15, 545, 35}, {20, 545, 35}, {25, 545, 35}, {15, 480, 35}, {15, 610, 35}, {15, 545, 20}, {15, 545, 65}, {20, 480, 60}, {20, 610, 25}, {10, 480, 25}, {12, 600, 55}} {
		c := cornea.Default()
		c.Eye.IOPMmHg, c.Eye.CCTUm, c.Eye.AgeY = p[0], p[1], p[2]
		m, _ := cornea.Build(c)
		r := Corvis(m, m.X)
		t.Logf("%v: A1 %.2f A2 %.2f HC %.2f DA %.3f eye %.3f PD %.2f ok %v", p, r.A1T, r.A2T, r.HCT, r.DAmax, r.EyeMax, r.PD, r.Ok)
		if !r.Ok || r.A1T <= 0 {
			continue
		}
		if p[1] == 545 && p[2] == 35 {
			X1 = append(X1, []float64{1, r.A1T})
			y1 = append(y1, p[0])
		}
		X2 = append(X2, []float64{1, r.A1T, p[1] - 545, p[2] - 35})
		y2 = append(y2, p[0])
	}
	t.Logf("NCT (a, b): %v", lsq(X1, y1))
	t.Logf("bIOP (c0..c3): %v", lsq(X2, y2))
}

func TestKalibrierungNI(t *testing.T) {
	skipCal(t)
	c := cornea.Default()
	c.Eye.AgeY, c.Eye.CylD, c.Eye.CCTUm = 75, 0, 540
	m, _ := cornea.Build(c)
	var Ts []float64
	for _, p := range lohRCP {
		mc := m.Clone()
		mc.Md.P = p * cornea.MMHG
		x := fem.Copy(m.X)
		mc.Md.Solve(x, 40, 1e-7)
		Ts = append(Ts, apexTension(m, x, 0, 0))
	}
	t.Logf("Membrankraft T (N/mm) bei %v mmHg: %.5f", lohRCP, Ts)
	// Gauß-Newton auf log a und b (die Relaxationsglieder bleiben; sie kommen aus dem Gesamtfit, siehe Handbuch)
	res := func(la, b float64) []float64 {
		a0, b0 := NIa, NIb
		NIa, NIb = math.Exp(la), b
		var r []float64
		for k, T := range Ts {
			o := NIAt(T, 1, lohRCP[k])
			r = append(r, (o.EHZ-lohE[k])/5, (o.CIT-lohC[k])/0.5)
		}
		NIa, NIb = a0, b0
		return r
	}
	la, b := math.Log(NIa), NIb
	for it := 0; it < 8; it++ {
		r0 := res(la, b)
		ra, rb := res(la+1e-4, b), res(la, b+1e-4)
		var A00, A01, A11, g0, g1 float64
		for i := range r0 {
			ja, jb := (ra[i]-r0[i])/1e-4, (rb[i]-r0[i])/1e-4
			A00 += ja * ja
			A01 += ja * jb
			A11 += jb * jb
			g0 += ja * r0[i]
			g1 += jb * r0[i]
		}
		det := A00*A11 - A01*A01
		la -= (A11*g0 - A01*g1) / det
		b -= (A00*g1 - A01*g0) / det
	}
	t.Logf("NIa = %.1f, NIb = %.4f", math.Exp(la), b)
	m2 := m.Clone()
	m2.Cfg.CXL.Enable, m2.Cfg.CXL.CenterOnCone = true, false
	m2.ApplyInterventions()
	g := m2.AnteriorStiffRatio(0, 0, 0.7)
	base := NIAt(Ts[2], 1, 20).EHZ
	lo, hi := 0.0, 0.2
	for i := 0; i < 50; i++ {
		NIgamma = (lo + hi) / 2
		if NIAt(Ts[2], g, 20).EHZ-base > 23.8 {
			hi = NIgamma
		} else {
			lo = NIgamma
		}
	}
	t.Logf("g = %.2f im Messfeld nach Dresden-CXL, NIgamma = %.5f (+23,8 kPa, Lohmüller 2025 Tab. 5)", g, NIgamma)
}
