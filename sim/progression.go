// Copyright © 2026 Prof. Dr. Daniel Böhringer, Klinik für Augenheilkunde, Universitätsklinikum Freiburg.
// Alle Rechte vorbehalten. Nur für Forschung sowie Aus- und Weiterbildung, kein Medizinprodukt.

package sim

import (
	"math"

	"hornhautzwilling/cornea"
	"hornhautzwilling/fem"
)

// Dehnungsgesteuerte Schwächung (Modellannahme, Rückkopplungshypothese der Ektasie):
// Übersteigt die Faserdehnung eines Elements die des gesunden Gegenstücks um mehr als ProgTol,
// verliert das Kollagen Steifigkeit und Dicke: dD/dt = −ProgRate · D · (ε/ε_ref − 1 − ProgTol)/ProgTol.
// Vernetztes Gewebe ist geschützt (Rate ÷ Quadrat des mittleren CXL-Faktors, Resistenz gegen Kollagenasen).
var (
	ProgTol  = 0.25
	ProgRate = 0.12 // 1/Jahr
	ProgStep = 0.5  // Jahre
)

// ProgPoint: Zustand zu einem Zeitpunkt.
type ProgPoint struct {
	Year     float64 `json:"year"`
	Kmax     float64 `json:"kmax"`
	ZM3      float64 `json:"zm3"`
	Thinnest float64 `json:"thinnest"`
	Cyl      float64 `json:"cyl"`
}

// HealthyRef: Faserdehnung des gesunden Gegenstücks (gleiches Gitter, ohne Konus und Eingriffe).
func HealthyRef(cfg cornea.Config) ([]float64, error) {
	c := cfg
	c.Keratoconus.Enable = false
	c.Graft.HostKC = false
	c.Graft.Enable = false
	c.CXL.Enable, c.Refractive.Enable, c.Incisions.Enable, c.Sutures.Enable = false, false, false, false
	h, err := cornea.Build(c)
	if err != nil {
		return nil, err
	}
	f, _ := h.Md.Strains(h.X)
	return f, nil
}

// Progress rechnet den Verlauf; m wird verändert (vorher klonen).
func Progress(m *cornea.Model, ref []float64, years float64) []ProgPoint {
	var out []ProgPoint
	rec := func(y float64) {
		T := Topography(m, m.X)
		out = append(out, ProgPoint{Year: y, Kmax: T.Kmax, ZM3: T.ZM3, Thinnest: T.Thinnest, Cyl: T.Cyl})
	}
	rec(0)
	n := int(math.Round(years / ProgStep))
	for k := 1; k <= n; k++ {
		fib, _ := m.Md.Strains(m.X)
		for t := range m.Mesh.Tris {
			cx, cy := m.Centroid(t)
			if math.Hypot(cx, cy) > 5 || ref[t] <= 0 {
				continue
			}
			ex := fib[t]/ref[t] - 1 - ProgTol
			if ex <= 0 {
				continue
			}
			cxl := 0.0
			for _, l := range m.Lay[t] {
				cxl += l.Cxl
			}
			cxl /= float64(len(m.Lay[t]))
			m.Dmg[t] *= math.Exp(-ProgRate * ProgStep * ex / ProgTol / (cxl * cxl))
			if m.Dmg[t] < 0.15 {
				m.Dmg[t] = 0.15
			}
		}
		m.UpdateMaterial()
		x := fem.Copy(m.X)
		if _, res := m.Md.Solve(x, 60, 1e-6); res < 1e-3 {
			m.X = x
		} else {
			break
		}
		if k%int(math.Max(1, math.Round(1/ProgStep))) == 0 || k == n {
			rec(float64(k) * ProgStep)
		}
	}
	return out
}
