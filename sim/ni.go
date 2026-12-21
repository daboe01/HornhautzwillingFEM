// Copyright © 2026 Prof. Dr. Daniel Böhringer, Klinik für Augenheilkunde, Universitätsklinikum Freiburg.
// Alle Rechte vorbehalten. Nur für Forschung sowie Aus- und Weiterbildung, kein Medizinprodukt.

package sim

import (
	"math"

	"hornhautzwilling/cornea"
	"hornhautzwilling/fem"
)

// Nanoindentation unter retrokornealem Druck (RCP), viskoelastisch nach Lohmüller et al., Sci Rep 2025:
// Kugel R = 500 µm, Kraftrampe 300 µN/min bis 25 µm Tiefe (Frigelli 2026), 90 s Haltezeit.
// E_HZ aus dem Hertz-Fit der Belastung (10–98 % F_max), C_IT = (h_m − h_i)/h_m.
//
// Zwei parallele Anteile mit je einem Relaxationsglied (Relaxationsmodul E∞·(1 + g·e^(−t/τ))):
//   - lokales Gewebe (Matrix, Flüssigkeitsverschiebung): wie im Flatmount, stark viskos;
//   - Membran: aus der Vorspannung der Schale, E∞ = a·T^b mit der Membrankraft T am Messort.
//
// Die Eindrückung folgt Hertz mit dem Prinzip von Lee und Radok (Faltung der Relaxationsfunktion mit h^(3/2)).
// Kalibriert an Tab. 2 (E_HZ und C_IT bei 10–40 mmHg und Flatmount) mit den Membrankräften des Zwillings
// (75 Jahre, 540 µm): τ_Membran ≈ 91 s liegt im Bereich, den Whitford et al. 2018 für Spender fanden (58–155 s).
// CXL versteift den Membrananteil um (1 + γ·(g − 1)), g = vordere Steifigkeit im Messfeld (Tab. 5: +23,8 kPa).
var (
	NIEflat    = 32.65 // kPa, Flatmount (Lohmüller 2025, Tab. 2; Messwert für das Diagramm)
	NIEflatCIT = 38.16 // %, Flatmount (Messwert)
	NIELoc     = 13.01 // kPa, Gleichgewichtsmodul lokal
	NIgLoc     = 2.232
	NITauLoc   = 14.98 // s
	NIa        = 781.5 // kPa/(N/mm)^b, Gleichgewichtsmodul Membran
	NIb        = 0.5273
	NIgMem     = 1.193
	NITauMem   = 91.2 // s
	NIgamma    = 0.01918
	NIRadiusMm = 0.5
	NIRateNs   = 300e-6 / 60 // N/s
	NIDepthMm  = 0.025
	NIHoldS    = 90.0
	NIStepS    = 0.25
)

// niComp: ein Anteil mit Gleichgewichtsmodul (MPa), Sofortanteil g und Relaxationszeit (s).
type niComp struct{ E, g, tau float64 }

// indentVE simuliert Rampe und Haltephase; Rückgabe E_HZ (kPa), C_IT (%), Rampendauer (s).
func indentVE(comps []niComp) (ehz, cit, tRamp float64) {
	c := 3 / (4 * math.Sqrt(NIRadiusMm))
	n := len(comps)
	q := make([]float64, n)
	var Einf, E0 float64
	for _, k := range comps {
		Einf += k.E
		E0 += k.E * (1 + k.g)
	}
	if E0 <= 0 {
		return 0, 0, 0
	}
	dt := NIStepS
	var u, F, t float64
	var us, Fs []float64
	hold := -1
	for t < 4000 {
		t += dt
		if hold < 0 {
			F += NIRateNs * dt
		}
		visc := 0.0
		for j, k := range comps {
			q[j] *= math.Exp(-dt / k.tau)
			visc += k.E * k.g * q[j]
		}
		du := (c*F - Einf*u - visc) / E0
		u += du
		for j := range q {
			q[j] += du
		}
		us = append(us, u)
		Fs = append(Fs, F)
		if hold < 0 && math.Pow(u, 2.0/3) >= NIDepthMm {
			hold = len(us) - 1
			tRamp = t
		}
		if hold >= 0 && t-tRamp >= NIHoldS {
			break
		}
	}
	if hold < 0 {
		return 0, 0, 0
	}
	Fm := Fs[hold]
	var sxy, sxx float64
	for i := 0; i <= hold; i++ {
		if Fs[i] >= 0.1*Fm && Fs[i] <= 0.98*Fm {
			sxy += us[i] * Fs[i]
			sxx += us[i] * us[i]
		}
	}
	ehz = sxy / sxx / (4.0 / 3 * math.Sqrt(NIRadiusMm)) * 1000
	hi, hm := math.Pow(us[hold], 2.0/3), math.Pow(us[len(us)-1], 2.0/3)
	cit = 100 * (hm - hi) / hm
	return
}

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

// NIAt: Kennwerte bei gegebener Membrankraft T (N/mm) und Steifigkeitsverhältnis g.
func NIAt(T, g, rcp float64) NIResult {
	comps := []niComp{{NIELoc / 1000, NIgLoc, NITauLoc}}
	if T > 0 {
		comps = append(comps, niComp{NIa * math.Pow(T, NIb) * (1 + NIgamma*(g-1)) / 1000, NIgMem, NITauMem})
	}
	e, c, _ := indentVE(comps)
	return NIResult{RCP: rcp, EHZ: e, CIT: c, TensionNmm: T, G: g}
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

// NIFlatmount: Messwerte ohne Vorspannung (Flatmount, Lohmüller 2025, Tab. 2).
func NIFlatmount() NIResult {
	return NIResult{RCP: 0, EHZ: NIEflat, CIT: NIEflatCIT}
}

// NIFlatmountModel: Modellwert ohne Vorspannung (nur lokaler Anteil).
func NIFlatmountModel() NIResult { return NIAt(0, 1, 0) }
