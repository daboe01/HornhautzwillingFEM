// Copyright © 2026 Prof. Dr. Daniel Böhringer, Klinik für Augenheilkunde, Universitätsklinikum Freiburg.
// Alle Rechte vorbehalten. Nur für Forschung sowie Aus- und Weiterbildung, kein Medizinprodukt.

package sim

import (
	"math"

	"hornhautzwilling/cornea"
	"hornhautzwilling/fem"
)

// Luftstoß und Augenlagerung (kalibriert am gesunden 35-jährigen Standardauge, siehe Handbuch).
var (
	PuffShape    = "gauss" // zeitlicher Verlauf: gauss (kalibriert) oder joda (Joda et al. 2016, Abb. 2b, Spitze 95 mmHg)
	PuffPeakMmHg = 63.0    // Spitzendruck am Apex (kalibriert)
	PuffSigmaMm  = 1.3     // räumliche Breite (σ; Joda 2016, Abb. 2a: etwa 1,25 mm)
	PuffCenterMs = 12.0    // zeitliche Spitze
	PuffWidthMs  = 5.0     // zeitliche Breite (σ, Gauß)
	FluidLenMm   = 1.5     // mitbewegte Kammerwasser-Säule (Zusatzmasse)
	DampNsMm3    = 2e-5    // viskose Dämpfung je Fläche (N·s/mm³)
	EyeMassKg    = 0.007
	EyeKNmm      = 0.21 // Rückstellung der Orbita (N/mm)
	EyeZeta      = 0.9  // Dämpfungsgrad der Augenbewegung
	CorvisDtMs   = 0.2  // Zeitschritt (implizit)
	CorvisDebug  = false
	ViscScale    = 1.0 // Faktor auf den Sofortanteil β (CXL-Gewebe: siehe Handbuch)
	// IOP aus der A1-Zeit (Kalibrierung am Referenzauge) und biomechanisch korrigiert
	NCTa, NCTb                     = -49.29, 8.493                   // IOPnct = a + b · A1-Zeit (ms)
	BIOPc0, BIOPc1, BIOPc2, BIOPc3 = -50.77, 8.693, -0.0257, -0.1471 // bIOP = c0 + c1·A1 + c2·(CCT−545) + c3·(Alter−35)
)

// CorvisFrame: horizontales Profil der Vorderfläche (Laborsystem) zu einem Zeitpunkt.
type CorvisFrame struct {
	Label string    `json:"label"`
	T     float64   `json:"t"`
	X     []float64 `json:"x"`
	Z     []float64 `json:"z"`
}

// CorvisResult: Zeitreihen und Kennzahlen.
type CorvisResult struct {
	T, DA, Def, Eye, Puff, IOP, Rinv []float64
	A1T, A2T, HCT                    float64
	A1L, A2L, A1V, A2V               float64
	DAmax, DefMax, EyeMax, PD, HCR   float64
	DARatio2, IIR, SPA1, DefA1       float64
	IOPnct, BIOP, IOPJoda            float64
	Frames                           []CorvisFrame
	Ok                               bool
}

// JodaIOP: Korrekturgleichung (1) von Joda et al. 2016 für die Corvis-IOP nach zentraler Dicke (µm) und Alter.
func JodaIOP(cvs, cct, age float64) float64 {
	c1 := 4.67e-7*cct*cct - 7.8e-4*cct + 0.63
	c2 := -1.73e-5*cct*cct + 2.02e-3*cct - 0.97
	cc := 10 + (cvs+1.16)/0.389
	ca := -2.01e-5*age*age + 1.3e-3*age + 1.00
	return (c1*cc + c2) * ca
}

// jodaPuff: am Auge wirkender Druck relativ zum Maximum über der Zeit (ms), abgelesen aus Joda et al. 2016, Abb. 2b.
var jodaPuff = [][2]float64{{0, 0}, {4.5, 0}, {5, 0.03}, {6, 0.13}, {8, 0.32}, {10, 0.51}, {12, 0.67}, {14, 0.82},
	{16, 0.93}, {18, 1.0}, {19, 1.0}, {20, 0.97}, {22, 0.85}, {23, 0.74}, {24, 0.55}, {25, 0.32}, {26, 0.05}, {26.5, 0}, {40, 0}}

// puffShape: relativer Luftstoßdruck zur Zeit t (ms).
func puffShape(tms float64) float64 {
	if PuffShape != "joda" {
		tm := tms - PuffCenterMs
		if tms <= 0 {
			return 0
		}
		return math.Exp(-tm * tm / (2 * PuffWidthMs * PuffWidthMs))
	}
	for k := 1; k < len(jodaPuff); k++ {
		if tms <= jodaPuff[k][0] {
			a, b := jodaPuff[k-1], jodaPuff[k]
			return a[1] + (b[1]-a[1])*(tms-a[0])/(b[0]-a[0])
		}
	}
	return 0
}

func quadFit(xs, zs []float64, w float64) (c0, c2 float64) {
	// z ≈ c0 + c1 x + c2 x² über |x| ≤ w
	var S [5]float64
	var T [3]float64
	for i := range xs {
		x := xs[i]
		if math.Abs(x) > w {
			continue
		}
		p := 1.0
		for k := 0; k < 5; k++ {
			S[k] += p
			if k < 3 {
				T[k] += p * zs[i]
			}
			p *= x
		}
	}
	// 3×3 Normalgleichungen
	A := [3][4]float64{{S[0], S[1], S[2], T[0]}, {S[1], S[2], S[3], T[1]}, {S[2], S[3], S[4], T[2]}}
	for c := 0; c < 3; c++ {
		p := c
		for r := c + 1; r < 3; r++ {
			if math.Abs(A[r][c]) > math.Abs(A[p][c]) {
				p = r
			}
		}
		A[c], A[p] = A[p], A[c]
		if A[c][c] == 0 {
			return 0, 0
		}
		for r := 0; r < 3; r++ {
			if r == c {
				continue
			}
			f := A[r][c] / A[c][c]
			for k := c; k < 4; k++ {
				A[r][k] -= f * A[c][k]
			}
		}
	}
	return A[0][3] / A[0][0], A[2][3] / A[2][2]
}

func interp(xs, ys []float64, x float64) float64 {
	for i := 1; i < len(xs); i++ {
		if (xs[i-1] <= x && x <= xs[i]) || (xs[i-1] >= x && x >= xs[i]) {
			if xs[i] == xs[i-1] {
				return ys[i]
			}
			w := (x - xs[i-1]) / (xs[i] - xs[i-1])
			return ys[i-1] + w*(ys[i]-ys[i-1])
		}
	}
	return math.NaN()
}

// Corvis simuliert die Luftstoß-Tonometrie (Corvis ST) dynamisch (implizit, Newmark) am Zustand x0.
func Corvis(m *cornea.Model, x0 []fem.Vec) *CorvisResult {
	mc := m.Clone()
	md := mc.Md
	mesh := mc.Mesh
	N := mesh.N
	iop := m.Cfg.Eye.IOPMmHg
	md.P = iop * cornea.MMHG
	md.Fried = true
	md.Pref = md.P
	md.Vref = md.Volume(x0)
	nT := len(mesh.Tris)
	md.Pext = make([]float64, nT)

	ant0 := m.Anterior(x0)
	off := make([]float64, N)
	for i := range off {
		off[i] = ant0[i][2] - x0[i][2]
	}
	th := m.ThicknessNode(x0)
	area := make([]float64, N)
	for t, tr := range mesh.Tris {
		for _, n := range tr {
			area[n] += md.El[t].A0 / 3
		}
	}
	const rhoC, rhoF = 1.06e-9, 1.0e-9 // N·s²/mm⁴
	mass := make([]float64, N)
	for i := 0; i < N; i++ {
		mass[i] = area[i] * (rhoC*th[i] + rhoF*FluidLenMm)
	}
	damp := make([]float64, N)
	for i := 0; i < N; i++ {
		damp[i] = DampNsMm3 * area[i]
	}
	dt := CorvisDtMs / 1000
	md.Dyn = true
	md.DynDt = dt
	md.DynM = mass
	md.DynC = damp
	md.ReuseLU = true
	if f := m.Cfg.Measure.ViscFracPct / 100; f > 0 && f < 0.95 && m.Cfg.Measure.ViscTauMs > 0 {
		md.ViscBeta = ViscScale * f / (1 - f)
		md.ViscTau = m.Cfg.Measure.ViscTauMs / 1000
		md.ViscInit(x0)
	}
	// Profil-Knoten: horizontaler Meridian (0° rechts, 180° links)
	var pn []int
	for i := mesh.NR; i >= 1; i-- {
		pn = append(pn, mesh.Node(i, mesh.NM/2))
	}
	pn = append(pn, 0)
	for i := 1; i <= mesh.NR; i++ {
		pn = append(pn, mesh.Node(i, 0))
	}
	profile := func(x []fem.Vec, ze float64) ([]float64, []float64) {
		xs := make([]float64, len(pn))
		zs := make([]float64, len(pn))
		for k, n := range pn {
			xs[k] = x[n][0]
			zs[k] = x[n][2] + off[n] - ze
		}
		return xs, zs
	}
	px0, pz0 := profile(x0, 0)
	apex0 := pz0[mesh.NR]

	x := fem.Copy(x0)
	md.DynX = fem.Copy(x0)
	md.DynV = make([]fem.Vec, N)
	md.DynA = make([]fem.Vec, N)
	ze, ve := 0.0, 0.0
	Me := EyeMassKg * 1e-3
	ce := 2 * EyeZeta * math.Sqrt(EyeKNmm*Me)
	Pk := PuffPeakMmHg * cornea.MMHG
	s2 := 2 * PuffSigmaMm * PuffSigmaMm
	res := &CorvisResult{}
	tEnd := 0.032
	nSteps := int(math.Round(tEnd / dt))
	for step := 0; step <= nSteps; step++ {
		t := float64(step) * dt
		pulse := puffShape(t * 1000)
		Fback := 0.0
		for q, tr := range mesh.Tris {
			cx := (x[tr[0]][0] + x[tr[1]][0] + x[tr[2]][0]) / 3
			cy := (x[tr[0]][1] + x[tr[1]][1] + x[tr[2]][1]) / 3
			p := Pk * pulse * math.Exp(-(cx*cx+cy*cy)/s2)
			md.Pext[q] = p
			if p > 0 {
				d1, d2 := fem.Sub(x[tr[1]], x[tr[0]]), fem.Sub(x[tr[2]], x[tr[0]])
				Fback += p * 0.5 * fem.Cross(d1, d2)[2]
			}
		}
		if step > 0 {
			// implizit: Gleichgewicht mit Trägheit am Schrittende
			copy(md.DynX, x)
			// Prädiktor: konstante Beschleunigung
			for i := 0; i < N; i++ {
				if mesh.Fixed[i] {
					continue
				}
				for kk := 0; kk < 3; kk++ {
					x[i][kk] += dt*md.DynV[i][kk] + 0.25*dt*dt*md.DynA[i][kk]*2
				}
			}
			if !dynStep(md, x, mesh.Fixed, dt, 0) {
				return res
			}
			ae := (Fback - EyeKNmm*ze - ce*ve) / Me
			ve += dt * ae
			ze += dt * ve
		}
		{
			xs, zs := profile(x, ze)
			_, c2 := quadFit(xs, zs, 1.0)
			_, c2w := quadFit(xs, zs, 1.5)
			da := apex0 - zs[mesh.NR]
			res.T = append(res.T, t*1000)
			res.DA = append(res.DA, da)
			res.Eye = append(res.Eye, ze)
			res.Def = append(res.Def, da-ze)
			res.Puff = append(res.Puff, PuffPeakMmHg*pulse)
			res.IOP = append(res.IOP, md.Pressure(x)/cornea.MMHG)
			ri := 0.0
			if c2w > 0 {
				ri = 2 * c2w
			}
			res.Rinv = append(res.Rinv, ri)
			_ = c2
			res.Frames = append(res.Frames, CorvisFrame{T: t * 1000, X: xs, Z: zs})
		}
		if math.IsNaN(x[0][2]) || math.Abs(x[0][2]) > 10 {
			return res
		}
	}
	res.Ok = true
	analyseCorvis(res, m, px0, pz0)
	return res
}

func analyseCorvis(r *CorvisResult, m *cornea.Model, px0, pz0 []float64) {
	n := len(r.T)
	c2s := make([]float64, n)
	for k := 0; k < n; k++ {
		_, c2s[k] = quadFit(r.Frames[k].X, r.Frames[k].Z, 1.0)
	}
	iHC := 0
	for k := 0; k < n; k++ {
		if r.DA[k] > r.DA[iHC] {
			iHC = k
		}
		if r.Eye[k] > r.EyeMax {
			r.EyeMax = r.Eye[k]
		}
		if r.Def[k] > r.DefMax {
			r.DefMax = r.Def[k]
		}
	}
	iA1, iA2 := -1, -1
	for k := 1; k <= iHC; k++ {
		if c2s[k-1] < 0 && c2s[k] >= 0 {
			iA1 = k
			break
		}
	}
	for k := iHC + 1; k < n; k++ {
		if c2s[k-1] >= 0 && c2s[k] < 0 {
			iA2 = k
			break
		}
	}
	at := func(i int) float64 {
		if i <= 0 {
			return r.T[0]
		}
		// lineare Interpolation des Nulldurchgangs
		w := -c2s[i-1] / (c2s[i] - c2s[i-1])
		return r.T[i-1] + w*(r.T[i]-r.T[i-1])
	}
	vel := func(i int) float64 {
		if i < 2 || i >= n-1 {
			return 0
		}
		return (r.Def[i+1] - r.Def[i-1]) / (r.T[i+1] - r.T[i-1]) // mm/ms = m/s
	}
	length := func(i int) float64 {
		fr := r.Frames[i]
		c := len(fr.X) / 2
		z0 := fr.Z[c]
		tol := 0.015
		lx, rx := 0.0, 0.0
		for k := c; k < len(fr.X)-1; k++ {
			if math.Abs(fr.Z[k+1]-z0) > tol {
				g := (tol - math.Abs(fr.Z[k]-z0)) / math.Max(math.Abs(fr.Z[k+1]-z0)-math.Abs(fr.Z[k]-z0), 1e-9)
				rx = fr.X[k] + g*(fr.X[k+1]-fr.X[k])
				break
			}
		}
		for k := c; k > 0; k-- {
			if math.Abs(fr.Z[k-1]-z0) > tol {
				g := (tol - math.Abs(fr.Z[k]-z0)) / math.Max(math.Abs(fr.Z[k-1]-z0)-math.Abs(fr.Z[k]-z0), 1e-9)
				lx = fr.X[k] + g*(fr.X[k-1]-fr.X[k])
				break
			}
		}
		return rx - lx
	}
	r.HCT = r.T[iHC]
	r.DAmax = r.DA[iHC]
	if iA1 > 0 {
		r.A1T = at(iA1)
		r.A1L = length(iA1)
		r.A1V = vel(iA1)
		r.DefA1 = r.Def[iA1]
	}
	if iA2 > 0 {
		r.A2T = at(iA2)
		r.A2L = length(iA2)
		r.A2V = vel(iA2)
	}
	// Höchste Konkavität: Abstand der Scheitelpunkte, Radius, DA-Verhältnis 2 mm
	fr := r.Frames[iHC]
	c := len(fr.X) / 2
	li, ri := 0, len(fr.X)-1
	for k := 0; k < c; k++ {
		if fr.Z[k] > fr.Z[li] {
			li = k
		}
	}
	for k := c; k < len(fr.X); k++ {
		if fr.Z[k] > fr.Z[ri] {
			ri = k
		}
	}
	r.PD = fr.X[ri] - fr.X[li]
	_, c2 := quadFit(fr.X, fr.Z, 1.5)
	if c2 > 0 {
		r.HCR = 1 / (2 * c2)
	}
	da2 := 0.0
	for _, xx := range []float64{-2, 2} {
		z0 := interp(px0, pz0, xx)
		z1 := interp(fr.X, fr.Z, xx)
		da2 += 0.5 * (z0 - z1) // Profil im Laborsystem (enthält die Augenbewegung)
	}
	if da2 > 1e-4 {
		r.DARatio2 = r.DA[iHC] / da2
	}
	// integrierter inverser Radius zwischen A1 und A2
	if iA1 > 0 && iA2 > 0 {
		for k := iA1 + 1; k <= iA2; k++ {
			r.IIR += 0.5 * (r.Rinv[k] + r.Rinv[k-1]) * (r.T[k] - r.T[k-1])
		}
	}
	e := m.Cfg.Eye
	if r.A1T > 0 {
		r.IOPnct = NCTa + NCTb*r.A1T
		r.BIOP = BIOPc0 + BIOPc1*r.A1T + BIOPc2*(e.CCTUm-545) + BIOPc3*(e.AgeY-35)
		r.IOPJoda = JodaIOP(r.IOPnct, e.CCTUm, e.AgeY)
		if r.DefA1 > 0 {
			pA1 := interp(r.T, r.Puff, r.A1T)
			r.SPA1 = (pA1 - r.BIOP) / r.DefA1
		}
	}
	// nur ausgewählte Profile behalten (Start, A1, HC, A2, Ende)
	keep := []CorvisFrame{}
	add := func(i int, lab string) {
		if i >= 0 && i < n {
			f := r.Frames[i]
			f.Label = lab
			keep = append(keep, f)
		}
	}
	add(0, "Start")
	add(iA1, "A1")
	add(iHC, "HC")
	add(iA2, "A2")
	r.Frames = keep
}

// dynStep: ein impliziter Schritt; bei Nichtkonvergenz rekursiv in zwei Halbschritte geteilt.
func dynStep(md *fem.Model, x []fem.Vec, fixed []bool, dt float64, depth int) bool {
	N := len(x)
	xs := fem.Copy(x)
	md.DynDt = dt
	md.Solve(x, 25, 1e-4)
	if CorvisDebug {
		println("dt", dt, "depth", depth, "it", md.LastIt, "res", md.LastRes)
	}
	if md.LastRes < 1e-3 {
		for i := 0; i < N; i++ {
			if fixed[i] {
				continue
			}
			a, v := md.DynAccVel(i, x[i])
			md.DynA[i], md.DynV[i] = a, v
		}
		md.ViscCommit(x)
		copy(md.DynX, x)
		return true
	}
	if depth >= 4 {
		return false
	}
	copy(x, xs)
	for h := 0; h < 2; h++ {
		// Prädiktor für den Halbschritt
		for i := 0; i < N; i++ {
			if fixed[i] {
				continue
			}
			for k := 0; k < 3; k++ {
				x[i][k] = md.DynX[i][k] + 0.5*dt*md.DynV[i][k]
			}
		}
		if !dynStep(md, x, fixed, dt/2, depth+1) {
			return false
		}
	}
	md.DynDt = dt
	return true
}
