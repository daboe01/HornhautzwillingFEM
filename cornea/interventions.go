// Copyright © 2026 Prof. Dr. Daniel Böhringer, Klinik für Augenheilkunde, Universitätsklinikum Freiburg.
// Alle Rechte vorbehalten. Nur für Forschung sowie Aus- und Weiterbildung, kein Medizinprodukt.

package cornea

import (
	"fmt"
	"math"
	"math/rand"

	"hornhautzwilling/fem"
)

// SutureK: Federsteifigkeit einer 10-0-Nylon-Einzelknüpfnaht (N/mm; E ≈ 2 GPa, Ø 20 µm, Schlinge 2 × 2 mm).
var SutureK = 0.6

// HasInterventions: ist mindestens ein Eingriff aktiv?
func (c Config) HasInterventions() bool {
	return c.CXL.Enable || c.Refractive.Enable || c.Incisions.Enable || c.Sutures.Enable || c.Graft.Misfit()
}

// ablation: myoper Abtrag (mm) am Radius r. Zentrale Krümmungsänderung wie nach Munnerlyn
// (d0 = |D|·S²/3 µm), mit glattem Übergang bis 1,3 × OZ/2 (Übergangszone ohne Knick).
// Rückgabe: Tiefe am Radius, zentrale Tiefe.
func ablation(corrD, oz, r float64) (float64, float64) {
	D := math.Abs(math.Min(corrD, 0))
	dM := D * oz * oz / 3 / 1000
	Rt := 0.65 * oz
	d0 := 2 * dM * Rt * Rt / (oz * oz)
	if r >= Rt {
		return 0, d0
	}
	q := r / Rt
	return d0 * (1 - q*q) * (1 - q*q), d0
}

// ApplyInterventions wendet die aktiven Eingriffe in klinischer Reihenfolge an
// (Transplantatpassung und -naht, refraktiver Eingriff, Relaxationsschnitte, CXL, Kompressionsnähte) und
// rechnet das neue Gleichgewicht.
func (m *Model) ApplyInterventions() error {
	c := m.Cfg
	if !c.HasInterventions() {
		return nil
	}
	if c.Graft.Misfit() {
		if err := m.applyGraftStepped(); err != nil {
			return err
		}
	}
	if c.Refractive.Enable {
		m.applyRefractive()
	}
	if c.Incisions.Enable {
		m.applyIncisions()
	}
	if c.CXL.Enable {
		m.applyCXL()
	}
	m.updateMaterialInPlace()
	if c.Sutures.Enable {
		m.applySutures()
	}
	return m.Resolve()
}

func (m *Model) currentDepth(t int, l Layer) float64 {
	epi := m.Cfg.Eye.EpiUm / 1000
	if m.Abl == nil || l.Depth0 < epi {
		return l.Depth0
	}
	return l.Depth0 - m.Abl[t]
}

func (m *Model) applyRefractive() {
	rf := m.Cfg.Refractive
	e := m.Cfg.Eye
	epi := e.EpiUm / 1000
	if m.Abl == nil {
		m.Abl = make([]float64, len(m.Mesh.Tris))
	}
	_, d0 := ablation(rf.CorrD, rf.OZMm, 0)
	if rf.CorrD > 0 {
		m.Warn = append(m.Warn, "Hyperope Korrekturen sind nicht modelliert – es wurde nichts abgetragen.")
		return
	}
	for i := 0; i < m.Mesh.N; i++ {
		d, _ := ablation(rf.CorrD, rf.OZMm, math.Hypot(m.Mesh.XY[i][0], m.Mesh.XY[i][1]))
		m.AOff[i] -= d
	}
	var front float64
	name := map[string]string{"lasik": "LASIK", "prk": "PRK", "smile": "SMILE"}[rf.Kind]
	for t := range m.Mesh.Tris {
		cx, cy := m.Centroid(t)
		r := math.Hypot(cx, cy)
		d, _ := ablation(rf.CorrD, rf.OZMm, r)
		for k := range m.Lay[t] {
			l := &m.Lay[t][k]
			switch rf.Kind {
			case "prk":
				front = epi
				if l.Depth0 >= epi && l.Depth0 < epi+d {
					l.Alive = false
				}
			case "smile":
				front = rf.CapUm / 1000
				if l.Depth0 < front && r < rf.OZMm/2+0.5 {
					l.Mult, l.MultMu = 0.8, 0.9 // Kappe trägt weitgehend mit (Seitenschnitt klein)
				}
				if l.Depth0 >= front && l.Depth0 < front+d+0.015 && r < rf.OZMm/2 {
					l.Alive = false
				}
			default: // lasik
				front = rf.FlapUm / 1000
				if l.Depth0 < front && r < rf.FlapMm/2 {
					l.Mult, l.MultMu = 0.05, 0.3 // Flap trägt kaum Zug (Lamellen durchtrennt)
				}
				if l.Depth0 >= front && l.Depth0 < front+d {
					l.Alive = false
				}
			}
		}
		if rf.Kind == "prk" {
			m.Abl[t] = d
		}
	}
	cct := e.CCTUm / 1000
	m.PTA = (front + d0) / cct
	rsb := (cct - front - d0) * 1000
	m.Events = append(m.Events, fmt.Sprintf("%s %.2f dpt, OZ %.1f mm: zentraler Abtrag %.0f µm, Reststroma %.0f µm, PTA %.0f %%", name, rf.CorrD, rf.OZMm, d0*1000, rsb, m.PTA*100))
	if m.PTA >= 0.40 {
		m.Warn = append(m.Warn, fmt.Sprintf("PTA %.0f %% ≥ 40 %%: hohes Ektasierisiko (Santhiago et al. 2014).", m.PTA*100))
	}
	if rsb < 300 && rf.Kind != "prk" {
		m.Warn = append(m.Warn, fmt.Sprintf("Reststromabett %.0f µm < 300 µm.", rsb))
	}
	if m.Cfg.Keratoconus.Enable {
		m.Warn = append(m.Warn, "Refraktiver Eingriff bei Keratokonus: kontraindiziert, Ektasie zu erwarten.")
	}
}

func (m *Model) applyIncisions() {
	ic := m.Cfg.Incisions
	mesh := m.Mesh
	// Ringabstand am Schnittradius
	sp := 0.3
	for i := 1; i <= mesh.NR; i++ {
		if mesh.R[i] >= ic.RadiusMm {
			sp = mesh.R[i] - mesh.R[i-1]
			break
		}
	}
	axes := []float64{ic.AxisDeg}
	if ic.Paired {
		axes = append(axes, ic.AxisDeg+180)
	}
	n := 0
	for t := range mesh.Tris {
		cx, cy := m.Centroid(t)
		r := math.Hypot(cx, cy)
		if math.Abs(r-ic.RadiusMm) > 0.5*sp+0.02 {
			continue
		}
		th := math.Atan2(cy, cx) * 180 / math.Pi
		in := false
		for _, a := range axes {
			d := math.Mod(th-a+540, 360) - 180
			if math.Abs(d) <= ic.ArcDeg/2 {
				in = true
			}
		}
		if !in {
			continue
		}
		tt := 0.0
		for _, l := range m.Lay[t] {
			tt += l.Dz
		}
		for k := range m.Lay[t] {
			if m.Lay[t][k].Depth0 < ic.DepthPct/100*tt {
				m.Lay[t][k].Alive = false
			}
		}
		n++
	}
	m.Events = append(m.Events, fmt.Sprintf("Relaxationsschnitte: %s %.0f° bei r = %.2f mm (OZ %.1f mm), Tiefe %.0f %%, Achse %.0f° (%d Elemente)",
		map[bool]string{true: "2 ×", false: "1 ×"}[ic.Paired], ic.ArcDeg, ic.RadiusMm, 2*ic.RadiusMm, ic.DepthPct, ic.AxisDeg, n))
}

func (m *Model) nearestNode(x, y float64) int {
	best, bd := 0, 1e9
	for i := 0; i < m.Mesh.N; i++ {
		d := math.Hypot(m.Mesh.XY[i][0]-x, m.Mesh.XY[i][1]-y)
		if d < bd && !m.Mesh.Fixed[i] {
			best, bd = i, d
		}
	}
	return best
}

func (m *Model) applySutures() {
	s := m.Cfg.Sutures
	cnt := int(math.Max(1, math.Round(s.Count)))
	axes := []float64{s.AxisDeg}
	if s.Paired {
		axes = append(axes, s.AxisDeg+180)
	}
	for _, a := range axes {
		for k := 0; k < cnt; k++ {
			th := (a + (float64(k)-float64(cnt-1)/2)*s.SpacingDeg) * math.Pi / 180
			A := m.nearestNode(s.RInMm*math.Cos(th), s.RInMm*math.Sin(th))
			B := m.nearestNode(s.ROutMm*math.Cos(th), s.ROutMm*math.Sin(th))
			if A == B {
				continue
			}
			L := fem.Norm(fem.Sub(m.X[B], m.X[A]))
			m.Md.Springs = append(m.Md.Springs, fem.Spring{A: A, B: B, L0: L - s.TightenUm/1000, K: SutureK})
		}
	}
	m.Events = append(m.Events, fmt.Sprintf("Kompressionsnähte: %d × %d bei %.0f°%s, %.1f–%.1f mm, Verkürzung %.0f µm",
		len(axes), cnt, s.AxisDeg, map[bool]string{true: " und gegenüber", false: ""}[s.Paired], s.RInMm, s.ROutMm, s.TightenUm))
}

// GraftBiteMm: halbe Stichlänge der Transplantatnaht (mm je Wundseite). In diesem Streifen wird der
// Versatz zwischen Spender und Wirt aufgenommen (Modellannahme).
var GraftBiteMm = 0.75

// GraftSlip: Winkelversatz φ(θ) (rad) zwischen Spender und Wirt am Wundrand. Zwischen den Kardinalnähten
// verteilt die fortlaufende Naht das Gewebe gleichmäßig, φ ist dort linear (Modellannahme).
func (g Graft) GraftSlip(th float64) float64 {
	a := g.Card1AxisDeg * math.Pi / 180
	e := [5]float64{0, g.Card3Deg, g.Card2Deg, g.Card4Deg, 0} // bei a, a+90°, a+180°, a+270°, a+360°
	u := math.Mod(th-a, 2*math.Pi)
	if u < 0 {
		u += 2 * math.Pi
	}
	k := int(u / (math.Pi / 2))
	if k > 3 {
		k = 3
	}
	f := u/(math.Pi/2) - float64(k)
	return ((1-f)*e[k] + f*e[k+1] + g.TwistDeg) * math.Pi / 180
}

// GraftMismatch: Fehlpassung am Wundrand bei θ: radialer Überstand des Spenders δ (mm, Mittel über die Dicke)
// und Knick Δα (rad) aus unterschiedlichen Schnittwinkeln (+ = Spalt hinten: Wunde wird zum First).
// t ist die Dicke am Wundrand (mm).
func (g Graft) GraftMismatch(th, t float64) (delta, kink float64) {
	d2r := math.Pi / 180
	tD := g.DonorTan(t)
	w := g.FemtoManual(th)
	aH := (g.HostCutDeg + g.HostTiltDeg*math.Cos(th-g.HostTiltAxDeg*d2r) + w*g.Femto.ManualCutDeg) * d2r
	ov, ax := g.OvalEff()
	_, sm := g.FemtoStep(t)
	R := g.DiamMm / 2
	delta = g.OversizeMm/2 - g.DonorSwellPct/100*R + sm - ov/4*math.Cos(2*(th-ax*d2r)) + t/2*(tD-math.Tan(aH)) - w*g.Femto.ManualGapMm -
		g.DonorSwellSec(th)*g.DonorSwellSecPct/100*R
	kink = aH - math.Atan(tD)
	return
}

// DonorTan: wirksamer Tangens des Spenderschnittwinkels bei Wunddicke t (mm).
func (g Graft) DonorTan(t float64) float64 {
	a, _ := g.FemtoStep(t)
	return math.Tan(g.DonorCutDeg*math.Pi/180) + a
}

// FemtoStep: Stufe des Empfängers weiter als die des Spenders (StepErrMm im Durchmesser). Der Spalt sitzt an der
// weiten Stufe – hinten beim Tophat, vorn beim Mushroom, in der Mitte beim Zickzack (dort halb so stark) – und
// wirkt für die Schale wie ein anderer Spenderschnittwinkel (Zusatz zum Tangens) plus gleichmäßige Untergröße
// (mm radial). Modellannahme: Spalt linear über die Dicke.
func (g Graft) FemtoStep(t float64) (tanAdd, mean float64) {
	f := g.Femto
	if !f.Active() || f.StepErrMm == 0 || t <= 0 {
		return 0, 0
	}
	s := f.StepErrMm / 2
	switch f.Profile {
	case "mushroom":
		return s / t, -s
	case "zigzag":
		return -s / 2 / t, 0
	default:
		return -s / t, 0
	}
}

// applyGraftFit: Spender und Empfänger passen nicht spannungsfrei zusammen. Modellannahmen:
//   - Kardinalnähte versetzt: Der Spenderteil des Nahtstreifens (±GraftBiteMm) ist um φ(θ) gegen den Wirt gedreht.
//   - Über-/Untergröße: Der ganze Spender ist in Ruhe um den mittleren Überstand größer (Streckung um den Apex),
//     der winkelabhängige Teil (ovale Empfängeröffnung, Trepanverkippung) wird im Nahtstreifen aufgenommen.
//   - Unterschiedliche Schnittwinkel: Der lineare Teil des Spalts über die Dicke wird als Knick Δα in den
//     Ruhewinkeln der Biegegelenke im Nahtstreifen aufgenommen, der mittlere Teil als Über-/Untergröße.
func (m *Model) applyGraftFit(g Graft) {
	R := g.DiamMm / 2
	b := GraftBiteMm
	apex := fem.Vec{0, 0, m.Ref[0][2]}
	rot := func(v fem.Vec, a float64) fem.Vec {
		c, s := math.Cos(a), math.Sin(a)
		return fem.Vec{c*v[0] - s*v[1], s*v[0] + c*v[1], v[2]}
	}
	sw := func(i int) float64 {
		r := math.Hypot(m.Mesh.XY[i][0], m.Mesh.XY[i][1])
		return math.Max(0, math.Min(1, (R+b-r)/(2*b)))
	}
	// Dicke am Wundrand
	tw, nw := 0.0, 0
	for t := range m.Mesh.Tris {
		cx, cy := m.Centroid(t)
		if math.Abs(math.Hypot(cx, cy)-R) < 0.3 {
			for _, l := range m.Lay[t] {
				tw += l.Dz
			}
			nw++
		}
	}
	if nw > 0 {
		tw /= float64(nw)
	}
	// Überstand des Spenders: gleichmäßiger Anteil δ0 (Über-/Untergröße, mittlerer Spalt aus den Schnittwinkeln)
	// und ovaler Anteil δ2·cos 2(θ−α) (ovale Empfängeröffnung). Die Verkippung des Trepans verschiebt die
	// hintere Öffnung nur (starr) und wirkt allein über den Knick.
	d2r := math.Pi / 180
	_, sm := g.FemtoStep(tw)
	// gequollen geschnittener Spender: nach dem Entquellen um die Flächenquellung kleiner (Untergröße)
	dm := g.OversizeMm/2 - g.DonorSwellPct/100*R + sm + tw/2*(g.DonorTan(tw)-math.Tan(g.HostCutDeg*d2r))
	ov, oax := g.OvalEff()
	d2 := -ov / 4
	ca, sa := math.Cos(2*oax*d2r), math.Sin(2*oax*d2r)
	k0 := 1 + dm/R
	// Spender als Einschluss mit gleichmäßiger Eigendehnung (Eshelby): in Ruhe affin um k0 größer (isotrop) und
	// um d2/R gestreckt bzw. gestaucht (ovaler Anteil, gleichwertig zur ovalen Öffnung bei rundem Spender).
	// Femto, von Hand nachgeschnittener Sektor: die Öffnung ist dort radial um ManualGapMm weiter. Wie bei der
	// ovalen Öffnung wird die Fehlpassung als Eigendehnung des Spenders angesetzt: der Spender verhält sich wie ein
	// in diesem Sektor kleinerer Einschluss (Faktor 1 − w(θ)·Spalt/R vom Apex aus; rundum = Untergröße um den
	// doppelten Spalt, Prüfung in TestFemtoStufen). Modellannahme.
	gap := g.Femto.ManualGapMm
	if !g.Femto.Active() || g.Femto.ManualDeg <= 0 {
		gap = 0
	}
	// stärker gequollener Sektor des Spenders: nach dem Entquellen dort kleiner, wie ein weiter geschnittener Sektor
	sws := g.DonorSwellSecPct / 100
	if g.DonorSwellSecDeg <= 0 {
		sws = 0
	}
	loc := func(x, y float64) float64 {
		th := math.Atan2(y, x)
		return 1 - g.FemtoManual(th)*gap/R - g.DonorSwellSec(th)*sws
	}

	aff := func(v fem.Vec) fem.Vec {
		u := fem.Sub(v, apex)
		w := fem.Scale(u, k0)
		w[0] += d2 / R * (ca*u[0] + sa*u[1])
		w[1] += d2 / R * (sa*u[0] - ca*u[1])
		if gap != 0 || sws != 0 {
			w = fem.Scale(w, loc(u[0], u[1]))
		}
		return fem.Add(apex, w)
	}
	donor := make([]bool, len(m.Mesh.Tris))
	nb, mxT := 0, 0.0
	mxD := math.Abs(dm) + math.Abs(d2) + math.Abs(g.Femto.ManualGapMm)
	for t, tr := range m.Mesh.Tris {
		cx, cy := m.Centroid(t)
		rc := math.Hypot(cx, cy)
		th := math.Atan2(cy, cx)
		in := rc < R && (dm != 0 || d2 != 0 || gap != 0 || sws != 0)
		donor[t] = in
		band := math.Abs(rc-R) <= b+0.2
		ph := 0.0
		if band {
			ph = g.GraftSlip(th)
			mxT = math.Max(mxT, math.Abs(ph)*R)
		}
		if !in && ph == 0 {
			continue
		}
		el := m.Md.El[t]
		var p [3]fem.Vec
		for i := 0; i < 3; i++ {
			p[i] = m.Ref[tr[i]]
			if in {
				p[i] = aff(p[i])
			}
			p[i] = rot(p[i], ph*sw(tr[i]))
		}
		var fg [3]fem.Vec
		sm := (sw(tr[0]) + sw(tr[1]) + sw(tr[2])) / 3
		for f := 0; f < 3; f++ {
			fg[f] = rot(el.FibG[f], ph*sm)
		}
		m.Md.ElemRef(t, p[0], p[1], p[2], fg)
		if band {
			nb++
		}
	}
	// Spender in Ruhe gleich gekrümmt, nur größer: Ruhewinkel der Gelenke zwischen Spenderelementen mitskalieren
	for h, hg := range m.Mesh.Hinges {
		if donor[hg.T0] && donor[hg.T1] {
			f := k0
			if gap != 0 || sws != 0 {
				xm := fem.Scale(fem.Add(m.Ref[hg.E0], m.Ref[hg.E1]), 0.5)
				f *= loc(xm[0], xm[1])
			}
			m.Md.Theta0[h] *= f
		}
	}
	// Knick: Ruhewinkel der Gelenke entlang der Ringe im Nahtstreifen
	rows := 0
	for i := 1; i < m.Mesh.NR; i++ {
		if math.Abs(m.Mesh.R[i]-R) < b {
			rows++
		}
	}
	mxK := 0.0
	if rows > 0 {
		for h, hg := range m.Mesh.Hinges {
			ri := m.Mesh.Ring[hg.E0]
			if ri == 0 || ri != m.Mesh.Ring[hg.E1] || math.Abs(m.Mesh.R[ri]-R) >= b {
				continue
			}
			xm := fem.Scale(fem.Add(m.Ref[hg.E0], m.Ref[hg.E1]), 0.5)
			_, kk := g.GraftMismatch(math.Atan2(xm[1], xm[0]), tw)
			if kk == 0 {
				continue
			}
			mxK = math.Max(mxK, math.Abs(kk))
			// Richtung „First“: beide Flügel nach hinten
			x := m.Ref
			o0, o1 := x[hg.O0], x[hg.O1]
			d0 := fem.Dihedral(o0, o1, x[hg.E0], x[hg.E1])
			o0[2] -= 1e-3
			o1[2] -= 1e-3
			sg := math.Copysign(1, fem.Dihedral(o0, o1, x[hg.E0], x[hg.E1])-d0)
			m.Md.Theta0[h] += sg * kk / float64(rows)
		}
		m.Md.UpdateBending()
	}
	// Stufentiefe: Transplantatrand um h höher (+) oder tiefer als der Wirt. Für die Schale eine Stufe in Ruhe,
	// verteilt über den Nahtstreifen ±b: Knick −h/2b am inneren Rand (Mulde) und +h/2b am äußeren Rand (First),
	// je Sektor gewichtet. Ein Versatz des ganzen Spenders ohne Knick wäre für die Schale eine starre Verschiebung.
	// Modellannahme: Stufe linear über den Streifen.
	if h := g.Femto.SeatMm; g.Femto.Active() && h != 0 {
		ringAt := func(r0 float64) int {
			best, bd := 0, math.Inf(1)
			for i := 1; i < m.Mesh.NR; i++ {
				if d := math.Abs(m.Mesh.R[i] - r0); d < bd {
					best, bd = i, d
				}
			}
			return best
		}
		rin, rout := ringAt(R-b), ringAt(R+b)
		kap := h / (m.Mesh.R[rout] - m.Mesh.R[rin])
		for h2, hg := range m.Mesh.Hinges {
			ri := m.Mesh.Ring[hg.E0]
			if ri != m.Mesh.Ring[hg.E1] || (ri != rin && ri != rout) {
				continue
			}
			x := m.Ref
			xm := fem.Scale(fem.Add(x[hg.E0], x[hg.E1]), 0.5)
			w := g.FemtoSeat(math.Atan2(xm[1], xm[0]))
			if w == 0 {
				continue
			}
			o0, o1 := x[hg.O0], x[hg.O1]
			d0 := fem.Dihedral(o0, o1, x[hg.E0], x[hg.E1])
			o0[2] -= 1e-3
			o1[2] -= 1e-3
			sg := math.Copysign(1, fem.Dihedral(o0, o1, x[hg.E0], x[hg.E1])-d0)
			k := kap * w
			if ri == rin {
				k = -k
			}
			m.Md.Theta0[h2] += sg * k
		}
		m.Md.UpdateBending()
	}
	if f := g.Femto; f.Active() {
		m.Events = append(m.Events, fmt.Sprintf("Femto-Trepanation (%s, hinten %.2f mm, %s): Ovalität aus dem Andocken %.3f mm (Achse %.0f°), hintere Stufe beim Empfänger %+.2f mm weiter, Handschnitt %.0f° bei %.0f° (Spalt %.2f mm, Winkel %+.0f°), Transplantatrand %+.3f mm höher (Sektor %.0f° bei %.0f°, 0 = rundum)",
			f.Profile, f.PostMm, f.Applanation, g.FemtoOval(), f.DockAxDeg, f.StepErrMm, f.ManualDeg, f.ManualPosDeg, f.ManualGapMm, f.ManualCutDeg, f.SeatMm, f.SeatDeg, f.SeatPosDeg))
	}
	if g.DonorSwellPct != 0 || g.DonorSwellSecPct != 0 {
		m.Events = append(m.Events, fmt.Sprintf("Spender beim Schnitt gequollen: Fläche %+.1f %% (Untergröße %.3f mm im Durchmesser), Sektor %.0f° bei %.0f° zusätzlich %+.1f %%",
			g.DonorSwellPct, g.DonorSwellPct/100*g.DiamMm, g.DonorSwellSecDeg, g.DonorSwellSecPosDeg, g.DonorSwellSecPct))
	}
	if g.Torsion() || g.OversizeMm != 0 || g.HostOvalMm != 0 || g.DonorCutDeg != g.HostCutDeg || g.HostTiltDeg != 0 || g.Femto.Errors() {
		m.Events = append(m.Events, fmt.Sprintf("Transplantatlage: Kardinalnähte 2/3/4 um %+.1f°/%+.1f°/%+.1f° versetzt, Verdrehung %+.1f° (max. %.2f mm am Rand); Überstand im Mittel %+.3f mm, max. %.3f mm; Schnittwinkel Spender/Empfänger %+.0f°/%+.0f°, Trepan gekippt %.0f°, max. Knick %.1f° (%d Elemente im Nahtstreifen ±%.2f mm)",
			g.Card2Deg, g.Card3Deg, g.Card4Deg, g.TwistDeg, mxT, dm, mxD, g.DonorCutDeg, g.HostCutDeg, g.HostTiltDeg, mxK*180/math.Pi, nb, b))
	}
}

// applyGraftStepped bringt Fehlpassung und Naht in Schritten auf (große Eigendehnungen konvergieren sonst nicht).
func (m *Model) applyGraftStepped() error {
	g := m.Cfg.Graft
	el0 := append([]fem.Elem(nil), m.Md.El...)
	th0 := append([]float64(nil), m.Md.Theta0...)
	ns := 4
	for st := 1; st <= ns; st++ {
		f := float64(st) / float64(ns)
		copy(m.Md.El, el0)
		copy(m.Md.Theta0, th0)
		m.Md.Tendons = nil
		gs := g
		gs.Card2Deg *= f
		gs.Card3Deg *= f
		gs.Card4Deg *= f
		gs.TwistDeg *= f
		gs.OversizeMm *= f
		gs.DonorSwellPct *= f
		gs.DonorSwellSecPct *= f
		gs.HostOvalMm *= f
		gs.DonorCutDeg *= f
		gs.HostCutDeg *= f
		gs.HostTiltDeg *= f
		gs.Femto.DistortPct *= f
		gs.Femto.StepErrMm *= f
		gs.Femto.ManualGapMm *= f
		gs.Femto.ManualCutDeg *= f
		gs.Femto.SeatMm *= f
		gs.Suture.TensionG *= f
		ev := len(m.Events)
		m.applyGraftFit(gs)
		if gs.Suture.Kind != "" {
			m.applyGraftSuture(gs)
		}
		if st < ns {
			m.Events = m.Events[:ev]
			if err := m.Resolve(); err != nil {
				return err
			}
		}
	}
	return nil
}

// locate: Dreieck und baryzentrische Gewichte für den Punkt (x, y) im Grundriss.
func (m *Model) locate(x, y float64) (int, [3]float64) {
	for t, tr := range m.Mesh.Tris {
		a, b, c := m.Mesh.XY[tr[0]], m.Mesh.XY[tr[1]], m.Mesh.XY[tr[2]]
		d := (b[1]-c[1])*(a[0]-c[0]) + (c[0]-b[0])*(a[1]-c[1])
		w0 := ((b[1]-c[1])*(x-c[0]) + (c[0]-b[0])*(y-c[1])) / d
		w1 := ((c[1]-a[1])*(x-c[0]) + (a[0]-c[0])*(y-c[1])) / d
		w2 := 1 - w0 - w1
		if w0 >= -1e-9 && w1 >= -1e-9 && w2 >= -1e-9 {
			return t, [3]float64{w0, w1, w2}
		}
	}
	return 0, [3]float64{1, 0, 0}
}

// applyGraftSuture legt die Transplantatnaht als einzelne Stiche mit fester Fadenspannung an (Modellannahmen:
// fortlaufende Fäden gleiten, alle Stiche eines Fadens tragen dieselbe Spannung; Einzelknüpfnähte je eigene;
// der Faden zwischen den Stichen auf der Oberfläche wird vernachlässigt).
func (m *Model) applyGraftSuture(g Graft) {
	su := g.Suture
	R := g.DiamMm / 2
	n := int(math.Max(1, math.Round(su.Bites)))
	seed := int64(su.Seed)
	if seed == 0 {
		seed = rand.Int63()
	}
	rng := rand.New(rand.NewSource(seed))
	T := su.TensionG * 9.81e-3
	type thread struct {
		n        int
		off, obl float64
		tf       float64
	}
	var th []thread
	switch su.Kind {
	case "double":
		t2 := 1.0
		if su.Thread2Pct > 0 {
			t2 = su.Thread2Pct / 100
		}
		th = []thread{{n, 0, su.ObliqueDeg, 1}, {n, 180 / float64(n), -su.ObliqueDeg, t2}}
	case "interrupted":
		th = []thread{{n, 0, 0, 1}}
	default:
		th = []thread{{n, 0, su.ObliqueDeg, 1}}
	}
	thick := func(t int) float64 {
		s := 0.0
		for _, l := range m.Lay[t] {
			s += l.Dz
		}
		return s
	}
	nb := 0
	for _, tr := range th {
		for k := 0; k < tr.n; k++ {
			a := (g.Card1AxisDeg + tr.off + float64(k)*360/float64(tr.n) + rng.NormFloat64()*su.SDPosDeg) * math.Pi / 180
			ob := tr.obl * math.Pi / 180
			dd := math.Max(0.1, su.DonorMm+rng.NormFloat64()*su.SDLenMm)
			dh := math.Max(0.1, su.HostMm+rng.NormFloat64()*su.SDLenMm)
			dp := math.Max(5, math.Min(98, su.DepthPct+rng.NormFloat64()*su.SDDepthPct))
			tk := T * tr.tf
			if su.Kind == "interrupted" {
				tk = T * math.Max(0, 1+rng.NormFloat64()*su.SDTension/100)
			}
			ad, ah := a-ob/2, a+ob/2
			ta, wa := m.locate((R-dd)*math.Cos(ad), (R-dd)*math.Sin(ad))
			tb, wb := m.locate((R+dh)*math.Cos(ah), (R+dh)*math.Sin(ah))
			ea := thick(ta) * (0.5 - dp/100)
			eb := thick(tb) * (0.5 - dp/100)
			m.Md.Tendons = append(m.Md.Tendons, fem.Tendon{TA: ta, TB: tb, WA: wa, WB: wb, T: tk, EA: ea, EB: eb})
			nb++
		}
	}
	name := map[string]string{"double": "doppelt fortlaufend (Kreuzstich)", "interrupted": "Einzelknüpfnähte", "running": "einfach fortlaufend"}[su.Kind]
	m.Events = append(m.Events, fmt.Sprintf("Transplantatnaht: %s, %d Stiche, %.1f/%.1f mm vom Wundrand (Spender/Wirt), Tiefe %.0f %%, Spannung %.1f g, Schrägung %.0f°; Streuung Lage %.1f°, Länge %.2f mm, Tiefe %.0f %%, Spannung %.0f %%",
		name, nb, su.DonorMm, su.HostMm, su.DepthPct, su.TensionG, su.ObliqueDeg, su.SDPosDeg, su.SDLenMm, su.SDDepthPct, su.SDTension))
}

// CXLCenter liefert das Zentrum der Behandlung.
func (m *Model) CXLCenter() (float64, float64) {
	c := m.Cfg
	if c.CXL.CenterOnCone && (c.Keratoconus.Enable || (c.Graft.Enable && c.Graft.HostKC)) {
		return m.Cone[0], m.Cone[1]
	}
	return c.CXL.XMm, c.CXL.YMm
}

// ELZASpotFlat: Konusfleck (4 mm) bei ELZA-PACE gleichmäßig statt gaußförmig versteift. Gleichmäßig
// ergäbe im Zwilling ΔZM3 ≈ −4 dpt statt −1,5 dpt (IOVS 2025), daher gaußförmig wie die Außenzone.
var ELZASpotFlat = false

func (m *Model) applyCXL() {
	c := m.Cfg
	pr := ProtocolByKey(c.CXL.Protocol)
	eta := pr.Eta
	pl := NewPlan(c.CXL, pr, m.StromaMin)
	depth := pl.FinalUm / 1000
	if c.CXL.DepthUm > 0 {
		depth = c.CXL.DepthUm / 1000
	}
	eta *= pl.KFactor
	m.Plan = &pl
	if c.CXL.SoakUm != 0 {
		m.Events = append(m.Events, fmt.Sprintf("Dicke bis zum UV-Beginn: dünnstes Stroma nach dem Abrasio %.0f µm, unter Riboflavin %.0f µm (eingestellte Änderung %.0f µm). Grenzwerte in µm Stroma gelten hier nach dem Abrasio.", pl.StromaUm, pl.FloorUm, -c.CXL.SoakUm))
	}
	if pl.Swollen {
		m.Events = append(m.Events, fmt.Sprintf("Quellung vor der Bestrahlung: dünnstes Stroma %.0f → %.0f µm mit %s, am Ende der Bestrahlung noch %.0f µm (Halbwertszeit %s). Vernetzte Schicht %.0f µm, nach dem Entquellen %.0f µm. Wirksamkeit ×%.2f (Kling 2015).",
			pl.FloorUm, pl.UVStartUm, map[bool]string{true: "hypoosmolarem Riboflavin", false: "sterilem Wasser"}[c.CXL.SwellRibo], pl.EndUm,
			map[bool]string{true: fmt.Sprintf("%.0f min, Nassaralla 2013", c.CXL.SwellHalfMin), false: "kein Rückgang, wird nachgetropft"}[c.CXL.SwellHalfMin > 0], pl.DepthUm, pl.FinalUm, pl.KFactor))
		if !c.CXL.SwellRibo {
			m.Warn = append(m.Warn, "Mit sterilem Wasser gequollen: das Riboflavin im Stroma verdünnt sich. Am Endothel kommt gleich viel UV an wie ohne Quellung, es trifft dort aber auf weniger Riboflavin; der Schutz ist kleiner als mit hypoosmolarem Riboflavin (Modellannahme).")
		}
		if pl.FinalUm < 200 {
			m.Warn = append(m.Warn, fmt.Sprintf("Nach dem Entquellen bleiben nur %.0f µm vernetztes Stroma: Quellen macht die Behandlung sicher, aber flacher – Fortschreiten trotz CXL ist möglich (Hafezi 2011).", pl.FinalUm))
		}
	}
	if pl.B.Minutes != pr.UVMin || pl.B.IrradMW != pr.IrradMW {
		m.Events = append(m.Events, fmt.Sprintf("Bestrahlung abweichend vom Protokoll: %.1f mW/cm² über %.1f min (Fluenz %.1f J/cm²); Wirksamkeit ×%.2f, vernetzte Tiefe %.0f µm.",
			pl.B.IrradMW, pl.B.Minutes, pl.B.IrradMW*pl.B.Minutes*60/1000, pl.KFactor, pl.FinalUm))
	}
	if !pr.EpiOn {
		m.Events = append(m.Events, fmt.Sprintf("Endothel: %.2f mW/cm² bei UV-Beginn (höchstens %.2f), Dosis %.2f J/cm² (Schwellen 0,35 mW/cm² und 0,65 J/cm², Wollensak 2003/2004; Spoerl 2007 zur Kalibrierung), unvernetzter Saum am Ende %.0f µm.",
			pl.B.EndoIrrad(), pl.B.EndoIrradMax(), pl.B.EndoDose(), pl.MarginUm))
		if v := pl.B.EndoLossPct(); v >= 5 {
			m.Warn = append(m.Warn, fmt.Sprintf("Endothel an der dünnsten Stelle: photodynamische Dosis %.2f J/cm², dort sterben voraussichtlich %.0f %% der Zellen (Kurve an der Serie von Kymionis 2012 angepasst; im Tierversuch Schaden ab 0,65 J/cm², Wollensak 2003). Unter 1 %% Zelltod blieben %.1f min Bestrahlung; menschliches Endothel war ex vivo widerstandsfähiger (Mooren 2016), der Wert ist eher eine obere Schranke.",
				pl.B.EndoPDT(), v, pl.B.MaxMinutes()))
		} else if v >= 1 {
			m.Warn = append(m.Warn, fmt.Sprintf("Endothel an der dünnsten Stelle nahe der Schwelle: photodynamische Dosis %.2f J/cm², Zelltod dort etwa %.0f %%.", pl.B.EndoPDT(), v))
		}
		if pl.B.IrradMW > 3.5 {
			m.Warn = append(m.Warn, "Beschleunigtes Protokoll: Der Endothelschaden ist nur nach der Dosis gerechnet. Bei hoher Bestrahlungsstärke fehlt im Gewebe Sauerstoff (Seiler 2021), der Schaden dürfte kleiner sein; Ozgurhan 2015 sah bei 30 mW/cm² in dünnen Hornhäuten keinen Zellverlust.")
		}
		if pl.MarginUm < CXLMarginUm {
			w := fmt.Sprintf("Unvernetzter Saum über dem Endothel nur %.0f µm statt %.0f µm: %.1f statt %.1f min Bestrahlung würden ihn einhalten (Optik des Zwillings).", pl.MarginUm, CXLMarginUm, pl.SafeMin, pl.B.Minutes)
			if pl.Sub400Min > 0 {
				w += fmt.Sprintf(" Das sub400-Nomogramm nennt bei %.0f µm und 3 mW/cm² %.1f min (Hafezi 2021).", pl.UVStartUm, pl.Sub400Min)
			}
			m.Warn = append(m.Warn, w)
		}
		if m.StromaMin < 400 && !pl.Swollen {
			m.Events = append(m.Events, fmt.Sprintf("Dünnstes Stroma %.0f µm < 400 µm (pauschale Regel). Nach dieser Rechnung hielte das Protokoll in voller Länge %.1f %% Zelltod bis %.0f µm ein; hier sind höchstens %.1f min vertretbar.",
				m.StromaMin, pl.LossMax, pl.SafeUm, pl.EndoMin))
		}
	}
	if pr.SwellT2 > 0 {
		st := m.StromaMin * pr.SwellT2
		m.Events = append(m.Events, fmt.Sprintf("Riboflavinlösung: Dickenfaktor ×%.2f während der Behandlung (ex vivo, Lohmüller 2025 Tab. 4), dünnstes Stroma ≈ %.0f → %.0f µm.", pr.SwellT2, m.StromaMin, st))
		if !pr.EpiOn && pr.SwellT2 < 1 && m.StromaMin >= 400 && st < 400 {
			m.Warn = append(m.Warn, fmt.Sprintf("Hyperosmolares Riboflavin (Dextran) entquillt: dünnstes Stroma kann während der Bestrahlung unter 400 µm fallen (≈ %.0f µm, ex-vivo-Schätzung).", st))
		}
	}
	if pr.UVMin > 0 && pr.UVMin < 10 {
		m.Events = append(m.Events, fmt.Sprintf("UV-Dauer %.0f min: die sauerstoffabhängige Verdichtung des vorderen Stromas setzt erst ≈ 10 min nach UV-Beginn ein (OCE, Frigelli 2024) – passt zur geringeren Wirksamkeit sehr kurzer Protokolle.", pr.UVMin))
	}
	x0, y0 := m.CXLCenter()
	K := 1 + (KCXLRef-1)*eta
	epi := c.Eye.EpiUm / 1000
	zone := c.CXL.ZoneMm / 2
	apply := func(t int, K, depth, R float64, flat bool) {
		cx, cy := m.Centroid(t)
		rho := math.Hypot(cx-x0, cy-y0) / R
		if rho > 1 {
			return
		}
		Kr := 1 + (K-1)*math.Exp(-math.Ln10*(rho/0.9)*(rho/0.9))
		if flat {
			Kr = K
		}
		for k := range m.Lay[t] {
			l := &m.Lay[t][k]
			if !l.Alive || l.Depth0 < epi {
				continue
			}
			ds := m.currentDepth(t, *l) - epi
			if ds < 0 || ds >= depth {
				continue
			}
			f := 1 + (Kr-1)*(1-ds/depth)
			if f > l.Cxl {
				l.Cxl = f
			}
		}
	}
	for t := range m.Mesh.Tris {
		apply(t, K, depth, zone, false)
		if pr.ELZA {
			apply(t, 1+(KCXLRef-1)*1.33*eta, 0.4, 2.0, ELZASpotFlat)
		}
	}
	m.Events = append(m.Events, fmt.Sprintf("CXL %s: k1-Faktor %.1f (η = %.2f), Tiefe %.0f µm, Zone %.1f mm um (%.1f; %.1f) mm%s",
		pr.Name, K, eta, depth*1000, c.CXL.ZoneMm, x0, y0, map[bool]string{true: "; Konusfleck 4 mm: Faktor ×1,33, 400 µm", false: ""}[pr.ELZA]))
}

// CXLFactorAnterior: mittlerer CXL- und Konusfaktor im vorderen Stroma (120 µm) um den Punkt (x, y).
func (m *Model) AnteriorStiffRatio(x, y, rad float64) float64 {
	epi := m.Cfg.Eye.EpiUm / 1000
	s, n := 0.0, 0.0
	for t := range m.Mesh.Tris {
		cx, cy := m.Centroid(t)
		if math.Hypot(cx-x, cy-y) > rad {
			continue
		}
		for _, l := range m.Lay[t] {
			ds := m.currentDepth(t, l) - epi
			if ds < 0 || ds > 0.12 {
				continue
			}
			v := 0.0
			if l.Alive {
				v = l.Mult * l.Cxl * m.Dmg[t] * (1 / (1 + (m.Cfg.Keratoconus.alpha-1)*m.KCw[t]))
			}
			s += v
			n++
		}
	}
	if n == 0 {
		return 1
	}
	return s / n
}

// updateMaterialInPlace: neue Biegesteifigkeit (z. B. durch CXL) entsteht in der belasteten Lage –
// der Ruhewinkel des Zuwachses ist der aktuelle Winkel (Vernetzungen bilden sich spannungsfrei).
func (m *Model) updateMaterialInPlace() {
	old := append([]float64(nil), m.Md.HK...)
	m.UpdateMaterial()
	x := m.X
	for h, hg := range m.Mesh.Hinges {
		nk := m.Md.HK[h]
		if nk <= old[h]*1.0001 || nk == 0 {
			continue
		}
		th := fem.Dihedral(x[hg.O0], x[hg.O1], x[hg.E0], x[hg.E1])
		m.Md.Theta0[h] = (old[h]*m.Md.Theta0[h] + (nk-old[h])*th) / nk
	}
}
