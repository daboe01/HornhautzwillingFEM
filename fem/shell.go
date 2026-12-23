// Copyright © 2026 Prof. Dr. Daniel Böhringer, Klinik für Augenheilkunde, Universitätsklinikum Freiburg.
// Alle Rechte vorbehalten. Nur für Forschung sowie Aus- und Weiterbildung, kein Medizinprodukt.

// Paket fem: nichtlineare Schale der Hornhaut auf einem Polargitter.
//
// Membran: Dreiecke mit konstanter Dehnung (total Lagrange), Material inkompressibles
// Neo-Hooke (ebener Spannungszustand) plus Kollagenfaserfamilien nach Holzapfel-Gasser-Ogden
// (Exponentialgesetz, nur unter Zug). Über die Dicke integriert (Schichten werden im Paket
// cornea zu Membran- und Biegesteifigkeit verdichtet). Biegung: diskrete Schalen
// (Diederwinkel je Innenkante, Grinspun et al. 2003). Last: Augeninnendruck als
// Folgelast, optional äußerer Druck (Luftstoß), Kontaktplatte (Applanation), Federn und Fadenzug (Nähte).
// Gleichgewicht mit dem Newton-Verfahren (newton.go), Dynamik implizit nach Newmark; die Relaxation nach FIRE
// (Bitzek et al. 2006) dient nur noch als unabhängige Kontrolle in den Tests.
// Einheiten: mm, N, MPa (= N/mm²), s.
package fem

import "math"

// Vec ist ein Punkt/Vektor im Raum.
type Vec [3]float64

func sub(a, b Vec) Vec           { return Vec{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
func add(a, b Vec) Vec           { return Vec{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }
func scale(a Vec, s float64) Vec { return Vec{a[0] * s, a[1] * s, a[2] * s} }
func dot(a, b Vec) float64       { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
func cross(a, b Vec) Vec {
	return Vec{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}
func norm(a Vec) float64 { return math.Sqrt(dot(a, a)) }

// Sub, Add, Scale, Dot, Cross, Norm exportiert für andere Pakete.
func Sub(a, b Vec) Vec           { return sub(a, b) }
func Add(a, b Vec) Vec           { return add(a, b) }
func Scale(a Vec, s float64) Vec { return scale(a, s) }
func Dot(a, b Vec) float64       { return dot(a, b) }
func Cross(a, b Vec) Vec         { return cross(a, b) }
func Norm(a Vec) float64         { return norm(a) }

// Hinge ist eine Innenkante (E0,E1) mit den gegenüberliegenden Knoten O0 (Dreieck T0) und O1 (Dreieck T1).
type Hinge struct{ E0, E1, O0, O1, T0, T1 int }

// Mesh ist ein Polargitter: Knoten 0 = Apex, Ring i (1..NR), Meridian j (0..NM-1).
type Mesh struct {
	NR, NM   int
	RL       float64   // Limbusradius (mm)
	R        []float64 // Ringradien (mm), R[0] = 0
	N        int
	Ring     []int
	Mer      []int
	XY       [][2]float64 // Grundriss (mm)
	Tris     [][3]int
	Hinges   []Hinge
	Fixed    []bool
	NodeTris [][]int
}

// Node liefert den Index von Ring i, Meridian j.
func (m *Mesh) Node(i, j int) int {
	if i == 0 {
		return 0
	}
	j = ((j % m.NM) + m.NM) % m.NM
	return 1 + (i-1)*m.NM + j
}

// PolarMesh erzeugt ein Gitter mit zur Mitte hin dichteren Ringen.
func PolarMesh(NR, NM int, RL float64) *Mesh {
	m := &Mesh{NR: NR, NM: NM, RL: RL}
	m.R = make([]float64, NR+1)
	for i := 0; i <= NR; i++ {
		s := float64(i) / float64(NR)
		m.R[i] = RL * (0.5*s + 0.5*s*s)
	}
	m.N = 1 + NR*NM
	m.Ring = make([]int, m.N)
	m.Mer = make([]int, m.N)
	m.XY = make([][2]float64, m.N)
	m.Fixed = make([]bool, m.N)
	for i := 1; i <= NR; i++ {
		for j := 0; j < NM; j++ {
			n := m.Node(i, j)
			th := 2 * math.Pi * float64(j) / float64(NM)
			m.Ring[n], m.Mer[n] = i, j
			m.XY[n] = [2]float64{m.R[i] * math.Cos(th), m.R[i] * math.Sin(th)}
			if i == NR {
				m.Fixed[n] = true
			}
		}
	}
	for j := 0; j < NM; j++ {
		m.Tris = append(m.Tris, [3]int{0, m.Node(1, j), m.Node(1, j+1)})
	}
	for i := 1; i < NR; i++ {
		for j := 0; j < NM; j++ {
			a, b, c, d := m.Node(i, j), m.Node(i+1, j), m.Node(i+1, j+1), m.Node(i, j+1)
			if (i+j)%2 == 0 {
				m.Tris = append(m.Tris, [3]int{a, b, c}, [3]int{a, c, d})
			} else {
				m.Tris = append(m.Tris, [3]int{a, b, d}, [3]int{b, c, d})
			}
		}
	}
	m.NodeTris = make([][]int, m.N)
	type ek struct{ a, b int }
	edges := map[ek][2]int{}
	for t, tr := range m.Tris {
		for k := 0; k < 3; k++ {
			m.NodeTris[tr[k]] = append(m.NodeTris[tr[k]], t)
			a, b := tr[k], tr[(k+1)%3]
			key := ek{a, b}
			if a > b {
				key = ek{b, a}
			}
			if v, ok := edges[key]; ok {
				v[1] = t
				edges[key] = v
			} else {
				edges[key] = [2]int{t, -1}
			}
		}
	}
	opp := func(t, a, b int) int {
		for _, n := range m.Tris[t] {
			if n != a && n != b {
				return n
			}
		}
		return -1
	}
	for k, v := range edges {
		if v[1] < 0 {
			continue
		}
		// Kante in der Orientierung von Dreieck T0 (a→b), damit T0 links liegt
		a, b := k.a, k.b
		tr := m.Tris[v[0]]
		for q := 0; q < 3; q++ {
			if tr[q] == k.b && tr[(q+1)%3] == k.a {
				a, b = k.b, k.a
			}
		}
		m.Hinges = append(m.Hinges, Hinge{E0: a, E1: b, O0: opp(v[0], a, b), O1: opp(v[1], a, b), T0: v[0], T1: v[1]})
	}
	// deterministische Reihenfolge
	sortHinges(m.Hinges)
	return m
}

func sortHinges(h []Hinge) {
	// einfache Einfügesortierung nach (E0,E1) – deterministisch, Laufzeit unkritisch
	less := func(a, b Hinge) bool {
		if a.E0 != b.E0 {
			return a.E0 < b.E0
		}
		return a.E1 < b.E1
	}
	for i := 1; i < len(h); i++ {
		x := h[i]
		j := i - 1
		for j >= 0 && less(x, h[j]) {
			h[j+1] = h[j]
			j--
		}
		h[j+1] = x
	}
}

// Elem enthält die Referenzdaten und die über die Dicke integrierten Steifigkeiten eines Dreiecks.
type Elem struct {
	DmInv [4]float64 // [i00 i01; i10 i11]
	A0    float64
	FibG  [3]Vec        // Faserrichtungen global (vom Aufrufer gesetzt)
	FibW  [3]float64    // Gewichte der Faserfamilien
	Fib   [3][2]float64 // Faserrichtungen lokal (aus FibG projiziert)
	Mm    float64       // ∫μ dz (N/mm)
	K1m   float64       // ∫k1 dz (N/mm)
	D     float64       // Biegesteifigkeit (N·mm)
}

// Spring ist eine Zugfeder (Naht) zwischen zwei Knoten; wirkt nur auf Zug.
type Spring struct {
	A, B  int
	L0, K float64
}

// Tendon ist ein Nahtstich mit fester Fadenspannung T (N) zwischen zwei Punkten in Dreiecken (baryzentrisch).
// EA, EB: Abstand des Stichkanals von der Mittelfläche (mm, + = vorn); daraus entsteht ein Moment T·e.
type Tendon struct {
	TA, TB int
	WA, WB [3]float64
	T      float64
	EA, EB float64
}

// Plate ist eine ebene Applanationsplatte z = Z (Hornhautvorderfläche darf nicht darüber).
type Plate struct {
	Z, Kpen float64
	AntOff  []float64 // Abstand Vorderfläche – Knoten (mm)
	KN      []float64 // optional: Steifigkeit je Knoten (N/mm), z. B. nachgiebiges Gewebe vor der Membran
}

// K liefert die Kontaktsteifigkeit am Knoten i.
func (p *Plate) K(i int) float64 {
	if p.KN != nil {
		return p.KN[i]
	}
	return p.Kpen
}

// Model ist die Schale mit Referenz (spannungsfrei), Material und Lasten.
type Model struct {
	M       *Mesh
	X       []Vec // Referenzlage
	El      []Elem
	HK      []float64 // Biegefedern je Kante
	Theta0  []float64
	K2      float64
	CB      float64 // Kalibrierfaktor Biegung
	Springs []Spring
	Tendons []Tendon

	P      float64   // Innendruck (MPa)
	Pext   []float64 // äußerer Druck je Dreieck (MPa, nach innen), optional
	Plate  *Plate
	Fried  bool    // Druck-Volumen-Kopplung nach Friedenwald
	Pref   float64 // Bezugsdruck
	Vref   float64 // Bezugsvolumen (mm³ = µl)
	KFried float64 // Rigiditätskoeffizient (1/µl, log10)

	PlateForce float64
	// Gleitlager: Knoten mit SlideDir ≠ 0 bewegen sich nur entlang dieser Richtung (Straffeder senkrecht dazu)
	SlideDir []Vec
	SlideX0  []Vec
	SlideK   float64
	mass     []float64
	lu       *band
	luW, luG []float64
	luBeta   float64
	luDt     float64
	ReuseLU  bool // Faktorisierung über Aufrufe hinweg weiterverwenden (Zeitintegration)
	LastIt   int
	LastRes  float64

	// Dynamik (Newmark, mittlere Beschleunigung): Trägheits- und Dämpfungskräfte im Residuum
	Dyn              bool
	DynDt            float64
	DynM, DynC       []float64 // Knotenmasse (N·s²/mm), Dämpfung (N·s/mm)
	DynX, DynV, DynA []Vec     // Zustand zu Beginn des Schritts

	// Viskoelastizität (nur in der Zeitintegration, siehe visc.go): Sofortanteil β, Relaxationszeit τ (s)
	ViscBeta, ViscTau float64
	ViscQS            bool // Viskosität auch ohne Trägheit (quasistatische Laststufen)
	viscQ, viscS      [][3]float64
	viscQh, viscMh    []float64
}

// DynAccVel: Beschleunigung und Geschwindigkeit am Schrittende für die Lage xi (Newmark β = 1/4, γ = 1/2).
func (md *Model) DynAccVel(i int, xi Vec) (a, v Vec) {
	dt := md.DynDt
	for k := 0; k < 3; k++ {
		a[k] = 4/(dt*dt)*(xi[k]-md.DynX[i][k]-dt*md.DynV[i][k]) - md.DynA[i][k]
		v[k] = 2/dt*(xi[k]-md.DynX[i][k]) - md.DynV[i][k]
	}
	return
}

// NewModel legt ein Modell an.
func NewModel(m *Mesh) *Model {
	return &Model{M: m, X: make([]Vec, m.N), El: make([]Elem, len(m.Tris)), HK: make([]float64, len(m.Hinges)),
		Theta0: make([]float64, len(m.Hinges)), K2: 120, CB: 0.15, KFried: 0.0215}
}

// SetRef übernimmt die Referenzlage und berechnet Elementdaten und Ruhewinkel.
func (md *Model) SetRef(X []Vec) {
	copy(md.X, X)
	if md.SlideDir != nil {
		md.SlideX0 = Copy(X)
	}
	for t, tr := range md.M.Tris {
		md.ElemRef(t, X[tr[0]], X[tr[1]], X[tr[2]], md.El[t].FibG)
	}
	for h, hg := range md.M.Hinges {
		md.Theta0[h] = dihedral(X[hg.O0], X[hg.O1], X[hg.E0], X[hg.E1])
	}
	md.UpdateBending()
}

// ElemRef setzt die spannungsfreie Form eines Elements aus drei Referenzpunkten (Faserrichtungen fibG global).
// Damit lassen sich Eigendehnungen einzelner Elemente vorgeben (z. B. verdrehte Naht).
func (md *Model) ElemRef(t int, x0, x1, x2 Vec, fibG [3]Vec) {
	e := &md.El[t]
	d1, d2 := sub(x1, x0), sub(x2, x0)
	L := norm(d1)
	e1 := scale(d1, 1/L)
	n := cross(d1, d2)
	e.A0 = 0.5 * norm(n)
	n = scale(n, 1/norm(n))
	e2 := cross(n, e1)
	// Dm = [[L, a],[0, b]]
	a, b := dot(d2, e1), dot(d2, e2)
	det := L * b
	e.DmInv = [4]float64{1 / L, -a / det, 0, 1 / b}
	for f := 0; f < 3; f++ {
		g := fibG[f]
		u, v := dot(g, e1), dot(g, e2)
		l := math.Hypot(u, v)
		if l < 1e-12 {
			e.Fib[f] = [2]float64{1, 0}
		} else {
			e.Fib[f] = [2]float64{u / l, v / l}
		}
	}
}

// UpdateBending setzt die Biegefedern aus den Elementsteifigkeiten (nach Materialänderungen aufrufen).
func (md *Model) UpdateBending() {
	for h, hg := range md.M.Hinges {
		e0, e1 := md.El[hg.T0], md.El[hg.T1]
		el := norm(sub(md.X[hg.E1], md.X[hg.E0]))
		md.HK[h] = md.CB * 0.5 * (e0.D + e1.D) * 3 * el * el / (e0.A0 + e1.A0)
	}
	md.mass = nil
}

// dihedral: Winkel zwischen den Dreiecken (x1,x3,x4) und (x2,x4,x3) (Bridson 2003), 0 = eben.
func dihedral(x1, x2, x3, x4 Vec) float64 {
	e := sub(x4, x3)
	n1 := cross(sub(x1, x3), sub(x1, x4))
	n2 := cross(sub(x2, x4), sub(x2, x3))
	en := norm(e)
	l1, l2 := norm(n1), norm(n2)
	if en == 0 || l1 == 0 || l2 == 0 {
		return 0
	}
	n1 = scale(n1, 1/l1)
	n2 = scale(n2, 1/l2)
	return math.Atan2(dot(cross(n1, n2), scale(e, 1/en)), dot(n1, n2))
}

// Volume: Volumen zwischen Fläche und der Limbusebene (mm³ = µl).
func (md *Model) Volume(x []Vec) float64 {
	z0 := x[md.M.Node(md.M.NR, 0)][2]
	O := Vec{0, 0, z0}
	V := 0.0
	for _, tr := range md.M.Tris {
		a, b, c := sub(x[tr[0]], O), sub(x[tr[1]], O), sub(x[tr[2]], O)
		V += dot(a, cross(b, c)) / 6
	}
	return V
}

// Pressure liefert den Innendruck (mit Friedenwald-Kopplung, falls aktiv).
func (md *Model) Pressure(x []Vec) float64 {
	if !md.Fried {
		return md.P
	}
	dV := md.Vref - md.Volume(x) // verdrängtes Volumen
	return md.Pref * math.Pow(10, md.KFried*dV)
}

// Forces berechnet die Knotenkräfte (ohne Lagerkräfte zu nullen).
func (md *Model) Forces(x []Vec, f []Vec) {
	for i := range f {
		f[i] = Vec{}
	}
	P := md.Pressure(x)
	va, vb := md.viscCoef()
	for t, tr := range md.M.Tris {
		e := &md.El[t]
		a, b, c := tr[0], tr[1], tr[2]
		d1, d2 := sub(x[b], x[a]), sub(x[c], x[a])
		i00, i01, i10, i11 := e.DmInv[0], e.DmInv[1], e.DmInv[2], e.DmInv[3]
		F0 := add(scale(d1, i00), scale(d2, i10))
		F1 := add(scale(d1, i01), scale(d2, i11))
		C00, C01, C11 := dot(F0, F0), dot(F0, F1), dot(F1, F1)
		det := C00*C11 - C01*C01
		if det <= 1e-12 {
			det = 1e-12
		}
		S00, S01, S11 := md.memStress(t, C00, C01, C11)
		if va > 0 {
			q, sn := md.viscQ[t], md.viscS[t]
			S00 = (1+va)*S00 + vb*q[0] - va*sn[0]
			S01 = (1+va)*S01 + vb*q[1] - va*sn[1]
			S11 = (1+va)*S11 + vb*q[2] - va*sn[2]
		}
		P0 := add(scale(F0, S00), scale(F1, S01))
		P1 := add(scale(F0, S01), scale(F1, S11))
		H0 := scale(add(scale(P0, i00), scale(P1, i01)), e.A0)
		H1 := scale(add(scale(P0, i10), scale(P1, i11)), e.A0)
		f[b] = sub(f[b], H0)
		f[c] = sub(f[c], H1)
		f[a] = add(f[a], add(H0, H1))
		// Druck
		pp := P
		if md.Pext != nil {
			pp -= md.Pext[t]
		}
		if pp != 0 {
			Av := scale(cross(d1, d2), 0.5*pp/3)
			f[a] = add(f[a], Av)
			f[b] = add(f[b], Av)
			f[c] = add(f[c], Av)
		}
	}
	// Biegung
	for h, hg := range md.M.Hinges {
		k := md.HK[h]
		if k == 0 {
			continue
		}
		x1, x2, x3, x4 := x[hg.O0], x[hg.O1], x[hg.E0], x[hg.E1]
		th := dihedral(x1, x2, x3, x4)
		g1, g2, g3, g4 := dihedralGrad(x1, x2, x3, x4)
		dE := 2 * k * (th - md.Theta0[h])
		if va > 0 {
			dE = (1+va)*dE + vb*md.viscQh[h] - va*md.viscMh[h]
		}
		f[hg.O0] = sub(f[hg.O0], scale(g1, dE))
		f[hg.O1] = sub(f[hg.O1], scale(g2, dE))
		f[hg.E0] = sub(f[hg.E0], scale(g3, dE))
		f[hg.E1] = sub(f[hg.E1], scale(g4, dE))
	}
	// Nähte (nur Zug)
	for _, s := range md.Springs {
		d := sub(x[s.B], x[s.A])
		L := norm(d)
		if L <= s.L0 || L == 0 {
			continue
		}
		F := scale(d, s.K*(L-s.L0)/L)
		f[s.A] = add(f[s.A], F)
		f[s.B] = sub(f[s.B], F)
	}
	// Nahtstiche mit fester Spannung (Folgekräfte, ohne Tangentenanteil)
	for _, td := range md.Tendons {
		ta, tb := md.M.Tris[td.TA], md.M.Tris[td.TB]
		var xa, xb Vec
		for k := 0; k < 3; k++ {
			xa = add(xa, scale(x[ta[k]], td.WA[k]))
			xb = add(xb, scale(x[tb[k]], td.WB[k]))
		}
		d := sub(xb, xa)
		L := norm(d)
		if L == 0 || td.T == 0 {
			continue
		}
		u := scale(d, 1/L)
		for k := 0; k < 3; k++ {
			f[ta[k]] = add(f[ta[k]], scale(u, td.T*td.WA[k]))
			f[tb[k]] = sub(f[tb[k]], scale(u, td.T*td.WB[k]))
		}
		if td.EA != 0 {
			coupleForces(x, ta, xa, scale(u, td.T), td.EA, f)
		}
		if td.EB != 0 {
			coupleForces(x, tb, xb, scale(u, -td.T), td.EB, f)
		}
	}
	// Gleitlager
	if md.SlideDir != nil {
		for i, d := range md.SlideDir {
			if d == (Vec{}) {
				continue
			}
			u := sub(x[i], md.SlideX0[i])
			perp := sub(u, scale(d, dot(u, d)))
			f[i] = sub(f[i], scale(perp, md.SlideK))
		}
	}
	// Trägheit und Dämpfung
	if md.Dyn {
		for i := range x {
			if md.M.Fixed[i] {
				continue
			}
			a, v := md.DynAccVel(i, x[i])
			for k := 0; k < 3; k++ {
				f[i][k] -= md.DynM[i]*a[k] + md.DynC[i]*v[k]
			}
		}
	}
	// Applanationsplatte
	md.PlateForce = 0
	if md.Plate != nil {
		for i := range x {
			z := x[i][2] + md.Plate.AntOff[i]
			if z > md.Plate.Z {
				fz := md.Plate.K(i) * (z - md.Plate.Z)
				f[i][2] -= fz
				if !md.M.Fixed[i] {
					md.PlateForce += fz
				}
			}
		}
	}
}

// SpringTension liefert die Zugkraft je Naht (N).
func (md *Model) SpringTension(x []Vec) []float64 {
	out := make([]float64, len(md.Springs))
	for k, s := range md.Springs {
		L := norm(sub(x[s.B], x[s.A]))
		if L > s.L0 {
			out[k] = s.K * (L - s.L0)
		}
	}
	return out
}

// dihedralGrad: Gradienten des Diederwinkels nach x1..x4 (Bridson et al. 2003).
func dihedralGrad(x1, x2, x3, x4 Vec) (g1, g2, g3, g4 Vec) {
	e := sub(x4, x3)
	en := norm(e)
	n1 := cross(sub(x1, x3), sub(x1, x4))
	n2 := cross(sub(x2, x4), sub(x2, x3))
	q1, q2 := dot(n1, n1), dot(n2, n2)
	if en == 0 || q1 == 0 || q2 == 0 {
		return
	}
	g1 = scale(n1, -en/q1)
	g2 = scale(n2, -en/q2)
	g3 = add(scale(n1, -dot(sub(x1, x4), e)/en/q1), scale(n2, -dot(sub(x2, x4), e)/en/q2))
	g4 = add(scale(n1, dot(sub(x1, x3), e)/en/q1), scale(n2, dot(sub(x2, x3), e)/en/q2))
	return
}

// Dihedral exportiert für Tests.
func Dihedral(x1, x2, x3, x4 Vec) float64 { return dihedral(x1, x2, x3, x4) }

// DihedralGrad exportiert für Tests.
func DihedralGrad(x1, x2, x3, x4 Vec) (Vec, Vec, Vec, Vec) { return dihedralGrad(x1, x2, x3, x4) }

// prepMass: Vorkonditionierung der Relaxation (FIRE) (Steifigkeitsschätzung je Knoten).
func (md *Model) prepMass() {
	m := make([]float64, md.M.N)
	for t, tr := range md.M.Tris {
		e := md.El[t]
		k := 6*e.Mm + 30*e.K1m
		for _, n := range tr {
			m[n] += k
		}
	}
	for h, hg := range md.M.Hinges {
		e0, e1 := md.El[hg.T0], md.El[hg.T1]
		el := norm(sub(md.X[hg.E1], md.X[hg.E0]))
		hh := 2 * math.Min(e0.A0, e1.A0) / el
		k := 2 * md.HK[h] / (hh * hh)
		m[hg.O0] += k
		m[hg.O1] += k
		m[hg.E0] += k
		m[hg.E1] += k
	}
	for i := range m {
		if m[i] <= 0 {
			m[i] = 1
		}
	}
	md.mass = m
}

// Relax löst das statische Gleichgewicht (FIRE). x wird überschrieben.
// Rückgabe: Iterationen und relatives Residuum.
func (md *Model) Relax(x []Vec, maxIt int, tol float64) (int, float64) {
	if md.mass == nil {
		md.prepMass()
	}
	N := md.M.N
	f := make([]Vec, N)
	v := make([]Vec, N)
	dt, dtMax := 0.1, 0.6
	alpha, nPos := 0.1, 0
	// Kraftmaßstab: Druck × mittlere Knotenfläche
	area := 0.0
	for _, e := range md.El {
		area += e.A0
	}
	fs := math.Max(md.P, 1e-4) * area / float64(N)
	res := 0.0
	it := 0
	for it = 0; it < maxIt; it++ {
		md.Forces(x, f)
		res = 0
		Pw, fn, vn := 0.0, 0.0, 0.0
		for i := 0; i < N; i++ {
			if md.M.Fixed[i] {
				f[i] = Vec{}
				v[i] = Vec{}
				continue
			}
			a := norm(f[i])
			if a > res {
				res = a
			}
			g := scale(f[i], 1/md.mass[i])
			Pw += dot(g, v[i])
			fn += dot(g, g)
			vn += dot(v[i], v[i])
		}
		res /= fs
		if res < tol {
			break
		}
		if Pw > 0 {
			fn, vn = math.Sqrt(fn), math.Sqrt(vn)
			for i := 0; i < N; i++ {
				if md.M.Fixed[i] {
					continue
				}
				g := scale(f[i], 1/md.mass[i])
				v[i] = add(scale(v[i], 1-alpha), scale(g, alpha*vn/math.Max(fn, 1e-30)))
			}
			nPos++
			if nPos > 5 {
				dt = math.Min(dt*1.1, dtMax)
				alpha *= 0.99
			}
		} else {
			for i := range v {
				v[i] = Vec{}
			}
			dt *= 0.5
			alpha = 0.1
			nPos = 0
		}
		for i := 0; i < N; i++ {
			if md.M.Fixed[i] {
				continue
			}
			v[i] = add(v[i], scale(f[i], dt/md.mass[i]))
			x[i] = add(x[i], scale(v[i], dt))
		}
	}
	return it, res
}

// Strains liefert je Dreieck die größte Faser-Green-Dehnung E = I4−1 und das Flächenverhältnis A/A0.
func (md *Model) Strains(x []Vec) (fib []float64, areal []float64) {
	fib = make([]float64, len(md.M.Tris))
	areal = make([]float64, len(md.M.Tris))
	for t, tr := range md.M.Tris {
		e := &md.El[t]
		d1, d2 := sub(x[tr[1]], x[tr[0]]), sub(x[tr[2]], x[tr[0]])
		i00, i01, i10, i11 := e.DmInv[0], e.DmInv[1], e.DmInv[2], e.DmInv[3]
		F0 := add(scale(d1, i00), scale(d2, i10))
		F1 := add(scale(d1, i01), scale(d2, i11))
		C00, C01, C11 := dot(F0, F0), dot(F0, F1), dot(F1, F1)
		mx := 0.0
		for q := 0; q < 3; q++ {
			if e.FibW[q] == 0 {
				continue
			}
			ax, ay := e.Fib[q][0], e.Fib[q][1]
			E := ax*ax*C00 + 2*ax*ay*C01 + ay*ay*C11 - 1
			if E > mx {
				mx = E
			}
		}
		fib[t] = mx
		areal[t] = math.Sqrt(math.Max(C00*C11-C01*C01, 1e-12))
	}
	return
}

// Tension: mittlere Membrankraft (N/mm) je Dreieck (Cauchy-Resultierende, halbe Spur).
func (md *Model) Tension(x []Vec) []float64 {
	out := make([]float64, len(md.M.Tris))
	for t, tr := range md.M.Tris {
		e := &md.El[t]
		d1, d2 := sub(x[tr[1]], x[tr[0]]), sub(x[tr[2]], x[tr[0]])
		i00, i01, i10, i11 := e.DmInv[0], e.DmInv[1], e.DmInv[2], e.DmInv[3]
		F0 := add(scale(d1, i00), scale(d2, i10))
		F1 := add(scale(d1, i01), scale(d2, i11))
		C00, C01, C11 := dot(F0, F0), dot(F0, F1), dot(F1, F1)
		det := C00*C11 - C01*C01
		ci00, ci01, ci11 := C11/det, -C01/det, C00/det
		S00 := e.Mm * (1 - ci00/det)
		S01 := e.Mm * (-ci01 / det)
		S11 := e.Mm * (1 - ci11/det)
		for q := 0; q < 3; q++ {
			w := e.FibW[q]
			ax, ay := e.Fib[q][0], e.Fib[q][1]
			E := ax*ax*C00 + 2*ax*ay*C01 + ay*ay*C11 - 1
			if w == 0 {
				continue
			}
			s := 2 * e.K1m * w * fiberStress(E, md.K2)
			S00 += s * ax * ax
			S01 += s * ax * ay
			S11 += s * ay * ay
		}
		// tr(F S Fᵀ)/J
		trc := S00*C00 + 2*S01*C01 + S11*C11
		out[t] = 0.5 * trc / math.Sqrt(det)
	}
	return out
}

// Copy dupliziert eine Lage.
func Copy(x []Vec) []Vec { y := make([]Vec, len(x)); copy(y, x); return y }

// StiffEst liefert die Steifigkeitsschätzung je Knoten (N/mm) für die Zeitschrittwahl.
func (md *Model) StiffEst() []float64 {
	if md.mass == nil {
		md.prepMass()
	}
	return md.mass
}

// FiberE0: Glättung des Zug-Druck-Übergangs der Fasern (Green-Dehnung), damit die Tangente stetig bleibt.
var FiberE0 = 0.005

// fiberStress: ∂W/∂E für W = k1/(2k2)(exp(k2 Ep²) − 1) mit geglättetem positivem Anteil Ep (ohne k1).
func fiberStress(E, k2 float64) float64 {
	q := math.Sqrt(E*E + FiberE0*FiberE0)
	ep := 0.5 * (E + q)
	dep := 0.5 * (1 + E/q)
	return ep * math.Exp(math.Min(k2*ep*ep, 50)) * dep
}

// coupleForces verteilt das Moment einer im Abstand e (entlang der Flächennormale, + = vorn) vom Punkt p
// angreifenden Kraft F als Normalkräfte auf die drei Knoten des Dreiecks (Summe null, Moment exakt).
func coupleForces(x []Vec, tr [3]int, p, F Vec, e float64, f []Vec) {
	x0, x1, x2 := x[tr[0]], x[tr[1]], x[tr[2]]
	n := cross(sub(x1, x0), sub(x2, x0))
	ln := norm(n)
	if ln == 0 {
		return
	}
	n = scale(n, 1/ln)
	if n[2] < 0 {
		n = scale(n, -1)
	}
	M := scale(cross(n, F), e)
	// Moment nur der Anteil in der Ebene
	M = sub(M, scale(n, dot(M, n)))
	v := cross(n, M) // Σ α_i r_i = n × M
	e1 := sub(x1, x0)
	e1 = scale(e1, 1/norm(e1))
	e2 := cross(n, e1)
	var A [3][3]float64
	b := [3]float64{0, dot(v, e1), dot(v, e2)}
	for i, xi := range []Vec{x0, x1, x2} {
		r := sub(xi, p)
		A[0][i] = 1
		A[1][i] = dot(r, e1)
		A[2][i] = dot(r, e2)
	}
	det := func(M [3][3]float64) float64 {
		return M[0][0]*(M[1][1]*M[2][2]-M[1][2]*M[2][1]) - M[0][1]*(M[1][0]*M[2][2]-M[1][2]*M[2][0]) + M[0][2]*(M[1][0]*M[2][1]-M[1][1]*M[2][0])
	}
	D := det(A)
	if D == 0 {
		return
	}
	for k := 0; k < 3; k++ {
		B := A
		for r := 0; r < 3; r++ {
			B[r][k] = b[r]
		}
		f[tr[k]] = add(f[tr[k]], scale(n, det(B)/D))
	}
}
