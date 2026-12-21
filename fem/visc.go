// Copyright © 2026 Prof. Dr. Daniel Böhringer, Klinik für Augenheilkunde, Universitätsklinikum Freiburg.
// Alle Rechte vorbehalten. Nur für Forschung sowie Aus- und Weiterbildung, kein Medizinprodukt.

package fem

import "math"

// Viskoelastizität (quasilinear, ein Prony-Glied) nach dem Schema mit inneren Variablen von
// Holzapfel und Gasser (2001), wie bei Whitford et al. 2018: Zur elastischen Spannung S∞ (Gleichgewicht)
// kommt eine Nichtgleichgewichtsspannung Q, die je Zeitschritt rekursiv fortgeschrieben wird:
//
//	Q(n+1) = exp(−Δt/τ)·Q(n) + β·exp(−Δt/2τ)·(S∞(n+1) − S∞(n)).
//
// Das gilt für die Membranspannung je Dreieck und das Biegemoment je Kante. Wirksam nur in der
// Zeitintegration (Dyn) oder in quasistatischen Laststufen (ViscQS, DynDt = Stufendauer) nach ViscInit;
// alle übrigen statischen Rechnungen sehen das Gleichgewicht.

// memStress: elastische 2. Piola-Kirchhoff-Membranspannung (über die Dicke integriert, N/mm).
func (md *Model) memStress(t int, C00, C01, C11 float64) (S00, S01, S11 float64) {
	e := &md.El[t]
	det := C00*C11 - C01*C01
	if det <= 1e-12 {
		det = 1e-12
	}
	ci00, ci01, ci11 := C11/det, -C01/det, C00/det
	S00 = e.Mm * (1 - ci00/det)
	S01 = e.Mm * (-ci01 / det)
	S11 = e.Mm * (1 - ci11/det)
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
	return
}

// viscCoef: a = β·exp(−Δt/2τ), b = exp(−Δt/τ) für den laufenden Schritt; a = 0 ohne Viskosität.
func (md *Model) viscCoef() (a, b float64) {
	if !(md.Dyn || md.ViscQS) || md.ViscBeta <= 0 || md.ViscTau <= 0 || md.viscQ == nil {
		return 0, 0
	}
	xi := -md.DynDt / (2 * md.ViscTau)
	return md.ViscBeta * math.Exp(xi), math.Exp(2 * xi)
}

// elastic: S∞ je Dreieck und M∞ je Kante in der Lage x.
func (md *Model) elastic(x []Vec) ([][3]float64, []float64) {
	S := make([][3]float64, len(md.M.Tris))
	for t, tr := range md.M.Tris {
		e := &md.El[t]
		d1, d2 := sub(x[tr[1]], x[tr[0]]), sub(x[tr[2]], x[tr[0]])
		F0 := add(scale(d1, e.DmInv[0]), scale(d2, e.DmInv[2]))
		F1 := add(scale(d1, e.DmInv[1]), scale(d2, e.DmInv[3]))
		a, b, c := md.memStress(t, dot(F0, F0), dot(F0, F1), dot(F1, F1))
		S[t] = [3]float64{a, b, c}
	}
	M := make([]float64, len(md.M.Hinges))
	for h, hg := range md.M.Hinges {
		if md.HK[h] == 0 {
			continue
		}
		th := dihedral(x[hg.O0], x[hg.O1], x[hg.E0], x[hg.E1])
		M[h] = 2 * md.HK[h] * (th - md.Theta0[h])
	}
	return S, M
}

// ViscInit startet die Viskosität im Gleichgewicht der Lage x (Q = 0).
func (md *Model) ViscInit(x []Vec) {
	md.viscS, md.viscMh = md.elastic(x)
	md.viscQ = make([][3]float64, len(md.M.Tris))
	md.viscQh = make([]float64, len(md.M.Hinges))
}

// ViscCommit schreibt Q nach einem angenommenen Zeitschritt (Länge DynDt) mit der neuen Lage x fort.
func (md *Model) ViscCommit(x []Vec) {
	a, b := md.viscCoef()
	if a == 0 {
		return
	}
	S, M := md.elastic(x)
	for t := range S {
		for k := 0; k < 3; k++ {
			md.viscQ[t][k] = b*md.viscQ[t][k] + a*(S[t][k]-md.viscS[t][k])
		}
	}
	for h := range M {
		md.viscQh[h] = b*md.viscQh[h] + a*(M[h]-md.viscMh[h])
	}
	md.viscS, md.viscMh = S, M
}

// ViscStressRatio: Anteil der Nichtgleichgewichtsspannung an der Membranspannung (Diagnose).
func (md *Model) ViscStressRatio() float64 {
	var q, s float64
	for t := range md.viscQ {
		for k := 0; k < 3; k++ {
			q += math.Abs(md.viscQ[t][k])
			s += math.Abs(md.viscS[t][k])
		}
	}
	if s == 0 {
		return 0
	}
	return q / s
}
