// Copyright © 2026 Prof. Dr. Daniel Böhringer, Klinik für Augenheilkunde, Universitätsklinikum Freiburg.
// Alle Rechte vorbehalten. Nur für Forschung sowie Aus- und Weiterbildung, kein Medizinprodukt.

package sim

import (
	"fmt"
	"math"
	"math/rand"

	"hornhautzwilling/cornea"
	"hornhautzwilling/fem"
)

// Endothel nach dem Crosslinking, ortsaufgelöst und auf Zellebene. Aus der Stromadicke folgt an jedem Ort die
// photodynamische Dosis am Endothel und daraus die Wahrscheinlichkeit, mit der eine Zelle stirbt. Danach bewegen sich
// die überlebenden Zellen nach der Schwerpunktregel des Zellmodells (endothel.go), bis das Mosaik zur Ruhe kommt.
// Vorgegeben sind nur die Regeln der einzelnen Zelle: Schwelle EndoJam aus der Zellform, Wandergeschwindigkeit aus der
// Wunde in Organkultur und die größte Ausbreitung einer Zelle. Letztere wird als die kleinste Dichte angegeben, die
// eine geschlossene Schicht noch decken kann (EndoCoverMin, Standard 700 Zellen/mm² nach der geschlossenen Wunde bei
// Bhogal 2016); daraus folgt der Zellradius. Dass die Dichte bei teilweisem Zelltod örtlich vermindert bleibt und
// dass eine große Lücke nicht gedeckt wird, ergibt sich daraus, nicht aus einer eigenen Regel.
const endoMaxDays = 60.0

// EndoDeckung: Verhältnis von Zellradius zu Dichte, bei dem eine ungeordnete Zellschicht die Fläche gerade noch
// deckt: L = EndoDeckung / √(Dichte je mm²). Im Modell gemessen (TestEndothelDeckung); der Wert entspricht dem
// Sechseck-Ideal 620, die Unordnung des Mosaiks kostet also nichts.
const EndoDeckung = 620.0

// EndoRadiusFor: größte Ausbreitung einer Zelle (µm), damit eine Schicht der Dichte rho (Zellen/mm²) noch deckt.
func EndoRadiusFor(rho float64) float64 { return EndoDeckung / math.Sqrt(math.Max(rho, 50)) }

// EndoMapResult: Endothel nach dem Crosslinking.
type EndoMapResult struct {
	Kill             []float64 // Wahrscheinlichkeit des Zelltods je Knoten (%)
	Rho0             float64
	After, End       []float64 // Dichte gleich nach dem Schaden und in Ruhe (Zellen/mm², je Knoten)
	Day              []float64
	Center, Thin     []float64 // Dichte im Zentrum (wie am Spiegelmikroskop) und an der dünnsten Stelle
	Open             []float64 // nicht von Zellen gedeckte Fläche (mm²)
	KillThin         float64
	KillCenter       float64
	KillArea         float64 // Fläche mit mehr als 10 % Zelltod (mm²)
	LossPct          float64 // Verlust über das ganze Endothel (%)
	MinAfter, MinEnd float64
	CloseDay         float64 // Tag, an dem die Lücke geschlossen ist (0 = nie offen, −1 = noch offen)
	RestDay          float64 // Tag, an dem das Mosaik zur Ruhe kam (−1 = bewegt sich am Ende noch)
	Cells            int
	PupilMean        float64 // Dichte in der Pupille in Ruhe: Mittel und kleinster Wert
	PupilMin         float64
	OutMin           float64 // kleinste Dichte außerhalb der Pupille
	thinXY           [2]float64
	mosaic           string
}

// endoKill: Wahrscheinlichkeit des Zelltods je Knoten (%) bei einer Bestrahlung von minutes (0 = wie geplant).
func endoKill(m *cornea.Model, minutes float64) (kill, stroma []float64) {
	ms := m.Mesh
	st := make([]float64, len(ms.Tris))
	for t := range st {
		st[t] = m.StromaElemUm(t)
	}
	stroma = elemToNode(m, st)
	kill = make([]float64, ms.N)
	for i, p := range ms.XY {
		if b, ok := endoBeamAt(m, p[0], p[1], stroma[i]); ok {
			if minutes > 0 {
				b.Minutes = minutes
			}
			kill[i] = b.EndoLossPctX(m.Plan.Tol)
		}
	}
	return
}

func inPupil(c cornea.CXL, x, y float64) bool {
	return math.Hypot(x-c.PupilXMm, y-c.PupilYMm) <= c.PupilMm/2
}

// reserveOK: Bleibt bei dieser Bestrahlungsdauer die Dichte in der Pupille und außerhalb über den Vorgaben? Gerechnet
// aus dem Zelltod am Ort; das gilt, solange keine Lücke entsteht (im verklemmten Mosaik bleibt die Dichte örtlich).
func reserveOK(m *cornea.Model, minutes float64) bool {
	c := m.Cfg.CXL
	kill, _ := endoKill(m, minutes)
	for i, p := range m.Mesh.XY {
		d := c.EndoCellsPerMm * (1 - kill[i]/100)
		lim := c.EndoReserveOut
		if inPupil(c, p[0], p[1]) {
			lim = c.EndoReservePupil
		}
		if d < lim {
			return false
		}
	}
	return true
}

// ReserveMinutes: längste Bestrahlungsdauer, bei der die Reserve erhalten bleibt (min; 0 = schon vorher zu wenig).
func ReserveMinutes(m *cornea.Model) float64 {
	if !reserveOK(m, 0.01) {
		return 0
	}
	lo, hi := 0.01, 120.0
	if reserveOK(m, hi) {
		return hi
	}
	for i := 0; i < 24; i++ {
		t := (lo + hi) / 2
		if reserveOK(m, t) {
			lo = t
		} else {
			hi = t
		}
	}
	return lo
}

// RunCXLEndo rechnet Zelltod und Wanderung der Zellen, bis das Mosaik ruht (höchstens endoMaxDays).
func RunCXLEndo(m *cornea.Model) *EndoMapResult {
	pl := m.Plan
	if pl == nil || pl.Pr.EpiOn {
		return nil
	}
	c := m.Cfg.CXL
	ms := m.Mesh
	r := &EndoMapResult{Rho0: math.Max(c.EndoCellsPerMm, 300)}
	var sn []float64
	r.Kill, sn = endoKill(m, 0)
	thin := 0
	for i := range sn {
		if sn[i] < sn[thin] {
			thin = i
		}
	}
	r.thinXY = ms.XY[thin]
	r.KillThin = r.Kill[thin]

	// Mosaik über der ganzen Hornhaut (µm, Mitte der Hornhaut in der Mitte des Blatts; die Ecken sind Füllung)
	rng := rand.New(rand.NewSource(11))
	side := (2*ms.RL + 0.6) * 1000
	sh := tiledSheet(r.Rho0, side, side, rng)
	sh.L = math.Max(sh.L, EndoRadiusFor(c.EndoCoverMin)) // größte Ausbreitung einer Zelle
	a := newActiveSheet(sh)
	ox, oy := a.W/2, a.H/2
	ps := polarSampler{ms}
	mm := func(i int) (float64, float64) { return (a.x[i] - ox) / 1000, (a.y[i] - oy) / 1000 }
	inside := func(i int) bool { x, y := mm(i); return math.Hypot(x, y) < ms.RL }
	n0 := 0
	for i := range a.x {
		if inside(i) {
			n0++
		}
	}
	a.kill(func(i int) bool {
		x, y := mm(i)
		k := ps.at(r.Kill, x, y)
		return !math.IsNaN(k) && rng.Float64() < k/100
	})
	n1 := 0
	for i := range a.x {
		if inside(i) {
			n1++
		}
	}
	r.Cells, r.LossPct = n0, 100*(1-float64(n1)/float64(n0))

	// Dichte: Zellen im Umkreis von 0,25 mm
	const rad = 0.25
	dens := func(x, y, rr float64) float64 {
		n := 0
		X, Y := x*1000+ox, y*1000+oy
		u0, v0 := a.cell(X-rr*1000, Y-rr*1000)
		u1, v1 := a.cell(X+rr*1000, Y+rr*1000)
		for v := v0; v <= v1; v++ {
			for u := u0; u <= u1; u++ {
				for j := a.head[v*a.gx+u]; j >= 0; j = a.next[j] {
					if math.Hypot(a.x[j]-X, a.y[j]-Y) <= rr*1000 {
						n++
					}
				}
			}
		}
		return float64(n) / (math.Pi * rr * rr)
	}
	nodes := func() []float64 {
		a.grid()
		out := make([]float64, ms.N)
		for i, p := range ms.XY {
			out[i] = dens(p[0], p[1], rad)
		}
		return out
	}
	// gedeckte Fläche: Summe der Zellflächen, laufend nachgeführt
	area := make([]float64, len(a.x))
	for i, e := range a.geo(nil) {
		area[i] = e.area
	}
	a.area = area
	open := func() float64 { return math.Max(a.W*a.H-a.covered(), 0) / 1e6 }
	r.After = nodes()
	o0 := open()
	gap := o0 > 0.3
	if gap {
		r.CloseDay = -1
	}
	r.RestDay = -1
	rec := func(k int) {
		a.grid()
		r.Day = append(r.Day, float64(k)/EndoSweeps)
		r.Center, r.Thin, r.Open = append(r.Center, dens(0, 0, 0.5)), append(r.Thin, dens(r.thinXY[0], r.thinXY[1], rad)), append(r.Open, open())
	}
	rec(0)
	nmax := int(endoMaxDays * EndoSweeps)
	for k := 1; k <= nmax; k++ {
		moved := a.sweep(EndoJam, EndoStep)
		if k%48 == 0 || moved == 0 || k == nmax {
			rec(k)
			if r.CloseDay < 0 && open() < 0.05*o0 {
				r.CloseDay = float64(k) / EndoSweeps
			}
		}
		if moved == 0 {
			r.RestDay = float64(k) / EndoSweeps
			break
		}
	}
	r.End = nodes()
	r.MinAfter, r.MinEnd, r.PupilMin, r.OutMin = math.Inf(1), math.Inf(1), math.Inf(1), math.Inf(1)
	pn, ce := 0.0, 0.0
	nce := 0.0
	for i, p := range ms.XY {
		if math.Hypot(p[0], p[1]) > ms.RL-rad { // am Rand reicht der Zählkreis über den Limbus
			continue
		}
		r.MinAfter, r.MinEnd = math.Min(r.MinAfter, r.After[i]), math.Min(r.MinEnd, r.End[i])
		if inPupil(c, p[0], p[1]) {
			r.PupilMin = math.Min(r.PupilMin, r.End[i])
			r.PupilMean += r.End[i]
			pn++
		} else {
			r.OutMin = math.Min(r.OutMin, r.End[i])
		}
		if math.Hypot(p[0], p[1]) < 0.5 {
			ce += r.Kill[i]
			nce++
		}
	}
	if pn > 0 {
		r.PupilMean /= pn
	}
	if nce > 0 {
		r.KillCenter = ce / nce
	}
	r.KillArea = killArea(ms, r.Kill, 10)
	r.mosaic = a.windowSVG(r.thinXY[0]*1000+ox, r.thinXY[1]*1000+oy, r.Rho0)
	return r
}

// killArea: Fläche (mm²), auf der mehr als lim Prozent der Zellen sterben.
func killArea(ms *fem.Mesh, kill []float64, lim float64) (a float64) {
	for _, tr := range ms.Tris {
		p := [3][2]float64{ms.XY[tr[0]], ms.XY[tr[1]], ms.XY[tr[2]]}
		ar := math.Abs((p[1][0]-p[0][0])*(p[2][1]-p[0][1])-(p[2][0]-p[0][0])*(p[1][1]-p[0][1])) / 2
		for _, n := range tr {
			if kill[n] > lim {
				a += ar / 3
			}
		}
	}
	return
}

func (r *EndoMapResult) metrics(c cornea.CXL) []KV {
	last := len(r.Day) - 1
	at := func(d float64) float64 { return linInterp(r.Day, r.Center, math.Min(d, r.Day[last])) }
	ruhe := fmt.Sprintf("in Ruhe nach %s Tagen", f1(r.RestDay))
	if r.RestDay < 0 {
		ruhe = fmt.Sprintf("nach %.0f Tagen noch in Bewegung", r.Day[last])
	}
	kv := []KV{
		{"CXL-Endothel: Zelltod an der dünnsten Stelle / im Zentrum (%)", f1(r.KillThin) + " / " + f1(r.KillCenter)},
		{"CXL-Endothel: Fläche mit über 10 % Zelltod (mm²) / Verlust des ganzen Endothels (%)", f1(r.KillArea) + " / " + f1(r.LossPct)},
		{"CXL-Endothel: zentrale Zelldichte vorher → nach dem Schaden → in Ruhe (Zellen/mm²)", fmt.Sprintf("%s → %s → %s  (%s %%; %s)", f0(r.Rho0), f0(at(0)), f0(r.Center[last]), signed1(100*(r.Center[last]/r.Rho0-1)), ruhe)},
		{"CXL-Endothel: kleinste Dichte nach dem Schaden → in Ruhe (Zellen/mm²)", f0(r.MinAfter) + " → " + f0(r.MinEnd)},
		{fmt.Sprintf("CXL-Endothel: Dichte in der Pupille (%s mm) im Mittel / kleinster Wert; außerhalb kleinster Wert", f1(c.PupilMm)), f0(r.PupilMean) + " / " + f0(r.PupilMin) + "; " + f0(r.OutMin)},
	}
	switch {
	case r.CloseDay > 0:
		kv = append(kv, KV{"CXL-Endothel: freiliegende Descemet-Membran gedeckt nach (Tagen, Wanderung wie in Organkultur)", f1(r.CloseDay) + fmt.Sprintf("  (anfangs %s mm²)", f1(r.Open[0]))})
	case r.CloseDay < 0:
		kv = append(kv, KV{"CXL-Endothel: freiliegende Descemet-Membran (mm², auch bei größter Ausbreitung der Zellen)", fmt.Sprintf("%s → %s; das Mosaik deckt die Lücke nicht", f1(r.Open[0]), f1(r.Open[last]))})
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

// svg: Karten von Zelltod und Dichte, das Mosaik an der dünnsten Stelle und der Verlauf.
func (r *EndoMapResult) svg(m *cornea.Model) string {
	hi := math.Ceil(r.Rho0/500) * 500
	mk := [][3]float64{{r.thinXY[0], r.thinXY[1], 1}}
	kmax := 10.0
	for _, v := range r.Kill {
		kmax = math.Max(kmax, math.Ceil(v/10)*10)
	}
	T := r.Day[len(r.Day)-1]
	maps := mapsSVG(m.Mesh, []mapSpec{
		{Title: "Endothel: Zelltod durch die Bestrahlung", Vals: r.Kill, Lo: 0, Hi: kmax, Scale: scaleSeq, Unit: "%", Marks: mk},
		{Title: "Zelldichte gleich nach dem Schaden", Vals: r.After, Lo: 0, Hi: hi, Scale: scalePachy, Unit: "/mm²", Marks: mk},
		{Title: fmt.Sprintf("Zelldichte nach %s Tagen", f1(T)), Vals: r.End, Lo: 0, Hi: hi, Scale: scalePachy, Unit: "/mm²", Marks: mk},
	}, 3, m.Mesh.RL)
	T = math.Max(T, 0.5)
	ch := newChart(720, 270, 0, T, 0, hi)
	ch.axes(ticks(0, T, 6), ticks(0, hi, 5), fmtv(map[bool]int{true: 0, false: 1}[T >= 6]), fmtv(0), "Tage nach dem Crosslinking", "Zellen/mm²", fmt.Sprintf("Endothel auf Zellebene (%d Zellen): Dichte im Zentrum und an der dünnsten Stelle", r.Cells))
	ch.line(r.Day, r.Center, cS1, "", 2.2)
	ch.line(r.Day, r.Thin, cS2, "6 3", 2.2)
	ch.legend([][3]string{{"Zentrum (Messfeld des Spiegelmikroskops)", cS1, ""}, {"dünnste Stelle", cS2, "6 3"}}, 66, hiLegendY(r))
	return stack(maps, r.mosaic, ch.end())
}

// hiLegendY: Legende dorthin, wo die Kurven nicht sind.
func hiLegendY(r *EndoMapResult) float64 {
	if r.Center[len(r.Center)-1] > 0.6*math.Ceil(r.Rho0/500)*500 {
		return 200
	}
	return 40
}

// safeSVG: ab welcher Stromadicke dieses Protokoll den eingestellten Zelltod einhält und wie lange an dieser Stelle
// höchstens bestrahlt werden darf – die individuelle Fassung der pauschalen 400-µm-Regel.
func safeSVG(c cornea.CXL, pl cornea.Plan) string {
	const W, HH = 720.0, 300.0
	if !pl.Swollen {
		c.SoakUm = 0 // die Achse zeigt schon die Dicke bei UV-Beginn
	}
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
	tx, ty, anchor := ch.X(x)+9, ch.Y(y)+4, "start"
	if x > lo+0.6*(hi-lo) { // rechts ist kein Platz für die Schrift
		tx, ty, anchor = ch.X(x)-4, ch.Y(y)+52, "end"
	}
	fmt.Fprintf(&ch.b, `<circle cx="%.1f" cy="%.1f" r="5" fill="none" stroke="%s" stroke-width="2"/><text x="%.1f" y="%.1f" font-size="11" fill="%s" text-anchor="%s" %s>dieses Auge: %s µm, %s min</text>`,
		ch.X(x), ch.Y(y), cS1, tx, ty, cS1, anchor, font, f0(pl.UVStartUm), f1(pl.EndoMin))
	ch.legend([][3]string{{"Höchstdauer (Standardschwelle)", cS1, ""}, {"bei halber / doppelter Schadensschwelle", cS2, "3 3"}, {"sub400-Nomogramm (Hafezi 2021)", cInk, "1 4"}}, 66, 40)
	return ch.end()
}
