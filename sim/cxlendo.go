// Copyright © 2026 Prof. Dr. Daniel Böhringer, Klinik für Augenheilkunde, Universitätsklinikum Freiburg.
// Alle Rechte vorbehalten. Nur für Forschung sowie Aus- und Weiterbildung, kein Medizinprodukt.

package sim

import (
	"fmt"
	"math"

	"hornhautzwilling/cornea"
	"hornhautzwilling/fem"
)

// Endothel nach dem Crosslinking, ortsaufgelöst. Aus der Stromadicke an jedem Knoten folgt die photodynamische Dosis
// am Endothel und daraus der Anteil abgestorbener Zellen. Danach wandern Zellen in den Schadensbereich. Gerechnet
// wird die Zelldichte als Feld auf dem Gitter der Hornhaut; die Regeln sind die des Zellmodells (endothel.go):
//   - Verklemmt (Standard): Solange das Mosaik geschlossen ist, bleibt jede Zelle an ihrem Platz und vergrößert sich
//     nur; die Dichte bleibt örtlich vermindert. Erst wo die Dichte unter EndoCover fällt – die Zellen können die
//     Fläche auch maximal ausgebreitet nicht mehr decken –, wandern Nachbarn ein, bis die Lücke geschlossen ist.
//   - Fließend: Die Dichte gleicht sich überall aus (obere Schranke für die Umverteilung).
//
// EndoCover ist die Dichte, mit der sich eine Wunde in Organkultur schließt (Bhogal 2016: 719 Zellen/mm²). EndoDiff ist
// so gewählt, dass ein 1 mm breiter Streifen wie dort nach 2 Tagen noch zu etwa einem Drittel offen ist
// (TestCXLEndothelWunde); der Schluss kommt im Feldmodell später als gemessen (Handbuch).
var (
	EndoCover = 719.0 // Zellen/mm²
	EndoDiff  = 0.06  // mm²/Tag
)

// densGraph: Knoten mit Fläche und Kanten mit Leitwert (Finite-Volumen-Fassung der Diffusion).
type densGraph struct {
	area []float64
	e    [][2]int
	w    []float64 // Leitwert (Randlänge ÷ Abstand)
	dt   float64
}

func meshGraph(m *fem.Mesh) *densGraph {
	g := &densGraph{area: make([]float64, m.N)}
	ws := map[[2]int]float64{}
	for _, tr := range m.Tris {
		p := [3][2]float64{m.XY[tr[0]], m.XY[tr[1]], m.XY[tr[2]]}
		a := math.Abs((p[1][0]-p[0][0])*(p[2][1]-p[0][1])-(p[2][0]-p[0][0])*(p[1][1]-p[0][1])) / 2
		for k := 0; k < 3; k++ {
			g.area[tr[k]] += a / 3
			// Kotangens des Winkels gegenüber der Kante (i, j)
			i, j, o := tr[(k+1)%3], tr[(k+2)%3], p[k]
			u := [2]float64{p[(k+1)%3][0] - o[0], p[(k+1)%3][1] - o[1]}
			v := [2]float64{p[(k+2)%3][0] - o[0], p[(k+2)%3][1] - o[1]}
			cot := (u[0]*v[0] + u[1]*v[1]) / math.Max(math.Abs(u[0]*v[1]-u[1]*v[0]), 1e-12)
			if i > j {
				i, j = j, i
			}
			ws[[2]int{i, j}] += cot / 2
		}
	}
	for i := 0; i < m.N; i++ { // feste Reihenfolge
		for _, t := range m.NodeTris[i] {
			for _, j := range m.Tris[t] {
				if w, ok := ws[[2]int{i, j}]; ok && j > i && w > 0 {
					g.e, g.w = append(g.e, [2]int{i, j}), append(g.w, w)
					delete(ws, [2]int{i, j})
				}
			}
		}
	}
	g.setDt()
	return g
}

// chainGraph: Streifen der Länge L (mm) in n Zellen, für die Eichung an der Streifenwunde.
func chainGraph(L float64, n int) *densGraph {
	h := L / float64(n)
	g := &densGraph{area: make([]float64, n)}
	for i := range g.area {
		g.area[i] = h
		if i > 0 {
			g.e, g.w = append(g.e, [2]int{i - 1, i}), append(g.w, 1/h)
		}
	}
	g.setDt()
	return g
}

func (g *densGraph) setDt() {
	s := make([]float64, len(g.area))
	for k, e := range g.e {
		s[e[0]] += EndoDiff * g.w[k]
		s[e[1]] += EndoDiff * g.w[k]
	}
	g.dt = math.Inf(1)
	for i, a := range g.area {
		if s[i] > 0 {
			g.dt = math.Min(g.dt, 0.3*a/s[i])
		}
	}
}

// step: ein Zeitschritt; Zellen wandern von dicht nach dünn, verklemmt nur in nicht gedeckte Gebiete.
func (g *densGraph) step(rho, buf []float64, flow bool) {
	for i := range buf {
		buf[i] = 0
	}
	for k, e := range g.e {
		i, j := e[0], e[1]
		if rho[i] < rho[j] {
			i, j = j, i
		}
		if !flow && rho[j] >= EndoCover {
			continue
		}
		f := EndoDiff * g.w[k] * (rho[i] - rho[j]) * g.dt
		buf[i] -= f
		buf[j] += f
	}
	for i := range rho {
		rho[i] += buf[i] / g.area[i]
	}
}

// EndoMapResult: Endothel nach dem Crosslinking.
type EndoMapResult struct {
	Kill             []float64 // Anteil abgestorbener Zellen je Knoten (%)
	Rho0             float64
	After, End       []float64 // Dichte gleich nach dem Schaden und am Ende (Zellen/mm²)
	Day              []float64
	Center, Thin     []float64 // Dichte im Zentrum (wie am Spiegelmikroskop) und an der dünnsten Stelle
	Open             []float64 // nicht gedeckte Fläche (mm²)
	KillThin         float64
	KillCenter       float64
	KillArea         float64 // Fläche mit mehr als 10 % Zelltod (mm²)
	LossPct          float64 // Verlust über das ganze Endothel (%)
	MinAfter, MinEnd float64
	CloseDay         float64 // Tag, an dem die Lücke geschlossen ist (0 = nie offen, −1 = bleibt offen)
	Flow             bool
	thinXY           [2]float64
}

// RunCXLEndo rechnet Zelltod und Einwandern für das behandelte Modell über days Tage.
func RunCXLEndo(m *cornea.Model, days float64) *EndoMapResult {
	pl := m.Plan
	if pl == nil || pl.Pr.EpiOn {
		return nil
	}
	c := m.Cfg.CXL
	ms := m.Mesh
	st := make([]float64, len(ms.Tris))
	for t := range st {
		st[t] = m.StromaElemUm(t)
	}
	sn := elemToNode(m, st)
	r := &EndoMapResult{Rho0: math.Max(c.EndoCellsPerMm, 300), Flow: c.EndoFlow, Kill: make([]float64, ms.N)}
	g := meshGraph(ms)
	rho := make([]float64, ms.N)
	// Messfeld im Zentrum (Spiegelmikroskop) und dünnste Stelle
	var ce []int
	thin, tot, dead := 0, 0.0, 0.0
	for i, p := range ms.XY {
		if b, ok := endoBeamAt(m, p[0], p[1], sn[i]); ok {
			r.Kill[i] = b.EndoLossPct()
		}
		rho[i] = r.Rho0 * (1 - r.Kill[i]/100)
		if math.Hypot(p[0], p[1]) < 0.5 {
			ce = append(ce, i)
		}
		if sn[i] < sn[thin] {
			thin = i
		}
		tot += g.area[i]
		dead += g.area[i] * r.Kill[i] / 100
		if r.Kill[i] > 10 {
			r.KillArea += g.area[i]
		}
	}
	mean := func(v []float64, idx []int) float64 {
		s, a := 0.0, 0.0
		for _, i := range idx {
			s, a = s+v[i]*g.area[i], a+g.area[i]
		}
		return s / a
	}
	r.thinXY = ms.XY[thin]
	r.KillThin, r.KillCenter, r.LossPct = r.Kill[thin], mean(r.Kill, ce), 100*dead/tot
	r.After = append([]float64(nil), rho...)
	open := func() (a float64) {
		for i, v := range rho {
			if v < 0.98*EndoCover {
				a += g.area[i] * (1 - v/EndoCover)
			}
		}
		return
	}
	r.MinAfter = math.Inf(1)
	for _, v := range rho {
		r.MinAfter = math.Min(r.MinAfter, v)
	}
	o0 := open()
	if o0 > 0 {
		r.CloseDay = -1
	}
	buf := make([]float64, ms.N)
	n := int(math.Ceil(days / g.dt))
	every := max(n/200, 1)
	for k := 0; k <= n; k++ {
		t := float64(k) * g.dt
		if k%every == 0 || k == n {
			r.Day, r.Center, r.Thin, r.Open = append(r.Day, t), append(r.Center, mean(rho, ce)), append(r.Thin, rho[thin]), append(r.Open, open())
		}
		if r.CloseDay < 0 && open() < 0.05*o0 {
			r.CloseDay = t
		}
		if k < n {
			g.step(rho, buf, r.Flow)
		}
	}
	r.End = rho
	r.MinEnd = math.Inf(1)
	for _, v := range rho {
		r.MinEnd = math.Min(r.MinEnd, v)
	}
	return r
}

func (r *EndoMapResult) metrics() []KV {
	last := len(r.Day) - 1
	at := func(d float64) float64 { return linInterp(r.Day, r.Center, d) }
	kv := []KV{
		{"CXL-Endothel: Zelltod an der dünnsten Stelle / im Zentrum (%)", f1(r.KillThin) + " / " + f1(r.KillCenter)},
		{"CXL-Endothel: Fläche mit über 10 % Zelltod (mm²) / Verlust des ganzen Endothels (%)", f1(r.KillArea) + " / " + f1(r.LossPct)},
		{"CXL-Endothel: zentrale Zelldichte vorher → 1 Monat → 12 Monate (Zellen/mm²)", fmt.Sprintf("%s → %s → %s  (%s %%)", f0(r.Rho0), f0(at(30)), f0(r.Center[last]), signed1(100*(r.Center[last]/r.Rho0-1)))},
		{"CXL-Endothel: kleinste Dichte nach dem Schaden → am Ende (Zellen/mm²)", f0(r.MinAfter) + " → " + f0(r.MinEnd)},
	}
	switch {
	case r.CloseDay > 0:
		kv = append(kv, KV{"CXL-Endothel: Lücke im Mosaik geschlossen nach (Tagen, Wanderung wie in Organkultur)", f1(r.CloseDay)})
	case r.CloseDay < 0:
		kv = append(kv, KV{"CXL-Endothel: Lücke im Mosaik", fmt.Sprintf("bleibt offen (%.1f mm² nach %.0f Tagen)", r.Open[last], r.Day[last])})
	}
	return kv
}

func signed1(v float64) string {
	s := f1(math.Abs(v))
	if v < 0 {
		return "−" + s
	}
	return "+" + s
}

// svg: Karten von Zelltod und Dichte, darunter der Verlauf.
func (r *EndoMapResult) svg(m *cornea.Model) string {
	hi := math.Ceil(r.Rho0/500) * 500
	mode := map[bool]string{true: "fließend", false: "verklemmt"}[r.Flow]
	mk := [][3]float64{{r.thinXY[0], r.thinXY[1], 1}}
	kmax := 10.0
	for _, v := range r.Kill {
		kmax = math.Max(kmax, math.Ceil(v/10)*10)
	}
	maps := mapsSVG(m.Mesh, []mapSpec{
		{Title: "Endothel: Zelltod durch die Bestrahlung", Vals: r.Kill, Lo: 0, Hi: kmax, Scale: scaleSeq, Unit: "%", Marks: mk},
		{Title: "Zelldichte gleich nach dem Schaden", Vals: r.After, Lo: 0, Hi: hi, Scale: scalePachy, Unit: "/mm²", Marks: mk},
		{Title: fmt.Sprintf("Zelldichte nach %.0f Tagen (%s)", r.Day[len(r.Day)-1], mode), Vals: r.End, Lo: 0, Hi: hi, Scale: scalePachy, Unit: "/mm²", Marks: mk},
	}, 3, m.Mesh.RL)
	T := r.Day[len(r.Day)-1]
	ch := newChart(720, 270, 0, T, 0, hi)
	ch.axes(ticks(0, T, 6), ticks(0, hi, 5), fmtv(0), fmtv(0), "Tage nach dem Crosslinking", "Zellen/mm²", "Endothel: Zelldichte im Zentrum und an der dünnsten Stelle ("+mode+")")
	ch.line([]float64{0, T}, []float64{EndoCover, EndoCover}, cInk2, "2 3", 1.2)
	fmt.Fprintf(&ch.b, `<text x="%.1f" y="%.1f" font-size="11" fill="%s" text-anchor="end" %s>darunter deckt das Mosaik nicht mehr (719/mm², Bhogal 2016)</text>`, 700.0, ch.Y(EndoCover)-5, cInk2, font)
	ch.line(r.Day, r.Center, cS1, "", 2.2)
	ch.line(r.Day, r.Thin, cS2, "6 3", 2.2)
	ch.legend([][3]string{{"Zentrum (Messfeld des Spiegelmikroskops)", cS1, ""}, {"dünnste Stelle", cS2, "6 3"}}, 66, 40)
	return stack(maps, ch.end())
}

// safeSVG: ab welcher Stromadicke dieses Protokoll den eingestellten Zelltod einhält und wie lange an dieser Stelle
// höchstens bestrahlt werden darf – die individuelle Fassung der pauschalen 400-µm-Regel.
func safeSVG(c cornea.CXL, pl cornea.Plan) string {
	const W, HH = 720.0, 300.0
	lo, hi := 200.0, 480.0
	mins := func(st, tol float64) float64 {
		p := cornea.NewPlan(c, pl.Pr, st)
		return math.Min(p.B.MinutesForLoss(pl.LossMax, tol), 60)
	}
	var xs, a, b, d []float64
	for st := lo; st <= hi+0.1; st += 5 {
		xs = append(xs, st)
		a = append(a, mins(st, pl.Tol))
		b = append(b, mins(st, 2*pl.Tol))
		d = append(d, mins(st, pl.Tol/2))
	}
	ymax := 60.0
	ch := newChart(W, HH, lo, hi, 0, ymax)
	ch.axes(ticks(lo, hi, 8), ticks(0, ymax, 6), fmtv(0), fmtv(0), "dünnstes Stroma bei UV-Beginn (µm)", "Bestrahlung (min)",
		fmt.Sprintf("Wie lange darf bestrahlt werden? (%s mW/cm², höchstens %s %% Zelltod am Endothel)", f1(pl.B.IrradMW), fmtv(1)(pl.LossMax)))
	// pauschale 400-µm-Regel und Protokolldauer
	ch.line([]float64{400, 400}, []float64{0, ymax}, cInk2, "2 3", 1.2)
	fmt.Fprintf(&ch.b, `<text x="%.1f" y="%.1f" font-size="11" fill="%s" %s>400-µm-Regel</text>`, ch.X(400)+5, ch.Y(ymax)+14, cInk2, font)
	ch.line([]float64{lo, hi}, []float64{pl.B.Minutes, pl.B.Minutes}, cInk2, "6 3", 1.4)
	fmt.Fprintf(&ch.b, `<text x="%.1f" y="%.1f" font-size="11" fill="%s" text-anchor="end" %s>Protokoll: %s min</text>`, W-20, ch.Y(pl.B.Minutes)-5, cInk2, font, f0(pl.B.Minutes))
	ch.line(xs, b, cS2, "3 3", 1.4)
	ch.line(xs, d, cS2, "3 3", 1.4)
	ch.line(xs, a, cS1, "", 2.4)
	// sub400-Nomogramm zum Vergleich
	var nx, ny []float64
	for st := 210.0; st <= 400; st += 10 {
		if v := cornea.Sub400Minutes(st); v > 0 {
			nx, ny = append(nx, st), append(ny, v)
		}
	}
	ch.line(nx, ny, cInk, "1 4", 1.6)
	// dieses Auge
	x := math.Max(math.Min(pl.UVStartUm, hi), lo)
	y := math.Min(pl.EndoMin, ymax)
	fmt.Fprintf(&ch.b, `<circle cx="%.1f" cy="%.1f" r="5" fill="none" stroke="%s" stroke-width="2"/><text x="%.1f" y="%.1f" font-size="11" fill="%s" %s>dieses Auge: %s µm, %s min</text>`,
		ch.X(x), ch.Y(y), cS1, ch.X(x)+9, ch.Y(y)+4, cS1, font, f0(pl.UVStartUm), f1(pl.EndoMin))
	ch.legend([][3]string{{"Höchstdauer (Standardschwelle)", cS1, ""}, {"bei halber / doppelter Schadensschwelle", cS2, "3 3"}, {"sub400-Nomogramm (Hafezi 2021)", cInk, "1 4"}}, 66, 40)
	return ch.end()
}
