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
	var lx, ly, lc []float64
	for k, p := range lohRCP {
		mc := m.Clone()
		mc.Md.P = p * cornea.MMHG
		x := fem.Copy(m.X)
		mc.Md.Solve(x, 40, 1e-7)
		T := apexTension(m, x, 0, 0)
		lx = append(lx, math.Log(T))
		ly = append(ly, math.Log(lohE[k]-NIEflat))
		lc = append(lc, math.Log(lohC[k]))
		if p == 20 {
			t.Logf("NIT20 = %.5f", T)
		}
	}
	X := make([][]float64, len(lx))
	for i := range lx {
		X[i] = []float64{1, lx[i]}
	}
	e := lsq(X, ly)
	cc := lsq(X, lc)
	t.Logf("NIa = %.1f, NIb = %.3f; C_IT: C0·T20^β mit β = %.3f, Vorfaktor %.3f", math.Exp(e[0]), e[1], cc[1], math.Exp(cc[0]))
	m2 := m.Clone()
	m2.Cfg.CXL.Enable, m2.Cfg.CXL.CenterOnCone = true, false
	m2.ApplyInterventions()
	g := m2.AnteriorStiffRatio(0, 0, 0.7)
	t.Logf("NIgD = %.2f, NIgamma = %.4f (ΔE/E = 0,185, Lohmüller 2025 Tab. 5)", g, 0.185/(g-1))
}
