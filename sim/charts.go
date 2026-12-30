// Copyright © 2026 Prof. Dr. Daniel Böhringer, Klinik für Augenheilkunde, Universitätsklinikum Freiburg.
// Alle Rechte vorbehalten. Nur für Forschung sowie Aus- und Weiterbildung, kein Medizinprodukt.

package sim

import (
	"fmt"
	"math"
	"strings"

	"hornhautzwilling/cornea"
)

func fmtv(d int) func(float64) string {
	return func(v float64) string { return strings.Replace(fmt.Sprintf("%.*f", d, v), ".", ",", 1) }
}

func ticks(lo, hi float64, n int) []float64 {
	st := niceStep((hi - lo) / float64(n))
	var t []float64
	for v := math.Ceil(lo/st) * st; v <= hi+1e-9; v += st {
		t = append(t, v)
	}
	return t
}

func stack(svgs ...string) string {
	// mehrere Diagramme untereinander
	W, H := 0.0, 0.0
	var parts []string
	for _, s := range svgs {
		if s == "" {
			continue
		}
		w, h := svgSize(s)
		parts = append(parts, fmt.Sprintf(`<g transform="translate(0 %.0f)">%s</g>`, H, strings.Replace(s, `xmlns="http://www.w3.org/2000/svg" `, "", 1)))
		W = math.Max(W, w)
		H += h + 8
	}
	return fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="%.0f" height="%.0f" viewBox="0 0 %.0f %.0f"><rect width="100%%" height="100%%" fill="#ffffff"/>%s</svg>`, W, H, W, H, strings.Join(parts, ""))
}

func svgSize(s string) (float64, float64) {
	var w, h float64
	fmt.Sscanf(s[strings.Index(s, `width="`)+7:], "%f", &w)
	fmt.Sscanf(s[strings.Index(s, `height="`)+8:], "%f", &h)
	return w, h
}

func corvisSVG(a, b *CorvisResult) string {
	mx := a.DAmax
	if b != nil {
		mx = math.Max(mx, b.DAmax)
	}
	mx = niceCeil(mx * 1.1)
	c := newChart(720, 300, 0, 32, -0.1, mx)
	c.axes(ticks(0, 32, 8), ticks(0, mx, 5), fmtv(0), fmtv(2), "Zeit (ms)", "Verlagerung (mm)", "Corvis ST: Deformation des Apex")
	c.line(a.T, a.DA, cS1, "", 2.2)
	c.line(a.T, a.Def, cS1, "5 3", 1.4)
	c.line(a.T, a.Eye, cS1, "1 3", 1.4)
	items := [][3]string{{"vorher: Deformationsamplitude", cS1, ""}, {"vorher: Auslenkung (ohne Augenbewegung)", cS1, "5 3"}, {"vorher: Augenbewegung", cS1, "1 3"}}
	if b != nil {
		c.line(b.T, b.DA, cS2, "", 2.2)
		c.line(b.T, b.Def, cS2, "5 3", 1.4)
		c.line(b.T, b.Eye, cS2, "1 3", 1.4)
		items = append(items, [3]string{"nachher: Deformationsamplitude", cS2, ""})
	}
	// Luftstoß (skaliert) und Ereignisse
	ps := make([]float64, len(a.Puff))
	for i, p := range a.Puff {
		ps[i] = p / PuffPeakMmHg * mx * 0.95
	}
	c.line(a.T, ps, cInk2, "2 2", 1)
	items = append(items, [3]string{"Luftstoß (relativ)", cInk2, "2 2"})
	mark := func(t float64, lab, col string) {
		if t <= 0 {
			return
		}
		x := c.X(t)
		fmt.Fprintf(&c.b, `<line x1="%.1f" x2="%.1f" y1="%.1f" y2="%.1f" stroke="%s" stroke-dasharray="3 3"/><text x="%.1f" y="%.1f" font-size="10" fill="%s" text-anchor="middle" %s>%s</text>`, x, x, c.t, c.H-c.bm, col, x, c.t+10, col, font, lab)
	}
	mark(a.A1T, "A1", cS1)
	mark(a.HCT, "HC", cS1)
	mark(a.A2T, "A2", cS1)
	if b != nil {
		mark(b.A1T, "A1", cS2)
		mark(b.A2T, "A2", cS2)
	}
	c.legend(items, 470, 50)
	top := c.end()

	// Profile
	c2 := newChart(720, 300, -5.5, 5.5, -1.6, 0.2)
	c2.axes(ticks(-5, 5, 10), ticks(-1.6, 0.2, 6), fmtv(0), fmtv(1), "horizontal (mm)", "Höhe (mm, Laborsystem)", "Profile der Vorderfläche: Start, A1, höchste Konkavität, A2")
	dash := map[string]string{"Start": "1 3", "A1": "6 3", "HC": "", "A2": "3 2"}
	z0 := 0.0
	if len(a.Frames) > 0 {
		z0 = a.Frames[0].Z[len(a.Frames[0].Z)/2]
	}
	draw := func(r *CorvisResult, col string) {
		for _, f := range r.Frames {
			zs := make([]float64, len(f.Z))
			for i := range zs {
				zs[i] = f.Z[i] - z0
			}
			c2.line(f.X, zs, col, dash[f.Label], 1.6)
		}
	}
	draw(a, cS1)
	leg := [][3]string{{"vorher", cS1, ""}}
	if b != nil {
		draw(b, cS2)
		leg = append(leg, [3]string{"nachher", cS2, ""})
	}
	leg = append(leg, [3]string{"Start", cInk2, "1 3"}, [3]string{"A1", cInk2, "6 3"}, [3]string{"HC", cInk2, ""}, [3]string{"A2", cInk2, "3 2"})
	c2.legend(leg, 70, 46)
	return stack(top, c2.end())
}

func tonometrySVG(iop float64, a, b *state) string {
	type bar struct {
		lab  string
		v, w float64
		has  bool
	}
	var bars []bar
	bars = append(bars, bar{"wahrer IOP", iop, iop, true})
	if a.gat != nil {
		bv := a.gat.IOP
		if b != nil {
			bv = b.gat.IOP
		}
		bars = append(bars, bar{"Goldmann", a.gat.IOP, bv, true})
	}
	if a.cv != nil {
		bn, bb := a.cv.IOPnct, a.cv.BIOP
		if b != nil && b.cv != nil {
			bn, bb = b.cv.IOPnct, b.cv.BIOP
		}
		bars = append(bars, bar{"Corvis IOPnct", a.cv.IOPnct, bn, true}, bar{"Corvis bIOP", a.cv.BIOP, bb, true})
	}
	mx := iop
	for _, br := range bars {
		mx = math.Max(mx, math.Max(br.v, br.w))
	}
	mx = niceCeil(mx * 1.15)
	c := newChart(620, 320, 0, float64(len(bars)), 0, mx)
	c.bm = 50
	c.axes(nil, ticks(0, mx, 5), nil, fmtv(0), "", "Augeninnendruck (mmHg)", "Augendruckmessung im Modell (vorher blau, nachher orange)")
	bw := (c.X(1) - c.X(0)) * 0.32
	for i, br := range bars {
		xc := c.X(float64(i) + 0.5)
		draw := func(x, v float64, col string) {
			y := c.Y(v)
			fmt.Fprintf(&c.b, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" fill="%s"/>`, x, y, bw, c.Y(0)-y, col)
			fmt.Fprintf(&c.b, `<text x="%.1f" y="%.1f" font-size="10" fill="%s" text-anchor="middle" %s>%s</text>`, x+bw/2, y-4, cInk, font, fmtv(1)(v))
		}
		if b != nil {
			draw(xc-bw-2, br.v, cS1)
			draw(xc+2, br.w, cS2)
		} else {
			draw(xc-bw/2, br.v, cS1)
		}
		fmt.Fprintf(&c.b, `<text x="%.1f" y="%.1f" font-size="11" fill="%s" text-anchor="middle" %s>%s</text>`, xc, c.H-c.bm+16, cInk, font, br.lab)
	}
	y := c.Y(iop)
	fmt.Fprintf(&c.b, `<line x1="%.1f" x2="%.1f" y1="%.1f" y2="%.1f" stroke="%s" stroke-dasharray="4 3"/>`, c.l, c.W-c.r, y, y, cInk2)
	return c.end()
}

// Messwerte Lohmüller et al. 2025, Tab. 2 (fünf Spenderhornhäute, Mittelwerte)
var lohRCP = []float64{10, 15, 20, 30, 40}
var lohE = []float64{107.17, 133.55, 147.89, 169.18, 185.88}
var lohC = []float64{17.22, 14.86, 14.84, 14.10, 13.47}

func niSVG(a, b *state) string {
	get := func(s *state, f func(NIResult) float64) ([]float64, []float64) {
		var xs, ys []float64
		for _, r := range s.ni {
			xs = append(xs, r.RCP)
			ys = append(ys, f(r))
		}
		return xs, ys
	}
	mx := 220.0
	for _, s := range []*state{a, b} {
		if s == nil {
			continue
		}
		for _, r := range s.ni {
			mx = math.Max(mx, r.EHZ*1.1)
		}
	}
	mx = niceCeil(mx)
	c := newChart(620, 300, 0, 45, 0, mx)
	c.axes(ticks(0, 45, 9), ticks(0, mx, 5), fmtv(0), fmtv(0), "retrokornealer Druck (mmHg)", "E_HZ (kPa)", "Nanoindentation unter Vorspannung: Hertz-Modul")
	xs, ys := get(a, func(r NIResult) float64 { return r.EHZ })
	c.line(xs, ys, cS1, "", 2)
	leg := [][3]string{{"Modell vorher", cS1, ""}}
	if b != nil {
		xs, ys = get(b, func(r NIResult) float64 { return r.EHZ })
		c.line(xs, ys, cS2, "", 2)
		leg = append(leg, [3]string{"Modell nachher", cS2, ""})
	}
	for i := range lohRCP {
		fmt.Fprintf(&c.b, `<circle cx="%.1f" cy="%.1f" r="4" fill="none" stroke="%s" stroke-width="1.5"/>`, c.X(lohRCP[i]), c.Y(lohE[i]), cS3)
	}
	fmt.Fprintf(&c.b, `<rect x="%.1f" y="%.1f" width="8" height="8" fill="%s"/>`, c.X(0)-4, c.Y(NIEflat)-4, cS3)
	leg = append(leg, [3]string{"Lohmüller 2025 (○ Spender 83 J., ■ Flatmount)", cS3, ""})
	c.legend(leg, 330, 200)
	top := c.end()
	c2 := newChart(620, 260, 0, 45, 10, 22)
	c2.axes(ticks(0, 45, 9), ticks(10, 22, 6), fmtv(0), fmtv(0), "retrokornealer Druck (mmHg)", "C_IT (%)", "Kriechen (Halten 90 s)")
	xs, ys = get(a, func(r NIResult) float64 { return r.CIT })
	c2.line(xs, ys, cS1, "", 2)
	if b != nil {
		xs, ys = get(b, func(r NIResult) float64 { return r.CIT })
		c2.line(xs, ys, cS2, "", 2)
	}
	for i := range lohRCP {
		fmt.Fprintf(&c2.b, `<circle cx="%.1f" cy="%.1f" r="4" fill="none" stroke="%s" stroke-width="1.5"/>`, c2.X(lohRCP[i]), c2.Y(lohC[i]), cS3)
	}
	return stack(top, c2.end())
}

func progressSVG(nat, with []ProgPoint) string {
	var xs, k1, k2, t1, t2 []float64
	lo, hi := 1e9, -1e9
	tlo, thi := 1e9, -1e9
	for _, p := range nat {
		xs = append(xs, p.Year)
		k1 = append(k1, p.Kmax)
		t1 = append(t1, p.Thinnest)
		lo, hi = math.Min(lo, p.Kmax), math.Max(hi, p.Kmax)
		tlo, thi = math.Min(tlo, p.Thinnest), math.Max(thi, p.Thinnest)
	}
	var xw []float64
	for _, p := range with {
		xw = append(xw, p.Year)
		k2 = append(k2, p.Kmax)
		t2 = append(t2, p.Thinnest)
		lo, hi = math.Min(lo, p.Kmax), math.Max(hi, p.Kmax)
		tlo, thi = math.Min(tlo, p.Thinnest), math.Max(thi, p.Thinnest)
	}
	Y := xs[len(xs)-1]
	lo, hi = math.Floor(lo-1), math.Ceil(hi+1)
	c := newChart(620, 280, 0, Y, lo, hi)
	c.axes(ticks(0, Y, 5), ticks(lo, hi, 5), fmtv(0), fmtv(0), "Jahre", "Kmax (dpt)", "Verlauf: Kmax")
	c.line(xs, k1, cS1, "", 2)
	leg := [][3]string{{"ohne Eingriff", cS1, ""}}
	if with != nil {
		c.line(xw, k2, cS2, "", 2)
		leg = append(leg, [3]string{"mit Eingriff(en)", cS2, ""})
	}
	c.legend(leg, 80, 50)
	tlo, thi = math.Floor(tlo/20-1)*20, math.Ceil(thi/20+1)*20
	c2 := newChart(620, 280, 0, Y, tlo, thi)
	c2.axes(ticks(0, Y, 5), ticks(tlo, thi, 5), fmtv(0), fmtv(0), "Jahre", "dünnste Stelle (µm)", "Verlauf: Pachymetrie")
	c2.line(xs, t1, cS1, "", 2)
	if with != nil {
		c2.line(xw, t2, cS2, "", 2)
	}
	return stack(c.end(), c2.end())
}

// SectionSVG: Schnittbild entlang eines Meridians (Zielgeometrie bzw. gerechnete Lage) mit
// Markierung der Eingriffe. Ohne Rechenzustände (pre == nil) nur aus der Konfiguration (live).
func SectionSVG(c cornea.Config, pre, post *state) string {
	axis := 0.0
	if c.Keratoconus.Enable && (c.Keratoconus.YMm != 0 || c.Keratoconus.XMm != 0) {
		axis = math.Atan2(c.Keratoconus.YMm, c.Keratoconus.XMm) * 180 / math.Pi
	}
	axis = math.Mod(axis+360, 180)
	if c.Incisions.Enable {
		axis = c.Incisions.AxisDeg
	} else if c.Sutures.Enable {
		axis = c.Sutures.AxisDeg
	}
	r, ant, post0, _ := cornea.Profile(c, axis, 240)
	RL := c.Eye.LimbusMm / 2
	sc := 55.0
	W := 2*RL*sc + 80
	zmin := 0.0
	for _, v := range post0 {
		zmin = math.Min(zmin, v)
	}
	H := (-zmin)*sc + 150
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" width="%.0f" height="%.0f" viewBox="0 0 %.0f %.0f"><rect width="100%%" height="100%%" fill="#ffffff"/>`, W, H, W, H)
	X := func(x float64) float64 { return 40 + (x+RL)*sc }
	Z := func(z float64) float64 { return 50 - z*sc }
	fmt.Fprintf(&b, `<text x="20" y="20" font-size="13" font-weight="bold" fill="%s" %s>Schnitt durch den Meridian %.0f° (maßstäblich, 1 mm = %.0f px)</text>`, cInk, font, axis, sc)
	var pts []string
	for i := range r {
		pts = append(pts, fmt.Sprintf("%.1f,%.1f", X(r[i]), Z(ant[i])))
	}
	for i := len(r) - 1; i >= 0; i-- {
		pts = append(pts, fmt.Sprintf("%.1f,%.1f", X(r[i]), Z(post0[i])))
	}
	fmt.Fprintf(&b, `<polygon points="%s" fill="#dfe9f3" stroke="#1b3a5c" stroke-width="1.2"/>`, strings.Join(pts, " "))
	// Epithel
	var ep []string
	for i := range r {
		n := c.Eye.EpiUm / 1000
		ep = append(ep, fmt.Sprintf("%.1f,%.1f", X(r[i]), Z(ant[i]-n)))
	}
	fmt.Fprintf(&b, `<polyline points="%s" fill="none" stroke="#8fa9c4" stroke-width="0.8" stroke-dasharray="2 2"/>`, strings.Join(ep, " "))
	depthLine := func(d float64, rmax float64, col, dash string, w float64) {
		var q []string
		for i := range r {
			if math.Abs(r[i]) <= rmax {
				q = append(q, fmt.Sprintf("%.1f,%.1f", X(r[i]), Z(ant[i]-d)))
			}
		}
		if len(q) > 1 {
			fmt.Fprintf(&b, `<polyline points="%s" fill="none" stroke="%s" stroke-width="%.1f" stroke-dasharray="%s"/>`, strings.Join(q, " "), col, w, dash)
		}
	}
	legend := []string{}
	if c.Refractive.Enable {
		rf := c.Refractive
		front := map[string]float64{"lasik": rf.FlapUm, "smile": rf.CapUm, "prk": c.Eye.EpiUm}[rf.Kind] / 1000
		if rf.Kind != "prk" {
			depthLine(front, map[string]float64{"lasik": rf.FlapMm / 2, "smile": rf.OZMm/2 + 0.5}[rf.Kind], "#c0392b", "5 3", 1.4)
		}
		// Abtrag als Fläche
		var q []string
		var q2 []string
		for i := range r {
			d := ablDepth(rf.CorrD, rf.OZMm, math.Abs(r[i]))
			if d > 0 {
				q = append(q, fmt.Sprintf("%.1f,%.1f", X(r[i]), Z(ant[i]-front)))
				q2 = append([]string{fmt.Sprintf("%.1f,%.1f", X(r[i]), Z(ant[i]-front-d))}, q2...)
			}
		}
		if len(q) > 1 {
			fmt.Fprintf(&b, `<polygon points="%s" fill="#e74c3c" fill-opacity="0.45"/>`, strings.Join(append(q, q2...), " "))
		}
		legend = append(legend, "rot: Abtrag/Lentikel, gestrichelt: Flap/Kappe")
	}
	if c.CXL.Enable {
		pr := cornea.ProtocolByKey(c.CXL.Protocol)
		d := pr.DepthUm / 1000
		if c.CXL.DepthUm > 0 {
			d = c.CXL.DepthUm / 1000
		}
		x0, y0 := c.CXL.XMm, c.CXL.YMm
		if c.CXL.CenterOnCone && c.Keratoconus.Enable {
			x0, y0 = c.Keratoconus.XMm, c.Keratoconus.YMm
		}
		a := axis * math.Pi / 180
		rc := x0*math.Cos(a) + y0*math.Sin(a)
		zr := c.CXL.ZoneMm / 2
		var q, q2 []string
		for i := range r {
			rho := math.Abs(r[i]-rc) / zr
			if rho > 1 {
				continue
			}
			g := math.Exp(-math.Ln10 * (rho / 0.9) * (rho / 0.9))
			dd := c.Eye.EpiUm/1000 + d*math.Sqrt(g)
			q = append(q, fmt.Sprintf("%.1f,%.1f", X(r[i]), Z(ant[i]-c.Eye.EpiUm/1000)))
			q2 = append([]string{fmt.Sprintf("%.1f,%.1f", X(r[i]), Z(ant[i]-dd))}, q2...)
		}
		fmt.Fprintf(&b, `<polygon points="%s" fill="#f2a600" fill-opacity="0.45"/>`, strings.Join(append(q, q2...), " "))
		legend = append(legend, fmt.Sprintf("gelb: vernetzte Zone (%s, bis %.0f µm)", pr.Name, d*1000))
	}
	if c.Incisions.Enable {
		ic := c.Incisions
		for _, s := range []float64{-1, 1} {
			if s < 0 && !ic.Paired {
				continue
			}
			x := s * ic.RadiusMm
			i := int((x + RL) / (2 * RL) * 240)
			th := ant[i] - post0[i]
			fmt.Fprintf(&b, `<line x1="%.1f" x2="%.1f" y1="%.1f" y2="%.1f" stroke="#6c3483" stroke-width="2.5"/>`, X(x), X(x), Z(ant[i]), Z(ant[i]-th*ic.DepthPct/100))
		}
		legend = append(legend, fmt.Sprintf("violett: Relaxationsschnitte (%.0f %% Tiefe)", ic.DepthPct))
	}
	if c.Sutures.Enable {
		s := c.Sutures
		for _, sg := range []float64{1, -1} {
			if sg < 0 && !s.Paired {
				continue
			}
			x1, x2 := sg*s.RInMm, sg*s.ROutMm
			i1, i2 := int((x1+RL)/(2*RL)*240), int((x2+RL)/(2*RL)*240)
			fmt.Fprintf(&b, `<path d="M%.1f %.1f Q%.1f %.1f %.1f %.1f" fill="none" stroke="#257de0" stroke-width="2"/>`, X(x1), Z(ant[i1]-0.15), (X(x1)+X(x2))/2, Z((ant[i1]+ant[i2])/2-0.32), X(x2), Z(ant[i2]-0.15))
		}
		legend = append(legend, fmt.Sprintf("blau: Kompressionsnähte (Verkürzung %.0f µm)", s.TightenUm))
	}
	if c.Graft.Enable {
		rg := c.Graft.DiamMm / 2
		for _, sg := range []float64{-1, 1} {
			x := sg * rg
			i := int((x + RL) / (2 * RL) * 240)
			fmt.Fprintf(&b, `<line x1="%.1f" x2="%.1f" y1="%.1f" y2="%.1f" stroke="#00b894" stroke-width="2"/>`, X(x), X(x), Z(ant[i]), Z(post0[i]))
		}
		legend = append(legend, "grün: Transplantatrand (Narbe)")
	}
	// gerechnete Lagen (Vorderfläche) vorher/nachher als Linien
	if pre != nil && post != nil {
		legend = append(legend, fmt.Sprintf("Apex nach Eingriff: %+.0f µm", (post.T.ApexZ-pre.T.ApexZ)*1000))
	}
	for k, l := range legend {
		fmt.Fprintf(&b, `<text x="40" y="%.0f" font-size="11" fill="%s" %s>%s</text>`, H-70+float64(k)*14, cInk2, font, l)
	}
	b.WriteString("</svg>")
	return b.String()
}

// ablDepth spiegelt das Abtragsprofil (für das Schnittbild).
func ablDepth(corrD, oz, r float64) float64 {
	D := math.Abs(math.Min(corrD, 0))
	dM := D * oz * oz / 3 / 1000
	Rt := 0.65 * oz
	d0 := 2 * dM * Rt * Rt / (oz * oz)
	if r >= Rt {
		return 0
	}
	q := r / Rt
	return d0 * (1 - q*q) * (1 - q*q)
}

// cxlSVG: Stromadicke und Bestrahlung am Endothel über die Bestrahlungszeit.
func cxlSVG(pl cornea.Plan) string {
	mins, um, mw := pl.B.EndoCourse(120)
	const W, HH = 720.0, 290.0
	lo, hi := math.Floor(math.Min(pl.EndUm, pl.DepthUm)/50)*50-50, math.Ceil(pl.UVStartUm/50)*50+50
	a := newChart(W, HH, 0, pl.B.Minutes, lo, hi)
	a.axes(ticks(0, pl.B.Minutes, 6), ticks(lo, hi, 6), fmtv(0), fmtv(0), "Minuten der Bestrahlung", "dünnstes Stroma (µm)", "Crosslinking: Stromadicke während der Bestrahlung")
	a.line([]float64{0, pl.B.Minutes}, []float64{pl.DepthUm, pl.DepthUm}, cS2, "4 3", 1.6)
	fmt.Fprintf(&a.b, `<text x="%.1f" y="%.1f" font-size="11" fill="%s" text-anchor="end" %s>vernetzte Tiefe %.0f µm</text>`, W-20, a.Y(pl.DepthUm)-5, cS2, font, pl.DepthUm)
	a.line([]float64{0, pl.B.Minutes}, []float64{pl.DepthUm + cornea.CXLMarginUm, pl.DepthUm + cornea.CXLMarginUm}, cInk2, "2 3", 1.2)
	fmt.Fprintf(&a.b, `<text x="%.1f" y="%.1f" font-size="11" fill="%s" %s>+70 µm Saum (sub400)</text>`, a.X(0)+6, a.Y(pl.DepthUm+cornea.CXLMarginUm)-5, cInk2, font)
	a.line(mins, um, cS1, "", 2.2)
	mhi := cornea.CXLEndoMWcm2
	for _, v := range mw {
		mhi = math.Max(mhi, v)
	}
	mhi = math.Ceil(mhi*10) / 10
	b := newChart(W, HH, 0, pl.B.Minutes, 0, mhi)
	b.axes(ticks(0, pl.B.Minutes, 6), ticks(0, mhi, 6), fmtv(0), fmtv(2), "Minuten der Bestrahlung", "am Endothel (mW/cm²)",
		fmt.Sprintf("Bestrahlung am Endothel der dünnsten Stelle: Dosis %s J/cm², Zelltod dort %s %%", f2(pl.B.EndoDose()), f1(pl.B.EndoLossPct())))
	b.line([]float64{0, pl.B.Minutes}, []float64{cornea.CXLEndoMWcm2, cornea.CXLEndoMWcm2}, cS2, "4 3", 1.6)
	fmt.Fprintf(&b.b, `<text x="%.1f" y="%.1f" font-size="11" fill="%s" text-anchor="end" %s>Schwelle 0,35 mW/cm² (Wollensak 2003)</text>`, W-20, b.Y(cornea.CXLEndoMWcm2)-5, cS2, font)
	b.line(mins, mw, cS1, "", 2.2)
	return stack(a.end(), b.end())
}
