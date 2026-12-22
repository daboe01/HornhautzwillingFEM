// Copyright © 2026 Prof. Dr. Daniel Böhringer, Klinik für Augenheilkunde, Universitätsklinikum Freiburg.
// Alle Rechte vorbehalten. Nur für Forschung sowie Aus- und Weiterbildung, kein Medizinprodukt.

// Paket sim: virtuelle Messungen am Hornhautzwilling (Topographie, Tonometrie, Corvis ST,
// Nanoindentation, Verlauf) und Ergebnisaufbereitung.
package sim

import (
	"math"

	"hornhautzwilling/cornea"
	"hornhautzwilling/fem"
)

// KER: keratometrischer Faktor (n − 1)·1000 mit n = 1,3375.
const KER = 337.5

// Topo enthält Krümmungskarten der Vorderfläche (je Knoten) und Kennzahlen.
type Topo struct {
	Tan, Ax, Pachy []float64 // dpt, dpt, µm
	Elev           []float64 // Höhe über Best-fit-Sphäre (µm)
	Kmax           float64
	KmaxX, KmaxY   float64
	ZM1, ZM3, ZM5  float64 // KmaxZonalMean (Durchmesser 1/3/5 mm)
	Ks, Kf, Axis   float64 // Sim-K (3-mm-Zone), steiler Meridian
	Cyl            float64
	Thinnest       float64
	ThinX, ThinY   float64
	CCT            float64
	ApexZ          float64
	XY             [][2]float64 // Grundriss der Knoten (mm)
	Area           []float64    // Knotenflächen (mm²)
	Ant            []fem.Vec
}

func circK(p0, p1, p2 [2]float64) float64 {
	// vorzeichenbehaftete Krümmung des Kreises durch drei Punkte (ρ, z); konvex (Kuppe) positiv
	ax, ay := p1[0]-p0[0], p1[1]-p0[1]
	bx, by := p2[0]-p1[0], p2[1]-p1[1]
	cx, cy := p2[0]-p0[0], p2[1]-p0[1]
	cr := ax*by - ay*bx
	den := math.Sqrt((ax*ax + ay*ay) * (bx*bx + by*by) * (cx*cx + cy*cy))
	if den == 0 {
		return 0
	}
	return -2 * cr / den
}

// Topography berechnet die Karten der Lage x.
func Topography(m *cornea.Model, x []fem.Vec) *Topo {
	mesh := m.Mesh
	N := mesh.N
	ant := m.Anterior(x)
	th := m.ThicknessNode(x)
	T := &Topo{Tan: make([]float64, N), Ax: make([]float64, N), Pachy: make([]float64, N), Elev: make([]float64, N), Ant: ant}
	O := ant[0]
	T.ApexZ = O[2]
	NM := mesh.NM
	for j := 0; j < NM; j++ {
		// Profil durch den Apex: gegenüberliegender Meridian, Apex, Meridian j
		prof := make([][2]float64, 0, 2*mesh.NR+1)
		idx := make([]int, 0, 2*mesh.NR+1)
		jo := (j + NM/2) % NM
		for i := mesh.NR; i >= 1; i-- {
			n := mesh.Node(i, jo)
			p := ant[n]
			prof = append(prof, [2]float64{-math.Hypot(p[0]-O[0], p[1]-O[1]), p[2]})
			idx = append(idx, n)
		}
		prof = append(prof, [2]float64{0, O[2]})
		idx = append(idx, 0)
		for i := 1; i <= mesh.NR; i++ {
			n := mesh.Node(i, j)
			p := ant[n]
			prof = append(prof, [2]float64{math.Hypot(p[0]-O[0], p[1]-O[1]), p[2]})
			idx = append(idx, n)
		}
		c := mesh.NR
		for k := c; k < len(prof)-1; k++ {
			n := idx[k]
			kt := circK(prof[k-1], prof[k], prof[k+1])
			if n == 0 {
				T.Tan[0] += kt * KER / float64(NM)
				continue
			}
			T.Tan[n] = kt * KER
			// axial: sin(Neigung)/ρ
			d := (prof[k+1][1] - prof[k-1][1]) / (prof[k+1][0] - prof[k-1][0])
			rho := prof[k][0]
			T.Ax[n] = -d / math.Sqrt(1+d*d) / rho * KER
		}
	}
	T.Ax[0] = T.Tan[0]
	// Pachymetrie
	T.Thinnest = 1e9
	for i := 0; i < N; i++ {
		T.Pachy[i] = th[i] * 1000
		r := math.Hypot(mesh.XY[i][0], mesh.XY[i][1])
		if r < 4 && T.Pachy[i] < T.Thinnest {
			T.Thinnest = T.Pachy[i]
			T.ThinX, T.ThinY = mesh.XY[i][0], mesh.XY[i][1]
		}
	}
	T.CCT = T.Pachy[0]
	// Knotenflächen
	area := make([]float64, N)
	for t, tr := range mesh.Tris {
		for _, n := range tr {
			area[n] += m.Md.El[t].A0 / 3
		}
		_ = t
	}
	// Kmax im 8-mm-Bereich (Glättung über Nachbarn gegen Gitterrauschen)
	T.Kmax = -1e9
	for i := 0; i < N; i++ {
		r := math.Hypot(mesh.XY[i][0], mesh.XY[i][1])
		if r > 4 || mesh.Ring[i] >= mesh.NR-1 {
			continue
		}
		if T.Tan[i] > T.Kmax {
			T.Kmax = T.Tan[i]
			T.KmaxX, T.KmaxY = mesh.XY[i][0], mesh.XY[i][1]
		}
	}
	zm := func(d float64) float64 {
		s, a := 0.0, 0.0
		for i := 0; i < N; i++ {
			if math.Hypot(mesh.XY[i][0]-T.KmaxX, mesh.XY[i][1]-T.KmaxY) <= d/2 {
				s += T.Tan[i] * area[i]
				a += area[i]
			}
		}
		if a == 0 {
			return T.Kmax
		}
		return s / a
	}
	T.ZM1, T.ZM3, T.ZM5 = zm(1.0+0.25), zm(3), zm(5)
	T.XY, T.Area = mesh.XY, area
	// Sim-K: axiale Krümmung im Ring bei ρ ≈ 1,5 mm, Fit K0 + A cos2θ + B sin2θ
	var s0, sc, ss, n float64
	for i := 0; i < N; i++ {
		r := math.Hypot(mesh.XY[i][0], mesh.XY[i][1])
		if r < 1.0 || r > 2.0 {
			continue
		}
		a := math.Atan2(mesh.XY[i][1], mesh.XY[i][0])
		s0 += T.Ax[i]
		sc += T.Ax[i] * math.Cos(2*a)
		ss += T.Ax[i] * math.Sin(2*a)
		n++
	}
	K0, A, B := s0/n, 2*sc/n, 2*ss/n
	amp := math.Hypot(A, B)
	T.Ks, T.Kf = K0+amp, K0-amp
	T.Cyl = 2 * amp
	ax := 0.5 * math.Atan2(B, A) * 180 / math.Pi
	if ax <= 0 {
		ax += 180
	}
	T.Axis = ax
	// Höhe über Best-fit-Sphäre (8 mm)
	var sx, sz, sxx, sxz, cnt float64
	for i := 0; i < N; i++ {
		r := math.Hypot(ant[i][0]-O[0], ant[i][1]-O[1])
		if r > 4 {
			continue
		}
		// z ≈ z0 − r²/(2R): lineare Regression in r²
		u := r * r
		sx += u
		sz += ant[i][2]
		sxx += u * u
		sxz += u * ant[i][2]
		cnt++
	}
	b := (cnt*sxz - sx*sz) / (cnt*sxx - sx*sx)
	a0 := (sz - b*sx) / cnt
	R := -1 / (2 * b)
	for i := 0; i < N; i++ {
		r := math.Hypot(ant[i][0]-O[0], ant[i][1]-O[1])
		T.Elev[i] = (ant[i][2] - (a0 - R + math.Sqrt(math.Max(R*R-r*r, 0)))) * 1000
	}
	return T
}

// OffConeDZ: mittlere Änderung der tangentialen Krümmung in der 6-mm-Zone außerhalb des Konus
// (Abstand > 2 mm vom präoperativen Kmax), wie „KC-freie Bereiche“ bei Frigelli et al., IOVS 2025.
// Positiv = Aufsteilen. Zweiter Rückgabewert: Fläche der Auswertezone (mm²).
func OffConeDZ(pre, post *Topo) (float64, float64) {
	s, a := 0.0, 0.0
	for i, xy := range pre.XY {
		if math.Hypot(xy[0], xy[1]) > 3 || math.Hypot(xy[0]-pre.KmaxX, xy[1]-pre.KmaxY) <= 2 {
			continue
		}
		d := post.Tan[i] - pre.Tan[i]
		if math.IsNaN(d) {
			continue
		}
		s += d * pre.Area[i]
		a += pre.Area[i]
	}
	if a == 0 {
		return math.NaN(), 0
	}
	return s / a, a
}

// IrregRMS: irregulärer Anteil der Topographie – RMS der tangentialen Brechkraft (dpt) nach Abzug von
// Sphäre und Zylinder (Kleinste-Quadrate-Fit über die Knoten mit r < R mm).
func IrregRMS(T *Topo, R float64) float64 {
	var A [3][3]float64
	var b [3]float64
	type p struct {
		f [3]float64
		y float64
	}
	var ps []p
	for i, xy := range T.XY {
		r := math.Hypot(xy[0], xy[1])
		if r > R || r < 0.3 {
			continue
		}
		th := math.Atan2(xy[1], xy[0])
		f := [3]float64{1, math.Cos(2 * th), math.Sin(2 * th)}
		ps = append(ps, p{f, T.Tan[i]})
		for a := 0; a < 3; a++ {
			b[a] += f[a] * T.Tan[i]
			for c := 0; c < 3; c++ {
				A[a][c] += f[a] * f[c]
			}
		}
	}
	// 3x3 lösen (Cramer)
	det := func(M [3][3]float64) float64 {
		return M[0][0]*(M[1][1]*M[2][2]-M[1][2]*M[2][1]) - M[0][1]*(M[1][0]*M[2][2]-M[1][2]*M[2][0]) + M[0][2]*(M[1][0]*M[2][1]-M[1][1]*M[2][0])
	}
	D := det(A)
	var x [3]float64
	for k := 0; k < 3; k++ {
		M := A
		for r := 0; r < 3; r++ {
			M[r][k] = b[r]
		}
		x[k] = det(M) / D
	}
	s := 0.0
	for _, q := range ps {
		e := q.y - (x[0]*q.f[0] + x[1]*q.f[1] + x[2]*q.f[2])
		s += e * e
	}
	return math.Sqrt(s / float64(len(ps)))
}
