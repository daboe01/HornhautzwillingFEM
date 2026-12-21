// Copyright © 2026 Prof. Dr. Daniel Böhringer, Klinik für Augenheilkunde, Universitätsklinikum Freiburg.
// Alle Rechte vorbehalten. Nur für Forschung sowie Aus- und Weiterbildung, kein Medizinprodukt.

package fem

import "math"

// Newton-Löser: Tangentenmatrix elementweise per finiter Differenz, Knoten so umnummeriert,
// dass die Matrix ein schmales Band hat (Meridiane im Wechsel 0, NM−1, 1, NM−2, …), LU im Band.

func (md *Model) perm() []int {
	m := md.M
	inv := make([]int, m.NM)
	for k := 0; k < m.NM; k++ {
		var j int
		if k%2 == 0 {
			j = k / 2
		} else {
			j = m.NM - 1 - (k-1)/2
		}
		inv[j] = k
	}
	p := make([]int, m.N)
	for n := 1; n < m.N; n++ {
		p[n] = 1 + (m.Ring[n]-1)*m.NM + inv[m.Mer[n]]
	}
	return p
}

type band struct {
	n, b int // Dimension, halbe Bandbreite
	a    []float64
}

func newBand(n, b int) *band { return &band{n: n, b: b, a: make([]float64, n*(2*b+1))} }
func (B *band) at(i, j int) *float64 {
	return &B.a[i*(2*B.b+1)+(j-i+B.b)]
}
func (B *band) addTo(i, j int, v float64) {
	if j-i > B.b || i-j > B.b {
		panic("Bandbreite überschritten")
	}
	*B.at(i, j) += v
}

// factor: LU ohne Pivotsuche im Band (Tangente diagonal dominant genug), überschreibt B.
func (B *band) factor() {
	n, b := B.n, B.b
	w := 2*b + 1
	for k := 0; k < n; k++ {
		piv := B.a[k*w+b]
		if math.Abs(piv) < 1e-14 {
			piv = 1e-14
			B.a[k*w+b] = piv
		}
		iend := k + b
		if iend >= n {
			iend = n - 1
		}
		rk := k*w - k + b
		rowk := B.a[rk+k+1 : rk+iend+1]
		for i := k + 1; i <= iend; i++ {
			lik := B.a[i*w+(k-i+b)] / piv
			if lik == 0 {
				continue
			}
			B.a[i*w+(k-i+b)] = lik
			ri := i*w - i + b
			rowi := B.a[ri+k+1 : ri+iend+1]
			for j := range rowi {
				rowi[j] -= lik * rowk[j]
			}
		}
	}
}

// subst: Vorwärts- und Rückwärtseinsetzen mit der faktorisierten Matrix.
func (B *band) subst(rhs []float64) {
	n, b := B.n, B.b
	w := 2*b + 1
	for i := 0; i < n; i++ {
		k0 := i - b
		if k0 < 0 {
			k0 = 0
		}
		s := rhs[i]
		for k := k0; k < i; k++ {
			s -= B.a[i*w+(k-i+b)] * rhs[k]
		}
		rhs[i] = s
	}
	for k := n - 1; k >= 0; k-- {
		s := rhs[k]
		jend := k + b
		if jend >= n {
			jend = n - 1
		}
		for j := k + 1; j <= jend; j++ {
			s -= B.a[k*w+(j-k+b)] * rhs[j]
		}
		rhs[k] = s / B.a[k*w+b]
	}
}

// triForce: Kräfte eines Dreiecks (Membran + Druck) auf seine drei Knoten.
func (md *Model) triForce(t int, xa, xb, xc Vec, P float64) (fa, fb, fc Vec) {
	e := &md.El[t]
	d1, d2 := sub(xb, xa), sub(xc, xa)
	i00, i01, i10, i11 := e.DmInv[0], e.DmInv[1], e.DmInv[2], e.DmInv[3]
	F0 := add(scale(d1, i00), scale(d2, i10))
	F1 := add(scale(d1, i01), scale(d2, i11))
	C00, C01, C11 := dot(F0, F0), dot(F0, F1), dot(F1, F1)
	det := C00*C11 - C01*C01
	if det <= 1e-12 {
		det = 1e-12
	}
	ci00, ci01, ci11 := C11/det, -C01/det, C00/det
	S00 := e.Mm * (1 - ci00/det)
	S01 := e.Mm * (-ci01 / det)
	S11 := e.Mm * (1 - ci11/det)
	for q := 0; q < 3; q++ {
		w := e.FibW[q]
		if w == 0 {
			continue
		}
		ax, ay := e.Fib[q][0], e.Fib[q][1]
		E := ax*ax*C00 + 2*ax*ay*C01 + ay*ay*C11 - 1
		s := 2 * e.K1m * w * fiberStress(E, md.K2)
		S00 += s * ax * ax
		S01 += s * ax * ay
		S11 += s * ay * ay
	}
	P0 := add(scale(F0, S00), scale(F1, S01))
	P1 := add(scale(F0, S01), scale(F1, S11))
	H0 := scale(add(scale(P0, i00), scale(P1, i01)), e.A0)
	H1 := scale(add(scale(P0, i10), scale(P1, i11)), e.A0)
	fb = scale(H0, -1)
	fc = scale(H1, -1)
	fa = add(H0, H1)
	pp := P
	if md.Pext != nil {
		pp -= md.Pext[t]
	}
	if pp != 0 {
		Av := scale(cross(d1, d2), 0.5*pp/3)
		fa, fb, fc = add(fa, Av), add(fb, Av), add(fc, Av)
	}
	return
}

func (md *Model) hingeForce(h int, x1, x2, x3, x4 Vec) (f1, f2, f3, f4 Vec) {
	k := md.HK[h]
	th := dihedral(x1, x2, x3, x4)
	g1, g2, g3, g4 := dihedralGrad(x1, x2, x3, x4)
	dE := -2 * k * (th - md.Theta0[h])
	return scale(g1, dE), scale(g2, dE), scale(g3, dE), scale(g4, dE)
}

// Solve löst das statische Gleichgewicht mit dem Newton-Verfahren (Druck je Schritt nachgeführt).
// Rückgabe: Iterationen, relatives Residuum.
func (md *Model) Solve(x []Vec, maxIt int, tol float64) (int, float64) {
	m := md.M
	N := m.N
	p := md.perm()
	// halbe Bandbreite in Knoten
	hb := 0
	upd := func(a, b int) {
		d := p[a] - p[b]
		if d < 0 {
			d = -d
		}
		if d > hb {
			hb = d
		}
	}
	for _, tr := range m.Tris {
		upd(tr[0], tr[1])
		upd(tr[1], tr[2])
		upd(tr[0], tr[2])
	}
	for _, h := range m.Hinges {
		upd(h.O0, h.O1)
		upd(h.O0, h.E0)
		upd(h.O0, h.E1)
		upd(h.O1, h.E0)
		upd(h.O1, h.E1)
	}
	for _, s := range md.Springs {
		upd(s.A, s.B)
	}
	nd := 3 * N
	bw := 3*hb + 2
	f := make([]Vec, N)
	area := 0.0
	for _, e := range md.El {
		area += e.A0
	}
	fs := math.Max(md.P, 1e-4) * area / float64(N)
	resid := func(x []Vec) float64 {
		md.Forces(x, f)
		r := 0.0
		for i := 0; i < N; i++ {
			if m.Fixed[i] {
				continue
			}
			if a := norm(f[i]); a > r {
				r = a
			}
		}
		return r / fs
	}
	res := resid(x)
	it := 0
	const eps = 1e-7
	rhs := make([]float64, nd)
	B := md.lu
	refactor := B == nil || !md.ReuseLU || B.n != nd
	if !refactor && md.Dyn && md.luDt != md.DynDt {
		refactor = true
	}
	for it = 0; it < maxIt && res > tol; it++ {
		P := md.Pressure(x)
		if refactor {
			B = newBand(nd, bw)
			// Dreiecke
			for t, tr := range m.Tris {
				xs := [3]Vec{x[tr[0]], x[tr[1]], x[tr[2]]}
				f0a, f0b, f0c := md.triForce(t, xs[0], xs[1], xs[2], P)
				f0 := [3]Vec{f0a, f0b, f0c}
				for a := 0; a < 3; a++ {
					if m.Fixed[tr[a]] {
						continue
					}
					for k := 0; k < 3; k++ {
						y := xs
						y[a][k] += eps
						ga, gb, gc := md.triForce(t, y[0], y[1], y[2], P)
						g := [3]Vec{ga, gb, gc}
						col := 3*p[tr[a]] + k
						for r := 0; r < 3; r++ {
							if m.Fixed[tr[r]] {
								continue
							}
							for q := 0; q < 3; q++ {
								v := -(g[r][q] - f0[r][q]) / eps
								if v != 0 {
									B.addTo(3*p[tr[r]]+q, col, v)
								}
							}
						}
					}
				}
			}
			// Biegekanten
			for h, hg := range m.Hinges {
				if md.HK[h] == 0 {
					continue
				}
				nodes := [4]int{hg.O0, hg.O1, hg.E0, hg.E1}
				xs := [4]Vec{x[nodes[0]], x[nodes[1]], x[nodes[2]], x[nodes[3]]}
				a0, a1, a2, a3 := md.hingeForce(h, xs[0], xs[1], xs[2], xs[3])
				f0 := [4]Vec{a0, a1, a2, a3}
				for a := 0; a < 4; a++ {
					if m.Fixed[nodes[a]] {
						continue
					}
					for k := 0; k < 3; k++ {
						y := xs
						y[a][k] += eps
						b0, b1, b2, b3 := md.hingeForce(h, y[0], y[1], y[2], y[3])
						g := [4]Vec{b0, b1, b2, b3}
						col := 3*p[nodes[a]] + k
						for r := 0; r < 4; r++ {
							if m.Fixed[nodes[r]] {
								continue
							}
							for q := 0; q < 3; q++ {
								v := -(g[r][q] - f0[r][q]) / eps
								if v != 0 {
									B.addTo(3*p[nodes[r]]+q, col, v)
								}
							}
						}
					}
				}
			}
			// Nähte: K = k (n nᵀ) (+ geometrischer Anteil vernachlässigt)
			for _, s := range md.Springs {
				d := sub(x[s.B], x[s.A])
				L := norm(d)
				if L <= s.L0 || L == 0 {
					continue
				}
				nv := scale(d, 1/L)
				for q := 0; q < 3; q++ {
					for r := 0; r < 3; r++ {
						v := s.K * nv[q] * nv[r]
						if !m.Fixed[s.A] {
							B.addTo(3*p[s.A]+q, 3*p[s.A]+r, v)
							if !m.Fixed[s.B] {
								B.addTo(3*p[s.A]+q, 3*p[s.B]+r, -v)
							}
						}
						if !m.Fixed[s.B] {
							B.addTo(3*p[s.B]+q, 3*p[s.B]+r, v)
							if !m.Fixed[s.A] {
								B.addTo(3*p[s.B]+q, 3*p[s.A]+r, -v)
							}
						}
					}
				}
			}
			// Gleitlager: K = k (I − d dᵀ)
			if md.SlideDir != nil {
				for i, d := range md.SlideDir {
					if d == (Vec{}) || m.Fixed[i] {
						continue
					}
					for q := 0; q < 3; q++ {
						for r := 0; r < 3; r++ {
							v := -md.SlideK * d[q] * d[r]
							if q == r {
								v += md.SlideK
							}
							B.addTo(3*p[i]+q, 3*p[i]+r, v)
						}
					}
				}
			}
			// Platte
			if md.Plate != nil {
				for i := 0; i < N; i++ {
					if !m.Fixed[i] && x[i][2]+md.Plate.AntOff[i] > md.Plate.Z {
						B.addTo(3*p[i]+2, 3*p[i]+2, md.Plate.Kpen)
					}
				}
			}
			for i := 0; i < N; i++ {
				dd := 1e-9
				if md.Dyn && !m.Fixed[i] {
					dd += 4*md.DynM[i]/(md.DynDt*md.DynDt) + 2*md.DynC[i]/md.DynDt
				}
				for k := 0; k < 3; k++ {
					r := 3*p[i] + k
					if m.Fixed[i] {
						*B.at(r, r) = 1
					} else {
						*B.at(r, r) += dd
					}
				}
			}
			B.factor()
			md.lu = B
			md.luDt = md.DynDt
		}
		// rechte Seite
		md.Forces(x, f)
		for i := 0; i < N; i++ {
			for k := 0; k < 3; k++ {
				r := 3*p[i] + k
				if m.Fixed[i] {
					rhs[r] = 0
				} else {
					rhs[r] = f[i][k]
				}
			}
		}
		B.subst(rhs)
		if md.luW != nil {
			// (K − β g gᵀ)⁻¹ r = y + β w (gᵀy) / (1 − β gᵀw)
			gy, gw := 0.0, 0.0
			for k := range rhs {
				gy += md.luG[k] * rhs[k]
				gw += md.luG[k] * md.luW[k]
			}
			den := 1 - md.luBeta*gw
			if math.Abs(den) > 1e-6 {
				c := md.luBeta * gy / den
				for k := range rhs {
					rhs[k] += c * md.luW[k]
				}
			}
		}
		res0 := res
		// Schritt mit Rückverfolgung; Schrittlänge auf 0,2 mm begrenzt
		mx := 0.0
		for i := 0; i < N; i++ {
			for k := 0; k < 3; k++ {
				if a := math.Abs(rhs[3*p[i]+k]); a > mx {
					mx = a
				}
			}
		}
		lam := 1.0
		if mx > 0.2 {
			lam = 0.2 / mx
		}
		x0 := Copy(x)
		for ls := 0; ls < 8; ls++ {
			for i := 0; i < N; i++ {
				if m.Fixed[i] {
					continue
				}
				for k := 0; k < 3; k++ {
					x[i][k] = x0[i][k] + lam*rhs[3*p[i]+k]
				}
			}
			r2 := resid(x)
			if r2 < res || ls == 7 {
				res = r2
				break
			}
			lam *= 0.5
		}
		// Tangente nur neu aufbauen, wenn die Konvergenz nachlässt (modifiziertes Newton)
		refactor = res > RefactorRatio*res0
	}
	md.LastIt, md.LastRes = it, res
	return it, res
}

// RefactorRatio: Tangente neu aufbauen, wenn ein Schritt das Residuum nicht unter diesen Anteil senkt.
var RefactorRatio = 0.2

// volGrad: Gradient des eingeschlossenen Volumens nach den Knotenlagen.
func (md *Model) volGrad(x []Vec) []Vec {
	z0 := x[md.M.Node(md.M.NR, 0)][2]
	O := Vec{0, 0, z0}
	g := make([]Vec, len(x))
	for _, tr := range md.M.Tris {
		a, b, c := sub(x[tr[0]], O), sub(x[tr[1]], O), sub(x[tr[2]], O)
		g[tr[0]] = add(g[tr[0]], scale(cross(b, c), 1.0/6))
		g[tr[1]] = add(g[tr[1]], scale(cross(c, a), 1.0/6))
		g[tr[2]] = add(g[tr[2]], scale(cross(a, b), 1.0/6))
	}
	return g
}
