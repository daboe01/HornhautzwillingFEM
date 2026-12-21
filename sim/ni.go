// Copyright © 2026 Prof. Dr. Daniel Böhringer, Klinik für Augenheilkunde, Universitätsklinikum Freiburg.
// Alle Rechte vorbehalten. Nur für Forschung sowie Aus- und Weiterbildung, kein Medizinprodukt.

package sim

import (
	"math"

	"hornhautzwilling/cornea"
	"hornhautzwilling/fem"
)

// Nanoindentation unter retrokornealem Druck (RCP) – Surrogatmodell, kalibriert an
// Lohmüller et al., Sci Rep 2025 (Tab. 2: E_HZ und C_IT über RCP, Flatmount; Tab. 5: Dresden-CXL).
// E_HZ = (E_flat + a·T^b) · (1 + γ·(g − 1)); T = Membrankraft der Schale am Messort (N/mm),
// g = Steifigkeitsverhältnis des vorderen Stromas (120 µm) gegenüber gesundem Gewebe.
// C_IT = C0 · (T/T20)^β · (1 − δ·(g − 1)/(gD − 1)).
var (
	NIEflat    = 32.65  // kPa, Flatmount (Lohmüller 2025, Tab. 2)
	NIa        = 1135.0 // kPa/(N/mm)^b
	NIb        = 0.502
	NIgamma    = 0.0156
	NIC0       = 14.9 // %, bei 20 mmHg (Tab. 2)
	NIT20      = 0.00982
	NIbeta     = -0.158
	NIdelta    = 0.11  // relative Abnahme von C_IT nach Dresden-CXL (1,75/15,82, Tab. 5)
	NIgD       = 12.82 // g des Dresden-CXL im Messfeld (Kalibrierung)
	NIEflatCIT = 38.16
)

// NIResult: virtuelle Nanoindentation.
type NIResult struct {
	RCP        float64 `json:"rcp"`
	EHZ        float64 `json:"ehz"`
	CIT        float64 `json:"cit"`
	TensionNmm float64 `json:"tension"`
	G          float64 `json:"g"`
}

// apexTension: mittlere Membrankraft im zentralen Messfeld (r < 0,7 mm um (x, y)).
func apexTension(m *cornea.Model, x []fem.Vec, cx, cy float64) float64 {
	T := m.Md.Tension(x)
	s, n := 0.0, 0.0
	for t := range m.Mesh.Tris {
		ex, ey := m.Centroid(t)
		if math.Hypot(ex-cx, ey-cy) < 0.7 {
			s += T[t]
			n++
		}
	}
	return s / math.Max(n, 1)
}

// NIAt: Kennwerte bei gegebener Membrankraft T und Steifigkeitsverhältnis g.
func NIAt(T, g, rcp float64) NIResult {
	e := (NIEflat + NIa*math.Pow(math.Max(T, 0), NIb)) * (1 + NIgamma*(g-1))
	cit := NIC0 * math.Pow(math.Max(T, 1e-6)/NIT20, NIbeta) * (1 - NIdelta*(g-1)/(NIgD-1))
	return NIResult{RCP: rcp, EHZ: e, CIT: cit, TensionNmm: T, G: g}
}

// NanoIndent: virtuelle Messung am Modell (Zentrum bzw. Konus) beim Druck rcp (mmHg).
func NanoIndent(m *cornea.Model, x0 []fem.Vec, rcp, cx, cy float64) NIResult {
	x := x0
	if math.Abs(rcp-m.Cfg.Eye.IOPMmHg) > 1e-6 {
		mc := m.Clone()
		mc.Md.P = rcp * cornea.MMHG
		x = fem.Copy(x0)
		mc.Md.Solve(x, 40, 1e-6)
	}
	T := apexTension(m, x, cx, cy)
	g := m.AnteriorStiffRatio(cx, cy, 0.7)
	return NIAt(T, g, rcp)
}

// NIFlatmount: Messung ohne Vorspannung (Flatmount, Lohmüller 2025).
func NIFlatmount() NIResult {
	return NIResult{RCP: 0, EHZ: NIEflat, CIT: NIEflatCIT}
}
