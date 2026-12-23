// Copyright © 2026 Prof. Dr. Daniel Böhringer, Klinik für Augenheilkunde, Universitätsklinikum Freiburg.
// Alle Rechte vorbehalten. Nur für Forschung sowie Aus- und Weiterbildung, kein Medizinprodukt.

package sim

import (
	"fmt"
	"math"
	"runtime"
	"strings"
	"sync"
	"time"

	"hornhautzwilling/cornea"
	"hornhautzwilling/fem"
)

// SeriesVals: Messwerte eines Zustands bei einem Druck (NaN = nicht gemessen).
type SeriesVals struct {
	GAT, NCT, BIOP     float64
	A1T, DA, SPA1, HCR float64
	ApexUm             float64 // Apexlage gegenüber dem ersten Druck der Reihe (µm, + = nach vorn)
	Kmax, ZM3, CCT     float64
	Ks, Kf, Cyl, Axis  float64 // Sim-K (3-mm-Zone), Astigmatismus
	apexZ              float64
}

// SeriesPoint: ein Druck der Reihe, vorher und (falls Eingriffe aktiv) nachher.
type SeriesPoint struct {
	IOP  float64     `json:"iop"`
	Pre  SeriesVals  `json:"pre"`
	Post *SeriesVals `json:"post,omitempty"`
}

// SeriesResult: Messreihe mit Diagrammen und CSV.
type SeriesResult struct {
	Points    []SeriesPoint `json:"-"` // enthält NaN (nicht gemessen) – Oberfläche nutzt SVG und CSV
	NPoints   int           `json:"nPoints"`
	SVG       string        `json:"svg"`
	CSV       string        `json:"csv"`
	Notes     []string      `json:"notes"`
	Warnings  []string      `json:"warnings"`
	ElapsedMs int64         `json:"elapsedMs"`
}

func nan() float64 { return math.NaN() }

func seriesMeasure(m *cornea.Model, x []fem.Vec, mea cornea.Measure) SeriesVals {
	T := Topography(m, x)
	v := SeriesVals{GAT: nan(), NCT: nan(), BIOP: nan(), A1T: nan(), DA: nan(), SPA1: nan(), HCR: nan(),
		Kmax: T.Kmax, ZM3: T.ZM3, CCT: T.CCT, Ks: T.Ks, Kf: T.Kf, Cyl: T.Cyl, Axis: T.Axis, apexZ: T.ApexZ}
	var wg sync.WaitGroup
	if mea.GAT {
		wg.Add(1)
		go func() { defer wg.Done(); v.GAT = GAT(m, x).IOP }()
	}
	var cv *CorvisResult
	if mea.Corvis {
		wg.Add(1)
		go func() { defer wg.Done(); cv = Corvis(m, x) }()
	}
	wg.Wait()
	if cv != nil && cv.Ok && cv.A1T > 0 {
		v.NCT, v.BIOP, v.A1T, v.DA, v.SPA1, v.HCR = cv.IOPnct, cv.BIOP, cv.A1T, cv.DAmax, cv.SPA1, cv.HCR
	}
	return v
}

// atPressure liefert ein Modell im Gleichgewicht beim Druck p, dessen Geometrie beim
// Ausgangsdruck festgelegt wurde (gleiches Auge, nur der Druck ändert sich).
func atPressure(m *cornea.Model, p float64) (*cornea.Model, error) {
	mc := m.Clone()
	mc.Cfg.Eye.IOPMmHg = p
	mc.Md.P = p * cornea.MMHG
	x := fem.Copy(m.X)
	if _, res := mc.Md.Solve(x, 60, 1e-6); res > 1e-3 {
		return nil, fmt.Errorf("kein Gleichgewicht bei %.1f mmHg", p)
	}
	mc.X = x
	return mc, nil
}

// Series rechnet die Messreihe über den wahren Augeninnendruck.
func Series(cfg cornea.Config) (*SeriesResult, error) {
	t0 := time.Now()
	s := cfg.Series
	if s.StepMmHg <= 0 {
		s.StepMmHg = 5
	}
	if s.ToMmHg < s.FromMmHg {
		s.FromMmHg, s.ToMmHg = s.ToMmHg, s.FromMmHg
	}
	var ps []float64
	for p := s.FromMmHg; p <= s.ToMmHg+1e-9 && len(ps) < 25; p += s.StepMmHg {
		ps = append(ps, math.Round(p*100)/100)
	}
	if len(ps) == 0 || ps[0] < 3 || ps[len(ps)-1] > 60 {
		return nil, fmt.Errorf("Druckbereich 3–60 mmHg")
	}
	res := &SeriesResult{Points: make([]SeriesPoint, len(ps))}
	post := cfg.HasInterventions()
	load := s.Mode == "load"

	var base, basePost *cornea.Model
	if load {
		var err error
		base, err = cornea.Build(cfg)
		if err != nil {
			return nil, err
		}
		if post {
			basePost = base.Clone()
			if err := basePost.ApplyInterventions(); err != nil {
				return nil, err
			}
		}
		res.Notes = append(res.Notes, fmt.Sprintf("Geometrie beim Ausgangsdruck %s mmHg festgelegt; je Stufe ändert sich nur der Druck (wie Inflation oder Druckanstieg am selben Auge).", f1(cfg.Eye.IOPMmHg)))
	} else {
		res.Notes = append(res.Notes, "Je Druckstufe wird das Auge neu angesetzt: die eingegebene Topographie und Dicke gelten beim jeweiligen Druck (verschiedene Augen gleicher Form).")
	}

	errs := make([]error, len(ps))
	sem := make(chan struct{}, max(1, runtime.NumCPU()/2))
	var wg sync.WaitGroup
	for k, p := range ps {
		wg.Add(1)
		go func(k int, p float64) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			var m, mp *cornea.Model
			var err error
			if load {
				if m, err = atPressure(base, p); err == nil && post {
					mp, err = atPressure(basePost, p)
				}
			} else {
				c := cfg
				c.Eye.IOPMmHg = p
				if m, err = cornea.Build(c); err == nil && post {
					mp = m.Clone()
					err = mp.ApplyInterventions()
				}
			}
			if err != nil {
				errs[k] = err
				return
			}
			pt := SeriesPoint{IOP: p, Pre: seriesMeasure(m, m.X, cfg.Measure)}
			if mp != nil {
				v := seriesMeasure(mp, mp.X, cfg.Measure)
				pt.Post = &v
			}
			res.Points[k] = pt
		}(k, p)
	}
	wg.Wait()
	for _, e := range errs {
		if e != nil {
			return nil, e
		}
	}
	// Apexlage relativ zur ersten Stufe (vorher)
	z0 := res.Points[0].Pre.apexZ
	for k := range res.Points {
		res.Points[k].Pre.ApexUm = (res.Points[k].Pre.apexZ - z0) * 1000
		if res.Points[k].Post != nil {
			res.Points[k].Post.ApexUm = (res.Points[k].Post.apexZ - z0) * 1000
		}
	}
	if !cfg.Measure.GAT && !cfg.Measure.Corvis {
		res.Warnings = append(res.Warnings, "Goldmann und Corvis sind ausgeschaltet – es werden nur Topographie und Apexlage gezeigt.")
	}
	res.NPoints = len(res.Points)
	res.SVG = seriesSVG(res.Points, post, load)
	res.CSV = seriesCSV(res.Points, post)
	res.ElapsedMs = time.Since(t0).Milliseconds()
	return res, nil
}

func seriesCSV(pts []SeriesPoint, post bool) string {
	var b strings.Builder
	cols := []string{"GAT_mmHg", "IOPnct_mmHg", "bIOP_mmHg", "A1_ms", "DA_mm", "SPA1", "HCRadius_mm", "Apex_um", "Kmax_dpt", "KmaxZM3_dpt", "CCT_um", "SimKsteil_dpt", "SimKflach_dpt", "Zylinder_dpt", "Achse_grad"}
	b.WriteString("IOP_wahr_mmHg")
	for _, st := range []string{"vorher", "nachher"} {
		if st == "nachher" && !post {
			continue
		}
		for _, c := range cols {
			b.WriteString(";" + c + "_" + st)
		}
	}
	b.WriteString("\n")
	num := func(v float64) string {
		if math.IsNaN(v) {
			return ""
		}
		return strings.Replace(fmt.Sprintf("%.3f", v), ".", ",", 1)
	}
	row := func(v SeriesVals) string {
		vals := []float64{v.GAT, v.NCT, v.BIOP, v.A1T, v.DA, v.SPA1, v.HCR, v.ApexUm, v.Kmax, v.ZM3, v.CCT, v.Ks, v.Kf, v.Cyl, v.Axis}
		var o []string
		for _, x := range vals {
			o = append(o, num(x))
		}
		return ";" + strings.Join(o, ";")
	}
	for _, p := range pts {
		b.WriteString(num(p.IOP))
		b.WriteString(row(p.Pre))
		if post && p.Post != nil {
			b.WriteString(row(*p.Post))
		}
		b.WriteString("\n")
	}
	return b.String()
}

func seriesSVG(pts []SeriesPoint, post, load bool) string {
	x := make([]float64, len(pts))
	for i, p := range pts {
		x[i] = p.IOP
	}
	get := func(f func(SeriesVals) float64, after bool) []float64 {
		y := make([]float64, len(pts))
		for i, p := range pts {
			v := p.Pre
			if after {
				if p.Post == nil {
					y[i] = nan()
					continue
				}
				v = *p.Post
			}
			y[i] = f(v)
		}
		return y
	}
	rng := func(ys ...[]float64) (float64, float64) {
		lo, hi := math.Inf(1), math.Inf(-1)
		for _, y := range ys {
			for _, v := range y {
				if !math.IsNaN(v) {
					lo, hi = math.Min(lo, v), math.Max(hi, v)
				}
			}
		}
		if math.IsInf(lo, 0) {
			return 0, 1
		}
		pad := math.Max((hi-lo)*0.1, 1e-3)
		return lo - pad, hi + pad
	}
	x0, x1 := x[0], x[len(x)-1]
	if x1-x0 < 1 {
		x0, x1 = x0-1, x1+1
	}
	marks := func(c *chart, xs, ys []float64, col string) {
		for i := range xs {
			if !math.IsNaN(ys[i]) {
				fmt.Fprintf(&c.b, `<circle cx="%.1f" cy="%.1f" r="3" fill="%s"/>`, c.X(xs[i]), c.Y(ys[i]), col)
			}
		}
	}
	allNaN := func(ys ...[]float64) bool {
		for _, y := range ys {
			for _, v := range y {
				if !math.IsNaN(v) {
					return false
				}
			}
		}
		return true
	}
	panel := func(title, ylab string, d int, f func(SeriesVals) float64) string {
		a, b := get(f, false), get(f, true)
		if allNaN(a, b) {
			return ""
		}
		lo, hi := rng(a, b)
		// Mindestspanne: Unterschiede unter der Anzeigegenauigkeit nicht aufblasen
		if w := 10 * math.Pow(10, -float64(d)); hi-lo < w {
			mid := (lo + hi) / 2
			lo, hi = mid-w/2, mid+w/2
		}
		c := newChart(560, 250, x0, x1, lo, hi)
		c.axes(ticks(x0, x1, 5), ticks(lo, hi, 5), fmtv(0), fmtv(d), "wahrer Augeninnendruck (mmHg)", ylab, title)
		c.line(x, a, cS1, "", 2)
		marks(c, x, a, cS1)
		if post {
			c.line(x, b, cS2, "", 2)
			marks(c, x, b, cS2)
		}
		return c.end()
	}
	// Tonometrie gegen wahren IOP
	g, n, bi := get(func(v SeriesVals) float64 { return v.GAT }, false), get(func(v SeriesVals) float64 { return v.NCT }, false), get(func(v SeriesVals) float64 { return v.BIOP }, false)
	g2, n2, b2 := get(func(v SeriesVals) float64 { return v.GAT }, true), get(func(v SeriesVals) float64 { return v.NCT }, true), get(func(v SeriesVals) float64 { return v.BIOP }, true)
	top := ""
	if !allNaN(g, n, bi) {
		lo, hi := rng(g, n, bi, g2, n2, b2, x)
		c := newChart(1130, 330, x0, x1, lo, hi)
		c.axes(ticks(x0, x1, 8), ticks(lo, hi, 6), fmtv(0), fmtv(0), "wahrer Augeninnendruck (mmHg)", "gemessen (mmHg)", "Augendruckmessung gegen den wahren Druck (Linie = Identität)")
		c.line([]float64{x0, x1}, []float64{x0, x1}, cInk2, "4 3", 1.2)
		leg := [][3]string{}
		for _, s := range []struct {
			y    []float64
			col  string
			name string
		}{{g, cS1, "Goldmann"}, {n, cS3, "Corvis IOPnct"}, {bi, cS4, "Corvis bIOP"}} {
			if allNaN(s.y) {
				continue
			}
			c.line(x, s.y, s.col, "", 2)
			marks(c, x, s.y, s.col)
			leg = append(leg, [3]string{s.name + (map[bool]string{true: " vorher", false: ""}[post]), s.col, ""})
		}
		if post {
			for _, s := range []struct {
				y    []float64
				col  string
				name string
			}{{g2, cS1, "Goldmann"}, {n2, cS3, "Corvis IOPnct"}, {b2, cS4, "Corvis bIOP"}} {
				if allNaN(s.y) {
					continue
				}
				c.line(x, s.y, s.col, "6 4", 2)
				leg = append(leg, [3]string{s.name + " nachher", s.col, "6 4"})
			}
		}
		c.legend(leg, 80, 46)
		top = c.end()
	}
	row := func(a, b string) string {
		if a == "" {
			return b
		}
		if b == "" {
			return a
		}
		w1, h1 := svgSize(a)
		_, h2 := svgSize(b)
		h := math.Max(h1, h2)
		return fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="1130" height="%.0f" viewBox="0 0 1130 %.0f"><g>%s</g><g transform="translate(%.0f 0)">%s</g></svg>`,
			h, h, strings.Replace(a, `xmlns="http://www.w3.org/2000/svg" `, "", 1), w1+10, strings.Replace(b, `xmlns="http://www.w3.org/2000/svg" `, "", 1))
	}
	r1 := row(panel("Corvis: A1-Zeit", "A1 (ms)", 1, func(v SeriesVals) float64 { return v.A1T }),
		panel("Corvis: Deformationsamplitude", "DA (mm)", 2, func(v SeriesVals) float64 { return v.DA }))
	r2 := row(panel("Corvis: SP-A1", "SP-A1 (mmHg/mm)", 0, func(v SeriesVals) float64 { return v.SPA1 }),
		panel("Corvis: Radius bei höchster Konkavität", "HC-Radius (mm)", 1, func(v SeriesVals) float64 { return v.HCR }))
	r3 := row(panel("Apexlage gegenüber der ersten Stufe", "Apex (µm, + = vorn)", 0, func(v SeriesVals) float64 { return v.ApexUm }),
		panel("Kmax", "Kmax (dpt)", 1, func(v SeriesVals) float64 { return v.Kmax }))
	// Wirkung des Eingriffs über dem Druck (nachher − vorher, bei gleichem Druck)
	var r4, r5 string
	r4 = row(panel("Hornhautastigmatismus (Sim-K, 3 mm)", "Zylinder (dpt)", 2, func(v SeriesVals) float64 { return v.Cyl }),
		panel("Mittlere Sim-K", "K (dpt)", 2, func(v SeriesVals) float64 { return (v.Ks + v.Kf) / 2 }))
	if post {
		dif := func(f func(SeriesVals) float64) []float64 {
			y := make([]float64, len(pts))
			for i, p := range pts {
				y[i] = nan()
				if p.Post != nil {
					y[i] = f(*p.Post) - f(p.Pre)
				}
			}
			return y
		}
		// Sim-K im Meridian des Ausgangs-Steilmeridians bzw. senkrecht dazu (Powervektor-Projektion)
		kin := func(v SeriesVals, ax float64) float64 {
			return (v.Ks+v.Kf)/2 + (v.Ks-v.Kf)/2*math.Cos(2*(ax-v.Axis)*math.Pi/180)
		}
		ax0 := pts[0].Pre.Axis
		dc := dif(func(v SeriesVals) float64 { return v.Cyl })
		ds := dif(func(v SeriesVals) float64 { return kin(v, ax0) })
		df := dif(func(v SeriesVals) float64 { return kin(v, ax0+90) })
		dm := dif(func(v SeriesVals) float64 { return (v.Ks + v.Kf) / 2 })
		lo, hi := rng(dc, ds, df, dm, []float64{0})
		c := newChart(1130, 300, x0, x1, lo, hi)
		c.r = 290
		c.axes(ticks(x0, x1, 8), ticks(lo, hi, 6), fmtv(0), fmtv(2), "wahrer Augeninnendruck (mmHg)", "Änderung durch den Eingriff (dpt)",
			"Wirkung des Eingriffs bei gleichem Druck (nachher − vorher) – ist der Effekt druckabhängig?")
		c.line([]float64{x0, x1}, []float64{0, 0}, cInk2, "4 3", 1)
		for _, sr := range []struct {
			y   []float64
			col string
		}{{dc, cS2}, {ds, cS1}, {df, cS3}, {dm, cS4}} {
			c.line(x, sr.y, sr.col, "", 2)
			marks(c, x, sr.y, sr.col)
		}
		c.legend([][3]string{{"Δ Zylinder", cS2, ""}, {fmt.Sprintf("Δ K im Meridian %.0f° (anfangs steil)", ax0), cS1, ""},
			{fmt.Sprintf("Δ K im Meridian %.0f° (anfangs flach)", math.Mod(ax0+90, 180)), cS3, ""}, {"Δ mittlere K", cS4, ""}}, 860, 60)
		r5 = c.end()
	}
	head := fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="1130" height="30"><text x="10" y="20" font-size="12" fill="%s" %s>%s – blau/durchgezogen: vorher%s</text></svg>`,
		cInk2, font, map[bool]string{true: "Geometrie festgehalten, nur der Druck ändert sich", false: "Auge je Druckstufe neu angesetzt (gleiche Form bei jedem Druck)"}[load],
		map[bool]string{true: ", orange bzw. gestrichelt: nachher", false: ""}[post])
	return stack(head, r5, r4, top, r1, r2, r3)
}
