// Copyright © 2026 Prof. Dr. Daniel Böhringer, Klinik für Augenheilkunde, Universitätsklinikum Freiburg.
// Alle Rechte vorbehalten. Nur für Forschung sowie Aus- und Weiterbildung, kein Medizinprodukt.

package sim

import (
	"fmt"
	"math"
	"strings"
	"sync"

	"hornhautzwilling/cornea"
)

// Organkultur: Wassertransport durch die Hornhaut in einer Dimension (über die Dicke).
//
// Das Stroma ist ein Gel mit dem Quelldruck SP = γ·e^(−H) (H = Gramm Wasser je Gramm Trockenmasse; Fatt & Goldstick
// 1965). In der Flasche fehlt der Augendruck, der Flüssigkeitsdruck im Stroma ist daher −SP. Wasser strömt im Stroma
// nach Darcy mit der Leitfähigkeit K/µ = 8,63e-15·H⁴ cm⁴/(dyn·s) und durch Endothel und Epithel mit deren
// Wasserdurchlässigkeit (Werte aus Klyce & Russell 1979, zitiert nach Leung 2011 und Li & Tighe 2006). Dextran bleibt
// außen (Reflexionskoeffizient 1). Tritt Wasser aus, verdünnt es das Dextran in einer ruhenden Schicht an der Oberfläche:
// Der wirksame Druck fällt mit e^(−J·δ/D). Gerechnet wird in Koordinaten der Trockenmasse.
var (
	CulGammaPa = 2.41e5   // γ = 2,41e6 dyn/cm²
	CulRhoDry  = 1.49     // Dichte der Trockenmasse / Wasser
	CulHVivo   = 3.45     // Wassergehalt in vivo (g/g); legt die Trockendicke aus der Ausgangsdicke fest
	CulKStroma = 8.63e-18 // m⁴/(N·s) · H⁴
	CulLpEndo  = 4.2e-12  // m/(s·Pa) = 42e-12 cm³/(dyn·s)
	CulLpEpi   = 0.6e-12  // m/(s·Pa) = 6e-12 cm³/(dyn·s)
	CulDDex    = 2e-11    // Diffusion von Dextran 500 im Medium (m²/s), Größenordnung (Modellannahme)
	CulCells   = 24
)

// Faltenfläche im Endothelbild, angepasst an eigene Bilder (Hornhautbank, ab 2019): Punktlücken des U-Net ab 1,5 % des Bildfelds;
// in einer verblindeten Sichtprüfung lagen 50 von 60 auf Falten. Dieselben 234 Hornhäute zeigten im Medium I 24,4 % und ab dem Tag
// nach dem Umsetzen 12,6 %. Der Zwilling rechnet dafür mit arbeitender Pumpe 621 und 490 µm. Der bleibende Teil hängt nicht von der
// Quellung ab (Entnahme, Einspannung oder keine Falten). Die Filmtheorie (sim/descemet.go) ergäbe hier gar keine Falten.
// Über etwa 650 µm ist der Verlauf nicht belegt; dass er sich der vollen Fläche nur nähert, ist eine Modellannahme.
var (
	CulFoldRest  = 0.126  // bleibender Flächenanteil
	CulFoldRefUm = 490.0  // Dicke, bei der nur der bleibende Anteil übrig ist
	CulFoldPerUm = 0.0011 // Zunahme je µm Quellung, bezogen auf die noch faltenfreie Fläche
	CulFoldMaxUm = 650.0  // bis hier durch Bilder belegt
)

// culFoldArea: Anteil der Endothelfläche in Falten (%) bei gegebener Dicke, ohne Augendruck.
func culFoldArea(um float64) float64 {
	return 100 * (1 - (1-CulFoldRest)*math.Exp(-CulFoldPerUm*math.Max(um-CulFoldRefUm, 0)))
}

// CultureResult: Verlauf in beiden Medien.
type CultureResult struct {
	DayI, UmI, CountI  []float64 // Medium I: Tage, Dicke (µm), gezählte Zelldichte
	HII, UmII, CountII []float64 // Medium II: Stunden, Dicke, gezählte Zelldichte
	FoldI, FoldII      []float64 // Anteil der Fläche in Falten (%), an eigene Bilder angepasst
	FoldUm             float64   // Filmtheorie: Dicke, ab der sich die Descemet-Membran faltet (0 = im gerechneten Bereich nie)
	FoldEndH           float64   // Stunde im Medium II, ab der sie wieder glatt ist (−1 = bleibt gefaltet, 0 = von Anfang an glatt)
	StartUm            float64
	Notes, Warnings    []string
}

type culTissue struct {
	hd, epi float64 // Trockendicke des Stromas, Epithel (m)
}

func newCulTissue(cctUm, epiUm float64) culTissue {
	return culTissue{math.Max(cctUm-epiUm, 100) * 1e-6 / (1 + CulRhoDry*CulHVivo), epiUm * 1e-6}
}

func (t culTissue) um(H []float64) float64 {
	s := 0.0
	for _, h := range H {
		s += 1 + CulRhoDry*h
	}
	return (t.epi + t.hd*s/float64(len(H))) * 1e6
}

func (t culTissue) hydration(um float64) float64 {
	return math.Max(((um*1e-6-t.epi)/t.hd-1)/CulRhoDry, 0.3)
}

// culOut: Wasserstrom nach außen durch eine Zellschicht (Widerstand R) bei Flüssigkeitsdruck p im Stroma, Pumpwirkung und
// Dextran-Druck pd; tritt Wasser aus, wird das Dextran in der ruhenden Schicht verdünnt (kap = δ/D).
func culOut(p, pump, pd, R, kap float64) float64 {
	j := (pd + pump + p) / R
	if j <= 0 || kap == 0 || pd == 0 {
		return j
	}
	lo, hi := 0.0, j
	for i := 0; i < 30; i++ {
		j = (lo + hi) / 2
		if (pd*math.Exp(-j*kap)+pump+p)/R > j {
			lo = j
		} else {
			hi = j
		}
	}
	return j
}

// culRun rechnet H (verändert) über die Zeit T (s) und liefert die Dicke zu n+1 gleichmäßigen Zeitpunkten.
func culRun(t culTissue, H []float64, T, pump, pd, layerMm, leak float64, n int) []float64 {
	N := len(H)
	dz := t.hd / float64(N)
	kap := layerMm * 1e-3 / CulDDex
	le := CulLpEndo * math.Max(leak, 1) / 100
	g, p, J := make([]float64, N), make([]float64, N), make([]float64, N+1)
	out := []float64{t.um(H)}
	for k := 0; k < n; k++ {
		for left := T / float64(n); left > 1e-9; {
			mx := 0.0
			for i, h := range H {
				sp := CulGammaPa * math.Exp(-h)
				h2 := h * h
				p[i], g[i] = -sp, CulKStroma*h2*h2/(1+CulRhoDry*h)
				mx = math.Max(mx, g[i]*sp)
			}
			// J[i] > 0: Strom vom Epithel (0) zum Endothel (N)
			for i := 1; i < N; i++ {
				J[i] = -2 * g[i] * g[i-1] / (g[i] + g[i-1]) * (p[i] - p[i-1]) / dz
			}
			J[0] = -culOut(p[0], 0, pd, 1/CulLpEpi+dz/2/g[0], kap)
			J[N] = culOut(p[N-1], pump, pd, 1/le+dz/2/g[N-1], kap)
			dt := math.Min(left, 0.4*dz*dz*CulRhoDry/mx)
			for i := range H {
				H[i] = math.Max(H[i]+dt*(J[i]-J[i+1])/dz/CulRhoDry, 0.3)
			}
			left -= dt
		}
		out = append(out, t.um(H))
	}
	return out
}

// culShape: Stauchung der Hinterfläche bei verschiedenen Dicken aus dem Schalenmodell (ohne Augendruck).
type culShape struct {
	um, mean, max, crit []float64
	absorb              bool // Falten nehmen die überschüssige Fläche auf
}

func linInterp(xs, ys []float64, x float64) float64 {
	n := len(xs)
	i := 1
	for i < n-1 && x > xs[i] {
		i++
	}
	return ys[i-1] + (x-xs[i-1])*(ys[i]-ys[i-1])/(xs[i]-xs[i-1])
}

func newCulShape(cfg cornea.Config, hiUm float64) (*culShape, error) {
	b := cornea.Default()
	b.Eye, b.Numerics = cfg.Eye, cfg.Numerics
	b.Measure = cornea.Measure{}
	d := math.Max(hiUm-cfg.Eye.CCTUm, 200)
	add := []float64{0, 0.25 * d, 0.6 * d, d}
	s := &culShape{make([]float64, 4), make([]float64, 4), make([]float64, 4), make([]float64, 4), cfg.Culture.FoldsAbsorb}
	errs := make([]error, 4)
	var wg sync.WaitGroup
	for i := range add {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			c := b
			c.Edema = cornea.Edema{Enable: true, StromaUm: add[i], OrganCult: true}
			m, err := cornea.Build(c)
			if err != nil {
				errs[i] = err
				return
			}
			r, err := DescemetFolds(m, m.X)
			if err != nil {
				errs[i] = err
				return
			}
			s.um[i], s.mean[i], s.max[i], s.crit[i] = cfg.Eye.CCTUm+add[i], 100*(1-math.Sqrt(r.AreaRatio)), r.MaxCompr, r.CritPct
		}(i)
	}
	wg.Wait()
	for _, e := range errs {
		if e != nil {
			return nil, e
		}
	}
	return s, nil
}

func (s *culShape) folded(um float64) bool {
	return um > s.um[0] && linInterp(s.um, s.max, um) > linInterp(s.um, s.crit, um)
}

// density: gezählte gegenüber wirklicher Zelldichte auf ebenen Stellen. Bis zum Faltenbeginn wird die Membran mit der
// Hinterfläche gestaucht; danach bleibt die Stauchung zwischen den Falten bei der kritischen (Theorie dünner Filme).
func (s *culShape) density(um float64) float64 {
	if s.absorb {
		return 1
	}
	e := linInterp(s.um, s.mean, um)
	if s.folded(um) {
		e = math.Min(e, linInterp(s.um, s.crit, um))
	}
	return math.Pow((1-s.mean[0]/100)/(1-e/100), 2)
}

// RunCulture rechnet Quellung und Entquellung und daraus Falten und gezählte Zelldichte.
func RunCulture(cfg cornea.Config) (*CultureResult, error) {
	c := cfg.Culture
	r := &CultureResult{}
	t := newCulTissue(cfg.Eye.CCTUm, cfg.Eye.EpiUm)
	H := make([]float64, CulCells)
	for i := range H {
		H[i] = CulHVivo
	}
	const n = 160
	days, hrs := math.Max(c.DaysI, 0), math.Max(c.HoursII, 1)
	if days > 0 {
		r.UmI = culRun(t, H, days*86400, c.PumpKPa*1000, c.ColloidI*1000, c.LayerMm, c.EndoLeak, n)
		for i := range r.UmI {
			r.DayI = append(r.DayI, days*float64(i)/n)
		}
	}
	if c.StartIIUm > 0 {
		for i := range H {
			H[i] = t.hydration(c.StartIIUm)
		}
	}
	r.UmII = culRun(t, H, hrs*3600, c.PumpKPa*1000, c.ColloidII*1000, c.LayerMm, c.EndoLeak, n)
	r.StartUm = r.UmII[0]
	hi := 0.0
	for i, v := range r.UmII {
		r.HII = append(r.HII, hrs*float64(i)/n)
		hi = math.Max(hi, v)
	}
	for _, v := range r.UmI {
		hi = math.Max(hi, v)
	}
	s, err := newCulShape(cfg, hi)
	if err != nil {
		return nil, err
	}
	for um := s.um[0]; um <= hi; um++ {
		if s.folded(um) {
			r.FoldUm = um
			break
		}
	}
	for _, v := range r.UmI {
		r.CountI = append(r.CountI, c.CellsPerMm*s.density(v))
		r.FoldI = append(r.FoldI, culFoldArea(v))
	}
	r.FoldEndH = 0
	for i, v := range r.UmII {
		r.CountII = append(r.CountII, c.CellsPerMm*s.density(v))
		r.FoldII = append(r.FoldII, culFoldArea(v))
		if s.folded(v) {
			r.FoldEndH = -1
			if i < n {
				r.FoldEndH = r.HII[i+1]
			}
		}
	}
	r.Notes = append(r.Notes, fmt.Sprintf("Organkultur: Wassertransport durch Endothel, Stroma und Epithel (Stoffwerte nach Klyce & Russell 1979); Dextran-Druck %s kPa und ruhende Schicht %s mm an Wolf 2009 angepasst (Standardwerte), Pumpe %s kPa.", f1(c.ColloidII), f1(c.LayerMm), f1(c.PumpKPa)),
		"Gezählte Zelldichte: nur Formänderung der Hinterfläche, kein Zelltod; gilt für ebene Stellen zwischen den Falten (Modellannahme: dort bleibt die Stauchung bei der kritischen).")
	r.Notes = append(r.Notes, "Faltenfläche: an Endothelbilder der Hornhautbank angepasst (Medium I und Tag nach dem Umsetzen), nicht aus der Mechanik gerechnet; etwa die Hälfte bleibt auch entquollen bestehen. Die Dicken dazu stammen aus dem Modell, nicht aus Messungen an denselben Hornhäuten.")
	if hi > CulFoldMaxUm {
		r.Notes = append(r.Notes, fmt.Sprintf("Faltenfläche über %.0f µm ist fortgeschrieben, nicht durch Bilder belegt.", CulFoldMaxUm))
	}
	if c.FoldsAbsorb {
		r.Notes = append(r.Notes, "Annahme: Falten nehmen die überschüssige Fläche ganz auf. Die Zelldichte auf ebenen Stellen hängt dann nicht von der Dicke ab.")
	}
	if days+hrs/24 > 34 {
		r.Warnings = append(r.Warnings, "Organkultur länger als 34 Tage: Höchstdauer der Richtlinie der Bundesärztekammer 2018 überschritten.")
	}
	if hrs > 144 {
		r.Warnings = append(r.Warnings, "Mehr als sechs Tage im Entquellungsmedium: Die Richtlinie der Bundesärztekammer 2018 rät davon ab.")
	}
	if last := r.UmII[n]; last < 400 {
		r.Warnings = append(r.Warnings, fmt.Sprintf("Hornhaut entquillt auf %.0f µm: Dextran-Druck oder Pumpe sind vermutlich zu hoch eingestellt.", last))
	}
	return r, nil
}

func (r *CultureResult) metrics(c cornea.Culture) []KV {
	var kv []KV
	add := func(n, v string) { kv = append(kv, KV{n, v}) }
	if k := len(r.UmI); k > 0 {
		add(fmt.Sprintf("Organkultur: Dicke nach %s Tagen Medium I (µm)", fmtv(0)(c.DaysI)), f0(r.UmI[k-1]))
	}
	at := func(ys []float64, h float64) float64 { return linInterp(r.HII, ys, h) }
	for _, h := range []float64{6, 24, 48} {
		if h <= c.HoursII {
			add(fmt.Sprintf("Organkultur: nach %.0f h Medium II Dicke (µm) / gezählte Zelldichte (gegenüber dem Umsetzen)", h),
				fmt.Sprintf("%s / %s (%s %%)", f0(at(r.UmII, h)), f0(at(r.CountII, h)), fmtv(1)(100*(at(r.CountII, h)/r.CountII[0]-1))))
		}
	}
	fl := []string{f0(r.FoldII[0])}
	lab := "beim Umsetzen"
	for _, h := range []float64{5, 24, 48} {
		if h <= c.HoursII {
			lab += fmt.Sprintf(" / nach %.0f h", h)
			fl = append(fl, f0(at(r.FoldII, h)))
		}
	}
	add("Organkultur: Fläche in Falten "+lab+" (%, an eigene Bilder angepasst)", strings.Join(fl, " / "))
	const theo = "Organkultur: Falten nur aus der Quellung (Theorie dünner Filme)"
	switch {
	case r.FoldEndH == 0:
		add(theo, "keine")
	case r.FoldEndH < 0:
		add(theo, "bis zum Ende")
	default:
		add(theo, "bis "+f0(r.FoldEndH)+" h nach dem Umsetzen"+map[bool]string{true: "  (über ≈ " + f0(r.FoldUm) + " µm)", false: ""}[r.FoldUm > 0])
	}
	return kv
}

// Wolf et al. 2009 (Cornea 28:524): Mittel ± SD der zentralen Dicke; Zellverlust gegenüber vor der Entquellung.
var (
	wolfH, wolfUm, wolfSD = []float64{0, 22, 44}, []float64{1194, 601, 513}, []float64{227, 99, 49}
	wolfLossH, wolfLoss   = []float64{24, 30}, []float64{7.0, 7.4}
)

// Eigene Endothelbilder: Faltenfläche (%) im Medium I, am Tag des Umsetzens (Umsetzzeit unbekannt, laut Arbeitsanweisung nach
// wenigstens 4–6 h) und am Tag danach. Der mittlere Wert ist nicht angepasst; er ist auf denselben Ausgangswert bezogen
// (4016 Hornhäute, 22,5 → 16,9 %, also 75 % von 24,4 %).
var foldBildH, foldBild = []float64{0, 5, 24}, []float64{24.4, 18.3, 12.6}

func cultureSVG(c cornea.Culture, r *CultureResult) string {
	hi := r.StartUm
	for _, v := range r.UmI {
		hi = math.Max(hi, v)
	}
	wolf := math.Abs(r.StartUm-wolfUm[0]) < 60
	if wolf {
		hi = math.Max(hi, wolfUm[0]+wolfSD[0])
	}
	lo := 400.0
	for _, v := range r.UmII {
		lo = math.Min(lo, math.Floor(v/100)*100)
	}
	hi = math.Ceil((hi+30)/100) * 100
	const W, HH = 720.0, 290.0
	fold := func(ch *chart) {
		if r.FoldUm > 0 {
			ch.line([]float64{ch.x0, ch.x1}, []float64{r.FoldUm, r.FoldUm}, cInk2, "4 3", 1)
			fmt.Fprintf(&ch.b, `<text x="%.1f" y="%.1f" font-size="11" fill="%s" text-anchor="end" %s>Filmtheorie: Falten ab ≈ %.0f µm</text>`, W-20, ch.Y(r.FoldUm)-5, cInk2, font, r.FoldUm)
		}
	}
	var a string
	if len(r.UmI) > 0 {
		ch := newChart(W, HH, 0, c.DaysI, lo, hi)
		ch.axes(ticks(0, c.DaysI, 8), ticks(lo, hi, 6), fmtv(map[bool]int{true: 0, false: 1}[c.DaysI >= 8]), fmtv(0), "Tage im Medium I", "zentrale Dicke (µm)", "Organkultur: Quellung im Medium I")
		ch.line(r.DayI, r.UmI, cS1, "", 2.2)
		fold(ch)
		a = ch.end()
	}
	ch := newChart(W, HH, 0, c.HoursII, lo, hi)
	ch.axes(ticks(0, c.HoursII, 8), ticks(lo, hi, 6), fmtv(0), fmtv(0), "Stunden im Medium II", "zentrale Dicke (µm)", "Organkultur: Entquellung im Medium II (Dextran)")
	fold(ch)
	ch.line(r.HII, r.UmII, cS1, "", 2.2)
	if wolf {
		for i, h := range wolfH {
			if h > c.HoursII {
				continue
			}
			x := ch.X(h)
			fmt.Fprintf(&ch.b, `<line x1="%.1f" x2="%.1f" y1="%.1f" y2="%.1f" stroke="%s"/><circle cx="%.1f" cy="%.1f" r="4" fill="%s"/>`, x, x, ch.Y(math.Max(wolfUm[i]-wolfSD[i], lo)), ch.Y(math.Min(wolfUm[i]+wolfSD[i], hi)), cInk, x, ch.Y(wolfUm[i]), cInk)
		}
		fmt.Fprintf(&ch.b, `<circle cx="%.1f" cy="46" r="4" fill="%s"/><text x="%.1f" y="50" font-size="11" fill="%s" %s>gemessen, Mittel ± SD (Wolf 2009)</text>`, W-230, cInk, W-218, cInk, font)
	}
	b := ch.end()
	// gezählte Zelldichte
	var chg []float64
	mn := 0.0
	for _, v := range r.CountII {
		d := 100 * (v/r.CountII[0] - 1)
		chg = append(chg, d)
		mn = math.Min(mn, d)
	}
	if wolf {
		mn = math.Min(mn, -8)
	}
	mn = math.Floor((mn-1)/2) * 2
	c3 := newChart(W, HH, 0, c.HoursII, mn, 2)
	c3.axes(ticks(0, c.HoursII, 8), ticks(mn, 2, 6), fmtv(0), fmtv(0), "Stunden im Medium II", "Änderung (%)", "Gezählte Zelldichte gegenüber dem Umsetzen – nur Formänderung, kein Zelltod")
	c3.line(r.HII, chg, cS2, "", 2.2)
	if wolf {
		for i, h := range wolfLossH {
			if h <= c.HoursII {
				fmt.Fprintf(&c3.b, `<circle cx="%.1f" cy="%.1f" r="4" fill="%s"/>`, c3.X(h), c3.Y(-wolfLoss[i]), cInk)
			}
		}
		fmt.Fprintf(&c3.b, `<circle cx="%.1f" cy="46" r="4" fill="%s"/><text x="%.1f" y="50" font-size="11" fill="%s" %s>gezählt (Wolf 2009)</text>`, W-230, cInk, W-218, cInk, font)
	}
	// Fläche in Falten
	mx := r.FoldII[0]
	bilder := math.Abs(r.StartUm-621) < 45
	mx = math.Ceil((mx+4)/10) * 10
	c4 := newChart(W, HH, 0, c.HoursII, 0, mx)
	c4.axes(ticks(0, c.HoursII, 8), ticks(0, mx, 6), fmtv(0), fmtv(0), "Stunden im Medium II", "Fläche in Falten (%)", "Descemet-Falten im Endothelbild – an eigene Bilder angepasst")
	c4.line(r.HII, r.FoldII, cS1, "", 2.2)
	if bilder {
		for i, h := range foldBildH {
			if h <= c.HoursII {
				fill := cInk
				if i == 1 { // nicht angepasst: Vorhersage
					fill = "#ffffff"
				}
				fmt.Fprintf(&c4.b, `<circle cx="%.1f" cy="%.1f" r="4" fill="%s" stroke="%s"/>`, c4.X(h), c4.Y(foldBild[i]), fill, cInk)
			}
		}
		fmt.Fprintf(&c4.b, `<circle cx="%.1f" cy="46" r="4" fill="%s"/><text x="%.1f" y="50" font-size="11" fill="%s" %s>Bilder, angepasst</text><circle cx="%.1f" cy="62" r="4" fill="#ffffff" stroke="%s"/><text x="%.1f" y="66" font-size="11" fill="%s" %s>Bilder, nicht angepasst</text>`, W-230, cInk, W-218, cInk, font, W-230, cInk, W-218, cInk, font)
	}
	return stack(a, b, c4.end(), c3.end())
}
