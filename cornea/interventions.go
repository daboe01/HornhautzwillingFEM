// Copyright © 2026 Prof. Dr. Daniel Böhringer, Klinik für Augenheilkunde, Universitätsklinikum Freiburg.
// Alle Rechte vorbehalten. Nur für Forschung sowie Aus- und Weiterbildung, kein Medizinprodukt.

package cornea

import (
	"fmt"
	"math"

	"hornhautzwilling/fem"
)

// SutureK: Federsteifigkeit einer 10-0-Nylon-Einzelknüpfnaht (N/mm; E ≈ 2 GPa, Ø 20 µm, Schlinge 2 × 2 mm).
var SutureK = 0.6

// HasInterventions: ist mindestens ein Eingriff aktiv?
func (c Config) HasInterventions() bool {
	return c.CXL.Enable || c.Refractive.Enable || c.Incisions.Enable || c.Sutures.Enable || c.Graft.Torsion()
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
// (refraktiver Eingriff, Relaxationsschnitte, Nähte, CXL) und löst neu.
func (m *Model) ApplyInterventions() error {
	c := m.Cfg
	if !c.HasInterventions() {
		return nil
	}
	if c.Graft.Torsion() {
		m.applyGraftTorsion()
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

// applyGraftTorsion: Spender und Wirt sind um φ(θ) gegeneinander versetzt vernäht. Im Nahtstreifen
// (±GraftBiteMm um den Wundrand) bekommt jedes Element eine spannungsfreie Form, in der der Spenderteil
// um φ gegen den Wirt gedreht ist; Spender und Wirt außerhalb bleiben unverändert.
func (m *Model) applyGraftTorsion() {
	g := m.Cfg.Graft
	R := g.DiamMm / 2
	b := GraftBiteMm
	rot := func(v fem.Vec, a float64) fem.Vec {
		c, s := math.Cos(a), math.Sin(a)
		return fem.Vec{c*v[0] - s*v[1], s*v[0] + c*v[1], v[2]}
	}
	sw := func(i int) float64 {
		r := math.Hypot(m.Mesh.XY[i][0], m.Mesh.XY[i][1])
		return math.Max(0, math.Min(1, (R+b-r)/(2*b)))
	}
	n, mx := 0, 0.0
	for t, tr := range m.Mesh.Tris {
		cx, cy := m.Centroid(t)
		if math.Abs(math.Hypot(cx, cy)-R) > b+0.2 {
			continue
		}
		ph := g.GraftSlip(math.Atan2(cy, cx))
		mx = math.Max(mx, math.Abs(ph))
		var p [3]fem.Vec
		for k := 0; k < 3; k++ {
			p[k] = rot(m.Ref[tr[k]], ph*sw(tr[k]))
		}
		el := m.Md.El[t]
		var fg [3]fem.Vec
		sm := (sw(tr[0]) + sw(tr[1]) + sw(tr[2])) / 3
		for f := 0; f < 3; f++ {
			fg[f] = rot(el.FibG[f], ph*sm)
		}
		m.Md.ElemRef(t, p[0], p[1], p[2], fg)
		n++
	}
	m.Events = append(m.Events, fmt.Sprintf("Transplantatlage: Kardinalnähte 2/3/4 um %+.1f°/%+.1f°/%+.1f° versetzt (%.2f/%.2f/%.2f mm am Rand), Verdrehung %+.1f°, max. Versatz %.2f mm (%d Elemente im Nahtstreifen ±%.2f mm)",
		g.Card2Deg, g.Card3Deg, g.Card4Deg, g.Card2Deg*math.Pi/180*R, g.Card3Deg*math.Pi/180*R, g.Card4Deg*math.Pi/180*R, g.TwistDeg, mx*R, n, b))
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
	depth := pr.DepthUm / 1000
	if c.CXL.DepthUm > 0 {
		depth = c.CXL.DepthUm / 1000
	}
	if !pr.EpiOn && m.StromaMin < 400 {
		m.Warn = append(m.Warn, fmt.Sprintf("Dünnstes Stroma %.0f µm < 400 µm: Endothelschutz bei epi-off-CXL nicht gegeben (ggf. hypoosmolares Riboflavin).", m.StromaMin))
		if m.StromaMin < 330 {
			eta *= 0.5
			m.Warn = append(m.Warn, "Stroma < 330 µm: Wirksamkeit halbiert angesetzt (Modellannahme nach Hafezi 2011, Lohmüller 2025).")
		}
	}
	if pr.SwellT2 > 0 {
		// Quellung/Entquellung durch die Riboflavinlösung (ex vivo Schwein ohne Endothelpumpe: obere Schranke).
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
