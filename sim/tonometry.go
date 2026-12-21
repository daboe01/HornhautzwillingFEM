// Copyright © 2026 Prof. Dr. Daniel Böhringer, Klinik für Augenheilkunde, Universitätsklinikum Freiburg.
// Alle Rechte vorbehalten. Nur für Forschung sowie Aus- und Weiterbildung, kein Medizinprodukt.

package sim

import (
	"math"

	"hornhautzwilling/cornea"
	"hornhautzwilling/fem"
)

// GATTearN: Anziehung des Tränenmeniskus (N). Kalibriert so, dass ein 40-jähriges Auge mit
// 520 µm zentraler Dicke bei 15 mmHg genau 15 mmHg misst (Goldmanns Annahme; Kalibriertest).
var GATTearN = 0.00884

// Ödem in der Applanation: Das gequollene Stroma (und ein ödematöses Epithel) gibt unter der Platte in der Dicke
// nach (Winkler-Bettung zwischen Platte und tragender Schale). Die Hornhaut muss sich dann weniger abflachen, bis
// 3,06 mm Kontakt erreicht sind; die verbleibende Krümmung trägt einen Teil des Drucks über die Membrankraft
// (∝ IOP), die Platte misst zu wenig – um so mehr, je höher der Druck. Das gesunde Stroma gilt als starr
// (in der Kalibrierung enthalten). Nachgiebigkeit in mm/MPa (= µm/kPa), Modellannahmen, siehe Handbuch.
// Die Nachgiebigkeit sättigt mit der Quellung (der Quelldruck des Stromas fällt mit der Hydratation steil ab):
// c = cmax · (1 − exp(−(s − 1)/λ)); abgestimmt an Neuburger et al. 2013 (Spenderhornhäute, 616 µm) und
// Kontadakis et al. 2020 (Schweineaugen, ≈ 915 µm).
var (
	GATComplMax = 11.8 // mm/MPa
	GATComplLam = 0.4
	GATComplEpi = 3.0 // Epithelödem
)

// GATCompliance: Nachgiebigkeit des Gewebes zwischen Platte und tragender Membran (mm/MPa).
func GATCompliance(m *cornea.Model) float64 {
	ed := m.Cfg.Edema
	if !ed.Enable {
		return 0
	}
	c := GATComplMax * (1 - math.Exp(-(ed.Swell()-1)/GATComplLam))
	if ed.Epithelial {
		c += GATComplEpi
	}
	return c
}

// GATManometric: Druck während der Messung festgehalten (künstliche Vorderkammer am Infusionssystem,
// Neuburger et al. 2013) statt Druckanstieg nach Friedenwald.
var GATManometric = false

// GATResult: virtuelle Goldmann-Applanation.
type GATResult struct {
	IOP      float64 // abgelesener Druck (mmHg)
	ForceMN  float64 // Plattenkraft (mN)
	IOPRise  float64 // Druckanstieg durch Volumenverdrängung (mmHg)
	DepthUm  float64 // Eindrücktiefe (µm)
	RadiusMm float64
}

// GATTearUm: Spalt, den der fluoreszeingefärbte Tränenfilm noch füllt – bis dorthin gilt die
// Hornhaut im Tonometerkopf als applaniert (Modellannahme, Größenordnung Tränenfilmdicke).
var GATTearUm = 5.0

// contactRadius: mittlerer Radius, bis zu dem der Spalt zur Platte kleiner als der Tränenfilm ist.
func contactRadius(m *cornea.Model, x []fem.Vec, off []float64, zp float64) float64 {
	mesh := m.Mesh
	tol := GATTearUm / 1000
	sum := 0.0
	for j := 0; j < mesh.NM; j++ {
		gap := func(i int) float64 {
			n := mesh.Node(i, j)
			return math.Max(0, zp-(x[n][2]+off[n]))
		}
		rc := 0.0
		for i := 1; i < mesh.NR; i++ {
			gi := gap(i)
			if gi > tol {
				gp := gap(i - 1)
				rc = mesh.R[i-1] + (mesh.R[i]-mesh.R[i-1])*(tol-gp)/math.Max(gi-gp, 1e-12)
				break
			}
		}
		sum += rc
	}
	return sum / float64(mesh.NM)
}

// GAT simuliert die Goldmann-Applanation (Ø 3,06 mm) am Gleichgewichtszustand x0.
func GAT(m *cornea.Model, x0 []fem.Vec) GATResult {
	mc := m.Clone()
	md := mc.Md
	iop := m.Cfg.Eye.IOPMmHg
	md.P = iop * cornea.MMHG
	md.Fried = !GATManometric
	md.Pref = md.P
	md.Vref = md.Volume(x0)
	ant := m.Anterior(x0)
	off := make([]float64, len(ant))
	for i := range ant {
		off[i] = ant[i][2] - x0[i][2]
	}
	apexZ := ant[0][2]
	md.Plate = &fem.Plate{Z: apexZ, Kpen: 1000, AntOff: off}
	if c := GATCompliance(m); c > 0 {
		// nachgiebiges Gewebe vor der tragenden Membran (Winkler-Bettung): k = Knotenfläche / Nachgiebigkeit
		area := make([]float64, len(x0))
		for t, tr := range m.Mesh.Tris {
			for _, n := range tr {
				area[n] += md.El[t].A0 / 3
			}
		}
		md.Plate.KN = make([]float64, len(x0))
		for i := range area {
			md.Plate.KN[i] = math.Min(1000, area[i]/c)
		}
	}
	x := fem.Copy(x0)
	const rT = 1.53
	solveAt := func(xx []fem.Vec, d float64) (float64, float64) {
		md.Plate.Z = apexZ - d
		md.Solve(xx, 40, 1e-5)
		return contactRadius(mc, xx, off, md.Plate.Z), md.PlateForce
	}
	// Sekantenverfahren auf r(d) (fast linear), jeweils warm aus der letzten Lage
	d0, d1 := 0.15, 0.25
	r0, F0 := solveAt(x, d0)
	r1, F1 := solveAt(x, d1)
	for k := 0; k < 8 && math.Abs(r1-rT) > 0.005; k++ {
		if math.Abs(r1-r0) < 1e-6 {
			break
		}
		d2 := d1 + (rT-r1)*(d1-d0)/(r1-r0)
		d2 = math.Max(0.02, math.Min(0.8, d2))
		r2, F2 := solveAt(x, d2)
		d0, r0, F0 = d1, r1, F1
		d1, r1, F1 = d2, r2, F2
	}
	// linear auf r = 1,53 mm interpolieren
	F := F1
	if math.Abs(r1-r0) > 1e-6 {
		F = F1 + (rT-r1)*(F1-F0)/(r1-r0)
	}
	lo, hi := d1, d1
	A := math.Pi * rT * rT
	res := GATResult{ForceMN: F * 1000, DepthUm: 0.5 * (lo + hi) * 1000, RadiusMm: r1}
	res.IOP = (F - GATTearN) / A / cornea.MMHG
	res.IOPRise = md.Pressure(x)/cornea.MMHG - iop
	return res
}
