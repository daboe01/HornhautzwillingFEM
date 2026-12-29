// Copyright © 2026 Prof. Dr. Daniel Böhringer, Klinik für Augenheilkunde, Universitätsklinikum Freiburg.
// Alle Rechte vorbehalten. Nur für Forschung sowie Aus- und Weiterbildung, kein Medizinprodukt.

package cornea

import "math"

// Anpassung der Zwillingsgeometrie an gemessene Karten (Pentacam). Der Zwilling beschreibt die Hornhaut mit wenigen
// Größen: torische Grundform mit Asphärizität, dazu ein gaußförmiger Konus mit Ausdünnung. Diese Größen werden an die
// Karten angepasst, nicht die Karten Punkt für Punkt übernommen. Der Restfehler sagt, wie gut das beim Auge passt.

// Field: Karte über dem Ort (mm; x nach rechts im Bild, y nach oben), Werte in µm.
type Field func(x, y float64) float64

// MapFit: Ergebnis der Anpassung.
type MapFit struct {
	KmaxD      float64 `json:"kmaxD"`      // tangentialer Kmax der angepassten Fläche (dpt)
	ConeUm     float64 `json:"coneUm"`     // Höhe des angepassten Konus (µm)
	RestUm     float64 `json:"restUm"`     // Restfehler der Vorderfläche (µm, quadratisches Mittel)
	RestDicke  float64 `json:"restDicke"`  // Restfehler der Dicke (µm)
	Cone       bool    `json:"cone"`       // Konusform im Modell benutzt (keine Diagnose)
	ThinnestUm float64 `json:"thinnestUm"` // dünnste Stelle, wie übergeben (µm mit Epithel)
}

const (
	fitRad  = 3.5 // mm, ausgewerteter Umkreis
	fitStep = 0.25
	// Konusform erst ab dieser Höhe: kleinere Vorwölbungen beschreibt die Grundform ebenso gut
	fitConeUm = 6.0
)

type fitPoint struct{ x, y, z, t float64 } // mm

// FitMaps passt Grundform und Konus an Höhenkarte (µm gegen die Bezugskugel bfs, + = nach vorn) und Dickenkarte an.
// thinnest: gemessene dünnste Stelle (µm mit Epithel) bei (tx, ty). Rückgabe ist cfg mit angepasstem Auge und Konus.
func FitMaps(cfg Config, height Field, bfs float64, thick Field, thinnest, tx, ty float64) (Config, MapFit) {
	var P []fitPoint
	for x := -fitRad; x <= fitRad; x += fitStep {
		for y := -fitRad; y <= fitRad; y += fitStep {
			if r2 := x*x + y*y; r2 <= fitRad*fitRad {
				P = append(P, fitPoint{x, y, height(x, y)/1000 - (bfs - math.Sqrt(bfs*bfs-r2)), thick(x, y) / 1000})
			}
		}
	}
	// p: K, Zylinder cos2/sin2, Q, Konushöhe (10 µm), Konusort x und y, Breite, dann Höhe und Kippung der Karte
	geo := func(p []float64) *geometry {
		e := cfg.Eye
		e.KMeanD, e.CylD, e.Q = p[0], math.Hypot(p[1], p[2]), p[3]
		e.CylAxisDeg = math.Atan2(p[2], p[1]) * 90 / math.Pi
		return &geometry{c: &Config{Eye: e}, ampKC: p[4] / 100, coneX: p[5], coneY: p[6], w: clamp(p[7], 0.5, 3)}
	}
	// schwache Vorannahmen, weil sich Q, Breite und Höhe des Konus teilweise vertreten können
	prior := func(p []float64, x0, y0 float64) []float64 {
		return []float64{(p[3] + 0.2) / 0.3, (p[7] - 1.3) / 0.6, (p[5] - x0) / 1.5, (p[6] - y0) / 1.5}
	}
	residual := func(p []float64) []float64 {
		g := geo(p)
		r := make([]float64, 0, len(P)+4)
		for _, q := range P {
			z := -g.sag(q.x, q.y) + g.ampKC*g.cone(q.x, q.y) + (p[8]+p[9]*q.x+p[10]*q.y)/100
			r = append(r, (q.z-z)*1000) // µm
		}
		return append(r, prior(p, tx, ty)...)
	}
	k0 := 337.5 / bfs
	fit := func(cone bool) ([]float64, float64) {
		p := []float64{k0, 0.3, 0.3, -0.2, 0, tx, ty, 1.3, 0, 0, 0}
		free := []int{0, 1, 2, 3, 8, 9, 10}
		if cone {
			p[4] = 2
			free = append(free, 4, 5, 6, 7)
		}
		p = levenberg(residual, p, free)
		s := 0.0
		for _, v := range residual(p)[:len(P)] {
			s += v * v
		}
		return p, math.Sqrt(s / float64(len(P)))
	}
	p, rest := fit(false)
	mf := MapFit{RestUm: rest, ThinnestUm: thinnest}
	if q, r := fit(true); q[4]*10 >= fitConeUm && r < 0.8*rest && math.Hypot(q[5], q[6]) < fitRad {
		p, mf.RestUm, mf.Cone, mf.ConeUm = q, r, true, q[4]*10
	}
	g := geo(p)
	out := cfg
	out.Eye.KMeanD, out.Eye.CylD, out.Eye.Q = g.c.Eye.KMeanD, g.c.Eye.CylD, g.c.Eye.Q
	out.Eye.CylAxisDeg = math.Mod(g.c.Eye.CylAxisDeg+180, 180)
	mf.KmaxD = g.tangentialKmax()

	// Dicke: Mitte, Zunahme zum Limbus und Ausdünnung am Konus (linear)
	RL := cfg.Eye.LimbusMm / 2
	n := 2
	if mf.Cone {
		n = 3
	}
	row := func(q fitPoint) []float64 {
		return []float64{1, (q.x*q.x + q.y*q.y) / (RL * RL), -math.Exp(-((q.x-g.coneX)*(q.x-g.coneX) + (q.y-g.coneY)*(q.y-g.coneY)) / (2 * 1.2 * 1.2 * g.w * g.w))}[:n]
	}
	A, b := make([][]float64, n), make([]float64, n)
	for i := range A {
		A[i] = make([]float64, n)
		A[i][i] = 1e-9
	}
	for _, q := range P {
		r := row(q)
		for i := range r {
			b[i] += r[i] * q.t
			for j := range r {
				A[i][j] += r[i] * r[j]
			}
		}
	}
	c := gauss(A, b)
	s := 0.0
	for _, q := range P {
		d := q.t
		for i, v := range row(q) {
			d -= c[i] * v
		}
		s += d * d * 1e6
	}
	mf.RestDicke = math.Sqrt(s / float64(len(P)))
	out.Eye.CCTUm, out.Eye.PeriphUm = c[0]*1000, math.Max(c[1]*1000, 0)
	out.Keratoconus.Enable = mf.Cone
	if mf.Cone {
		k := &out.Keratoconus
		k.XMm, k.YMm, k.WidthMm = g.coneX, g.coneY, g.w
		k.KmaxD, k.ThinnestUm = mf.KmaxD, thinnest
		k.Stage = stageFor(mf.KmaxD)
	} else {
		out.Eye.CCTUm = thinnest // ohne Konus hat das Modell seine dünnste Stelle in der Mitte
	}
	return out, mf
}

// stageFor: Stadium, dessen Kmax dem gemessenen entspricht (Umkehrung der Kopplung in deriveDiseases); es setzt nur noch
// die nicht gemessene Schwächung α.
func stageFor(kmax float64) float64 {
	lo, hi := 1.0, 4.0
	for i := 0; i < 40; i++ {
		s := (lo + hi) / 2
		if 46+3.6*(s-1)+0.6*(s-1)*(s-1) < kmax {
			lo = s
		} else {
			hi = s
		}
	}
	return (lo + hi) / 2
}

// Surface: Vorderflächenhöhe gegen eine Kugel mit Radius bfs (µm, + = nach vorn) und Dicke (µm) der Zielgeometrie.
func Surface(cfg Config, bfs float64) (height, thick Field) {
	deriveDiseases(&cfg, &[]string{})
	g := newGeometry(&cfg, nil)
	return func(x, y float64) float64 {
			return 1000 * (g.antZ(x, y) + bfs - math.Sqrt(math.Max(bfs*bfs-x*x-y*y, 0)))
		}, func(x, y float64) float64 {
			return 1000 * g.thick(x, y)
		}
}

// levenberg: kleinste Quadrate mit Dämpfung; nur die Größen in free werden verändert.
func levenberg(f func([]float64) []float64, p []float64, free []int) []float64 {
	sum := func(r []float64) (s float64) {
		for _, v := range r {
			s += v * v
		}
		return
	}
	n, mu := len(free), 1e-3
	r := f(p)
	s := sum(r)
	for it := 0; it < 80; it++ {
		J := make([][]float64, n)
		for i, k := range free {
			q := append([]float64(nil), p...)
			const h = 1e-4
			q[k] += h
			J[i] = f(q)
			for j := range r {
				J[i][j] = (J[i][j] - r[j]) / h
			}
		}
		better := false
		for try := 0; try < 12; try++ {
			A, b := make([][]float64, n), make([]float64, n)
			for i := range A {
				A[i] = make([]float64, n)
				for k := range A {
					for j := range r {
						A[i][k] += J[i][j] * J[k][j]
					}
				}
				A[i][i] = A[i][i]*(1+mu) + 1e-9
				for j := range r {
					b[i] -= J[i][j] * r[j]
				}
			}
			d := gauss(A, b)
			q := append([]float64(nil), p...)
			for i, k := range free {
				q[k] += d[i]
			}
			rq := f(q)
			if sq := sum(rq); sq < s {
				better = s-sq > 1e-7*s
				p, r, s = q, rq, sq
				mu = math.Max(mu/5, 1e-9)
				break
			}
			mu *= 4
		}
		if !better {
			break
		}
	}
	return p
}

// gauss löst A x = b mit Zeilentausch; A und b werden überschrieben.
func gauss(A [][]float64, b []float64) []float64 {
	n := len(b)
	for i := 0; i < n; i++ {
		m := i
		for k := i + 1; k < n; k++ {
			if math.Abs(A[k][i]) > math.Abs(A[m][i]) {
				m = k
			}
		}
		A[i], A[m], b[i], b[m] = A[m], A[i], b[m], b[i]
		if A[i][i] == 0 {
			A[i][i] = 1e-12
		}
		for k := i + 1; k < n; k++ {
			f := A[k][i] / A[i][i]
			for j := i; j < n; j++ {
				A[k][j] -= f * A[i][j]
			}
			b[k] -= f * b[i]
		}
	}
	x := make([]float64, n)
	for i := n - 1; i >= 0; i-- {
		x[i] = b[i]
		for j := i + 1; j < n; j++ {
			x[i] -= A[i][j] * x[j]
		}
		x[i] /= A[i][i]
	}
	return x
}
