// Copyright © 2026 Prof. Dr. Daniel Böhringer, Klinik für Augenheilkunde, Universitätsklinikum Freiburg.
// Alle Rechte vorbehalten. Nur für Forschung sowie Aus- und Weiterbildung, kein Medizinprodukt.

package sim

import (
	"math"

	"hornhautzwilling/cornea"
	"hornhautzwilling/fem"
)

// Langsames Relaxationsglied der Membran (aus der Nanoindentation, ni.go): bei Inflationsversuchen mit
// Druckrampen von Minuten wirksam (Whitford et al. 2018: Steifigkeit etwa doppelt bei zehnfacher Rate).
// Im Luftstoß ist es „eingefroren“ und steckt in der Kalibrierung des schnellen Glieds.

// InflationApex: Apexhub (µm) bei einer Druckrampe von p0 auf p1 (mmHg) mit rate (mmHg/min), ausgehend vom
// Gleichgewicht bei p0. rate ≤ 0: quasistatisch (Gleichgewicht ohne Viskosität).
func InflationApex(m *cornea.Model, p0, p1, rate float64) float64 {
	mc := m.Clone()
	md := mc.Md
	x := fem.Copy(m.X)
	md.P = p0 * cornea.MMHG
	md.Solve(x, 40, 1e-7)
	z0 := x[0][2]
	if rate <= 0 {
		md.P = p1 * cornea.MMHG
		md.Solve(x, 40, 1e-7)
		return (x[0][2] - z0) * 1000
	}
	md.ViscBeta, md.ViscTau, md.ViscQS = NIgMem, NITauMem, true
	md.ViscInit(x)
	n := int(math.Max(20, math.Ceil((p1-p0)/rate*60/2))) // höchstens 2 s je Stufe
	md.DynDt = (p1 - p0) / rate * 60 / float64(n)
	for k := 1; k <= n; k++ {
		md.P = (p0 + (p1-p0)*float64(k)/float64(n)) * cornea.MMHG
		md.Solve(x, 40, 1e-7)
		md.ViscCommit(x)
	}
	return (x[0][2] - z0) * 1000
}
