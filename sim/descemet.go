// Copyright © 2026 Prof. Dr. Daniel Böhringer, Klinik für Augenheilkunde, Universitätsklinikum Freiburg.
// Alle Rechte vorbehalten. Nur für Forschung sowie Aus- und Weiterbildung, kein Medizinprodukt.

package sim

import (
	"math"

	"hornhautzwilling/cornea"
	"hornhautzwilling/fem"
)

// Descemet-Falten. Quillt das Stroma, behalten die Lamellen ihre Länge in der Fläche; die Vorderfläche bleibt,
// die Hinterfläche rückt nach innen und wird kleiner. Die Descemet-Membran (DM) darauf wird gestaucht und
// knickt wie ein dünner Film auf nachgiebiger Unterlage, sobald die Stauchung die kritische Dehnung
//
//	ε_c = ¼ · (3 E_s / E_DM)^(2/3)
//
// überschreitet; Faltenabstand λ = 2π h (E_DM / 3E_s)^(1/3) (Allen 1969; Cerda & Mahadevan 2003).
// DM: Steifigkeit 2,57 MPa bei 10 % Dehnung, Dicke 10,2 µm (Danielsen 2004, Spender 58–96 Jahre).
// Unterlage: Steifigkeit des gequollenen Stromas in der Dicke aus dem Ödem-Modell (E_s = Stromadicke /
// Nachgiebigkeit). Bezug: DM spannungsfrei in der gesunden Hornhaut bei DMRefMmHg (Modellannahme).
var (
	DMEMPa     = 2.57
	DMThickUm  = 10.2
	DMEsMaxMPa = 1.0 // Obergrenze für das kaum gequollene Stroma (Modellannahme)
	DMRefMmHg  = 15.0
	DMRadiusMm = 4.0 // Auswertezone
	DMApexMm   = 0.5 // Scheitel ausgenommen: Am Pol des Gitters sind die Dreiecke spitz und überzeichnen die Stauchung um etwa die Hälfte
)

// DMResult: Descemet-Stauchung und Falten.
type DMResult struct {
	Compr      []float64 // Stauchung je Dreieck (%, positiv = gestaucht)
	Fold       []bool
	MaxCompr   float64 // % (Auswertezone ohne Scheitel)
	CritPct    float64 // kritische Stauchung (%)
	FoldFrac   float64 // Flächenanteil mit Falten in der Auswertezone
	WaveUm     float64 // Faltenabstand
	AreaRatio  float64 // Fläche der Hinterfläche gegenüber dem Bezug (Auswertezone ohne Scheitel)
	RadialFrac float64 // Anteil der Falten, die radial verlaufen (Stauchung zirkulär)
}

// DescemetFolds rechnet die Stauchung der Hinterfläche gegenüber dem gesunden Bezugszustand.
func DescemetFolds(m *cornea.Model, x []fem.Vec) (*DMResult, error) {
	bc := m.Cfg.Base()
	bc.Eye.IOPMmHg = DMRefMmHg
	bc.Measure = cornea.Measure{}
	ref, err := cornea.Build(bc)
	if err != nil {
		return nil, err
	}
	cur := x
	if m.Cfg.Edema.OrganCult {
		mc := m.Clone()
		mc.Md.P = 0
		cur = fem.Copy(x)
		mc.Md.Solve(cur, 60, 1e-7)
	}
	pr, pc := ref.Posterior(ref.X), m.Posterior(cur)

	// Unterlage und kritische Stauchung
	st := math.Max(m.Cfg.Eye.CCTUm-m.Cfg.Eye.EpiUm, 100) / 1000
	es := DMEsMaxMPa
	if c := GATCompliance(m); c > 0 {
		es = math.Min(es, st/c)
	}
	r := &DMResult{}
	q := 3 * es / DMEMPa
	r.CritPct = 100 * 0.25 * math.Pow(q, 2.0/3)
	r.WaveUm = 2 * math.Pi * DMThickUm * math.Pow(1/q, 1.0/3)

	nt := len(m.Mesh.Tris)
	r.Compr = make([]float64, nt)
	r.Fold = make([]bool, nt)
	var aAll, aFold, aRad, aCur float64
	for t, tr := range m.Mesh.Tris {
		e := func(p []fem.Vec) (fem.Vec, fem.Vec) { return fem.Sub(p[tr[1]], p[tr[0]]), fem.Sub(p[tr[2]], p[tr[0]]) }
		r1, r2 := e(pr)
		c1, c2 := e(pc)
		// Metriken im Bezug (G) und aktuell (H); Hauptstreckungen² = Eigenwerte von G⁻¹H
		g11, g12, g22 := fem.Dot(r1, r1), fem.Dot(r1, r2), fem.Dot(r2, r2)
		h11, h12, h22 := fem.Dot(c1, c1), fem.Dot(c1, c2), fem.Dot(c2, c2)
		det := g11*g22 - g12*g12
		if det <= 0 {
			continue
		}
		a11 := (g22*h11 - g12*h12) / det
		a12 := (g22*h12 - g12*h22) / det
		a21 := (-g12*h11 + g11*h12) / det
		a22 := (-g12*h12 + g11*h22) / det
		tr2, dt := a11+a22, a11*a22-a12*a21
		disc := math.Sqrt(math.Max(tr2*tr2/4-dt, 0))
		lmin := math.Sqrt(math.Max(tr2/2-disc, 0))
		comp := 100 * (1 - lmin)
		r.Compr[t] = comp
		cx, cy := m.Centroid(t)
		if rc := math.Hypot(cx, cy); rc > DMRadiusMm || rc < DMApexMm {
			continue
		}
		area := 0.5 * math.Sqrt(det)
		aAll += area
		aCur += 0.5 * math.Sqrt(math.Max(h11*h22-h12*h12, 0))
		if comp > r.MaxCompr {
			r.MaxCompr = comp
		}
		if comp > r.CritPct {
			r.Fold[t] = true
			aFold += area
			// Richtung der stärksten Stauchung (Eigenvektor zu λmin² in Bezugskoordinaten r1, r2)
			ev := tr2/2 - disc
			u, v := a12, ev-a11
			if math.Abs(u)+math.Abs(v) < 1e-12 {
				u, v = ev-a22, a21
			}
			d := fem.Add(fem.Scale(r1, u), fem.Scale(r2, v))
			rho := math.Hypot(cx, cy)
			if rho > 0.3 {
				// zirkuläre Stauchung → Falten verlaufen radial
				ct := math.Abs((-cy*d[0] + cx*d[1]) / (rho * math.Hypot(d[0], d[1])))
				if ct > math.Sqrt(0.5) {
					aRad += area
				}
			}
		}
	}
	if aAll > 0 {
		r.FoldFrac = aFold / aAll
		r.AreaRatio = aCur / aAll
	}
	if aFold > 0 {
		r.RadialFrac = aRad / aFold
	}
	return r, nil
}
