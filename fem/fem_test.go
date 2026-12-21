// Copyright © 2026 Prof. Dr. Daniel Böhringer, Klinik für Augenheilkunde, Universitätsklinikum Freiburg.
// Alle Rechte vorbehalten. Nur für Forschung sowie Aus- und Weiterbildung, kein Medizinprodukt.

package fem

import (
	"math"
	"testing"
)

// Gradient des Diederwinkels gegen finite Differenzen.
func TestDihedralGradient(t *testing.T) {
	x := [4]Vec{{0.1, 1, 0.2}, {0.2, -1, 0.35}, {0, 0, 0}, {1, 0.05, 0.1}}
	th := Dihedral(x[0], x[1], x[2], x[3])
	g := [4]Vec{}
	g[0], g[1], g[2], g[3] = DihedralGrad(x[0], x[1], x[2], x[3])
	h := 1e-6
	for i := 0; i < 4; i++ {
		for k := 0; k < 3; k++ {
			y := x
			y[i][k] += h
			fd := (Dihedral(y[0], y[1], y[2], y[3]) - th) / h
			if math.Abs(fd-g[i][k]) > 1e-4*(1+math.Abs(fd)) {
				t.Fatalf("Knoten %d Achse %d: FD %.6f analytisch %.6f", i, k, fd, g[i][k])
			}
		}
	}
}

// Eine flache, isotrope Scheibe unter Druck: Gleichgewicht wird erreicht, Durchbiegung > 0.
func TestRelaxFlatDisc(t *testing.T) {
	m := PolarMesh(12, 24, 5)
	md := NewModel(m)
	X := make([]Vec, m.N)
	for i := range X {
		r2 := m.XY[i][0]*m.XY[i][0] + m.XY[i][1]*m.XY[i][1]
		X[i] = Vec{m.XY[i][0], m.XY[i][1], -r2 / (2 * 7.8)}
	}
	for t := range md.El {
		md.El[t].Mm = 0.02
		md.El[t].K1m = 0.01
		md.El[t].FibG = [3]Vec{{1, 0, 0}, {0, 1, 0}, {}}
		md.El[t].FibW = [3]float64{0.5, 0.5, 0}
		md.El[t].D = 0.005
	}
	md.SetRef(X)
	md.P = 15 * 1.33322e-4
	x := Copy(X)
	it, res := md.Relax(x, 20000, 1e-4)
	if res > 1e-4 {
		t.Fatalf("nicht konvergiert: it=%d res=%g", it, res)
	}
	dz := x[0][2] - X[0][2]
	t.Logf("Apexhub %.1f µm nach %d Iterationen", dz*1000, it)
	if dz <= 0 {
		t.Fatalf("Apex müsste nach vorn wandern, dz=%g", dz)
	}
}

// Newton und FIRE müssen dasselbe Gleichgewicht finden.
func TestNewtonMatchesFIRE(t *testing.T) {
	m := PolarMesh(12, 24, 5)
	mk := func() (*Model, []Vec) {
		md := NewModel(m)
		X := make([]Vec, m.N)
		for i := range X {
			r2 := m.XY[i][0]*m.XY[i][0] + m.XY[i][1]*m.XY[i][1]
			X[i] = Vec{m.XY[i][0], m.XY[i][1], -r2 / (2 * 7.8)}
		}
		for t := range md.El {
			md.El[t].Mm = 0.02
			md.El[t].K1m = 0.02
			md.El[t].FibG = [3]Vec{{1, 0, 0}, {0, 1, 0}, {}}
			md.El[t].FibW = [3]float64{0.5, 0.5, 0}
			md.El[t].D = 0.005
		}
		md.SetRef(X)
		md.P = 15 * 1.33322e-4
		return md, X
	}
	a, X := mk()
	xa := Copy(X)
	a.Relax(xa, 50000, 1e-6)
	b, _ := mk()
	xb := Copy(X)
	it, res := b.Solve(xb, 30, 1e-8)
	t.Logf("Newton: %d Schritte, res %.2g; Apex FIRE %.2f µm, Newton %.2f µm", it, res, (xa[0][2]-X[0][2])*1000, (xb[0][2]-X[0][2])*1000)
	if math.Abs(xa[0][2]-xb[0][2]) > 1e-3 {
		t.Fatal("Lösungen weichen ab")
	}
}

// Viskoelastizität: Bei festgehaltener Dehnung klingt die Nichtgleichgewichtsspannung mit exp(−t/τ) ab;
// ein Sprung erzeugt sofort den Anteil β (Holzapfel–Gasser-Rekursion).
func TestViscRelaxation(t *testing.T) {
	m := PolarMesh(4, 12, 5)
	md := NewModel(m)
	X := make([]Vec, m.N)
	for i := range X {
		X[i] = Vec{m.XY[i][0], m.XY[i][1], 0}
	}
	md.SetRef(X)
	for k := range md.El {
		md.El[k].Mm = 0.01
	}
	md.Dyn, md.DynDt, md.ViscBeta, md.ViscTau = true, 1e-3, 0.5, 10e-3
	md.ViscInit(X)
	x := Copy(X)
	for i := range x {
		x[i][0] *= 1.02
		x[i][1] *= 1.02
	}
	md.ViscCommit(x) // Sprung
	q0 := md.ViscStressRatio()
	for n := 0; n < 10; n++ {
		md.ViscCommit(x)
	}
	q1 := md.ViscStressRatio()
	want0 := 0.5 * math.Exp(-0.05)
	want1 := want0 * math.Exp(-1)
	if math.Abs(q0-want0) > 1e-6 || math.Abs(q1-want1) > 1e-6 {
		t.Fatalf("Relaxation: Q/S %.4f → %.4f, erwartet %.4f → %.4f", q0, q1, want0, want1)
	}
}
