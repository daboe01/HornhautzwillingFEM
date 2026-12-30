// Copyright © 2026 Prof. Dr. Daniel Böhringer, Klinik für Augenheilkunde, Universitätsklinikum Freiburg.
// Alle Rechte vorbehalten. Nur für Forschung sowie Aus- und Weiterbildung, kein Medizinprodukt.

package sim

import (
	"errors"
	"fmt"
	"math"
	"math/rand"
	"runtime"
	"sort"
	"sync"

	"hornhautzwilling/cornea"
)

// Beurteilung eines Endothelfotos aus angeklickten Zellmitten. Verglichen wird nicht mit festen Grenzwerten, sondern mit
// Mosaiken des Zellmodells (endothel.go) in bekanntem Zustand. Sie durchlaufen dieselbe Messung wie das Foto: Ausschnitt
// gleicher Form und Zellzahl, geklickt wird die Mitte der sichtbaren Zelle, dazu derselbe Klickfehler und dieselbe
// Auswertung. Randeffekte und Klickfehler wirken deshalb auf beiden Seiten gleich. Gebraucht wird nur die Form; der
// Maßstab geht allein in die Dichte ein.

// MosaicRequest: Zellmitten in Bildpunkten.
type MosaicRequest struct {
	Points  [][2]float64 `json:"points"`
	UmPerPx float64      `json:"umPerPx"` // 0 = unbekannt, dann keine Dichte
	ClickPx float64      `json:"clickPx"` // Klickfehler je Achse (Bildpunkte), 0 = nicht gemessen
}

// MosaicCell: Zelle für die Anzeige. Class: rand, normal, versetzt, gross
type MosaicCell struct {
	Class string       `json:"class"`
	Nb    int          `json:"nb"`
	Poly  [][2]float64 `json:"poly"`
}

// MosaicResult: Zustand gemäß Zellmodell.
type MosaicResult struct {
	State     string       `json:"state"` // fliessend, eingerastet, ausgeglichen (beides möglich), bewegung, unklar, fremd
	Title     string       `json:"title"`
	Weights   [3]float64   `json:"weights"` // fließend, eingerastet, in Bewegung
	Fit       float64      `json:"fit"`     // Wahrscheinlichkeit einer so großen Abweichung vom besten Modellzustand
	N         int          `json:"n"`
	Used      int          `json:"used"`
	ClickRel  float64      `json:"clickRel"` // Klickfehler ÷ √Fläche
	Table     [][5]string  `json:"table"`    // Kennzahl, Foto, fließend, eingerastet, in Bewegung
	Density   float64      `json:"density"`  // Zellen/mm², 0 = ohne Maßstab
	DensityCI [2]float64   `json:"densityCi"`
	Reserve   float64      `json:"reserve"` // noch möglicher Verlust bis zur Deckungsgrenze (%)
	LossLo    float64      `json:"lossLo"`  // in Bewegung: dazu passender frischer Zellverlust (%)
	LossHi    float64      `json:"lossHi"`
	Text      []string     `json:"text"`
	Warnings  []string     `json:"warnings"`
	Cells     []MosaicCell `json:"cells"`
}

// countErr: Zählfehler. click: Klickfehler je Achse ÷ √Fläche (5 % sind rund 1 µm bei 2700 Zellen/mm²), miss: Anteil
// übersehener, twice: Anteil doppelt markierter Zellen.
type countErr struct{ click, miss, twice float64 }

// handErr: gemessene Zählfehler der Routine (zwei Handzählungen derselben 96 Bilder der Hornhautbank)
var handErr = countErr{0.083, 0.098, 0.044}

// errRange: Über diese Zählfehler wird gemittelt, von sorgfältig bis zur Routine. Ein gemessener Klickfehler ersetzt click.
var errRange = []countErr{{0.03, 0, 0}, {0.055, 0.05, 0.02}, handErr}

const (
	mosFlow = iota
	mosRest
	mosMove
)

type mosRef struct {
	kind   int
	loss   float64
	px, py []float64 // rechnende Punkte des Modells (nur zum Zeichnen)
	x, y   []float64 // Mitten der sichtbaren Zellen, Zellfläche im Mittel 1
	T      float64   // Kantenlänge (periodisch)
}

var (
	mosOnce sync.Once
	mosRefs []mosRef
)

// PrepareMosaic rechnet die Vergleichsmosaike im Voraus, sonst wartet die erste Auswertung einige Sekunden.
func PrepareMosaic() { references() }

// refSheet: Mosaik in bekanntem Zustand. kind mosFlow: v freie Schritte nach der Ruhe; mosRest: ruhend mit Schwelle v (0 =
// EndoJam); mosMove: Anteil v frisch verloren.
func refSheet(kind int, v float64, n int, rng *rand.Rand) mosRef {
	jam := EndoJam
	if kind == mosRest && v > 0 {
		jam = v
	}
	return refFrom(mosBase(jam, n, rng), kind, v, rng)
}

func mosBase(jam float64, n int, rng *rand.Rand) *endoSheet {
	const rho = 2700.0
	W := math.Sqrt(float64(n) / rho * 1e6)
	return restSheet(rho, W, W, jam, rng)
}

// refFrom: wie refSheet, aus einem ruhenden Mosaik, das selbst unverändert bleibt.
func refFrom(base *endoSheet, kind int, v float64, rng *rand.Rand) mosRef {
	s := &endoSheet{W: base.W, H: base.H, x: append([]float64{}, base.x...), y: append([]float64{}, base.y...)}
	s.L = 80 // die Nachbarn haben Lücken schon gedeckt
	switch kind {
	case mosFlow:
		for k := 0; k < int(v); k++ {
			s.sweep(0, EndoStep)
		}
	case mosMove:
		s.keep(func(int) bool { return rng.Float64() >= v })
	}
	px, py := append([]float64{}, s.x...), append([]float64{}, s.y...)
	s.sweep(0, 1) // sichtbar ist die Mitte der Zelle, nicht der rechnende Punkt
	k := math.Sqrt(float64(len(s.x))) / s.W
	r := mosRef{kind: kind, loss: v, T: s.W * k}
	for i := range s.x {
		r.x, r.y = append(r.x, s.x[i]*k), append(r.y, s.y[i]*k)
		r.px, r.py = append(r.px, px[i]*k), append(r.py, py[i]*k)
	}
	return r
}

func references() []mosRef {
	mosOnce.Do(func() {
		rng := rand.New(rand.NewSource(100))
		const n = 1800
		add := func(b *endoSheet, kind int, v float64) { mosRefs = append(mosRefs, refFrom(b, kind, v, rng)) }
		base := mosBase(EndoJam, n, rng)
		add(base, mosRest, EndoJam) // steht vorn: Vergleich für „versetzte“ Zellen
		// Wirkliche Hornhäute unterscheiden sich stärker als Ausschnitte eines Mosaiks; deshalb mehrere Schwellen
		for _, v := range []float64{0.006, 0.03, 0.045} {
			add(mosBase(v, n, rng), mosRest, v)
		}
		for _, v := range []float64{50, 150} {
			add(base, mosFlow, v)
		}
		for _, v := range []float64{.1, .2, .3, .4, .5, .6} {
			add(base, mosMove, v)
		}
	})
	return mosRefs
}

func inHull(H [][2]float64, x, y float64) bool {
	for a, P := range H {
		Q := H[(a+1)%len(H)]
		if (Q[0]-P[0])*(y-P[1])-(Q[1]-P[1])*(x-P[0]) < 0 {
			return false
		}
	}
	return true
}

// window: Ausschnitt in der Form H (Zellfläche 1, um null) an zufälliger Stelle und Drehung, mit Zählfehlern e
func (r *mosRef) window(H [][2]float64, rad float64, e countErr, rng *rand.Rand) (X, Y []float64) {
	x0, y0 := rng.Float64()*r.T, rng.Float64()*r.T
	sn, cs := math.Sincos(rng.Float64() * 2 * math.Pi)
	for i := range r.x {
		for a := math.Ceil((x0 - rad - r.x[i]) / r.T); r.x[i]+a*r.T < x0+rad; a++ {
			for b := math.Ceil((y0 - rad - r.y[i]) / r.T); r.y[i]+b*r.T < y0+rad; b++ {
				dx, dy := r.x[i]+a*r.T-x0, r.y[i]+b*r.T-y0
				if u, v := cs*dx+sn*dy, cs*dy-sn*dx; inHull(H, u, v) {
					if rng.Float64() < e.miss {
						continue
					}
					u, v = u+rng.NormFloat64()*e.click, v+rng.NormFloat64()*e.click
					X, Y = append(X, u), append(Y, v)
					if rng.Float64() < e.twice {
						d := 0.3 + 0.3*rng.Float64()
						s, c := math.Sincos(rng.Float64() * 2 * math.Pi)
						X, Y = append(X, u+d*c), append(Y, v+d*s)
					}
				}
			}
		}
	}
	return
}

func (s mosStat) vec() [4]float64 { return [4]float64{s.Q, s.Hex, s.CV, s.Off} }

// AnalyzeMosaic beurteilt angeklickte Zellmitten.
func AnalyzeMosaic(q MosaicRequest) (*MosaicResult, error) {
	n := len(q.Points)
	if n < 40 {
		return nil, fmt.Errorf("mindestens 40 Zellen anklicken (bisher %d); besser sind 100 zusammenhängende", n)
	}
	if n > 2000 {
		return nil, errors.New("höchstens 2000 Zellen")
	}
	ok := func(v, hi float64) bool { return v >= 0 && v <= hi } // NaN fällt durch
	if !ok(q.UmPerPx, 1000) || !ok(q.ClickPx, 1e4) {
		return nil, errors.New("Maßstab oder Klickfehler unzulässig")
	}
	x, y := make([]float64, n), make([]float64, n)
	for i, p := range q.Points {
		if !ok(math.Abs(p[0]), 1e6) || !ok(math.Abs(p[1]), 1e6) {
			return nil, errors.New("Punkt außerhalb des Bildes")
		}
		x[i], y[i] = p[0], p[1]
	}
	C := openMosaic(x, y)
	st := statOf(C)
	if st.N < 20 {
		return nil, fmt.Errorf("nur %d Zellen liegen vollständig im Inneren; bitte eine zusammenhängende, möglichst runde Fläche anklicken", st.N)
	}
	r := &MosaicResult{N: n, Used: st.N, Warnings: []string{}}
	l := math.Sqrt(st.Area)
	r.ClickRel = q.ClickPx / l
	errs := append([]countErr{}, errRange...)
	if q.ClickPx > 0 {
		for i := range errs {
			errs[i].click = r.ClickRel
		}
	} else {
		r.Warnings = append(r.Warnings, "Klickfehler nicht gemessen: gerechnet mit 3 bis 8 % des Zellabstands. „Klickfehler messen“ macht das Ergebnis genauer.")
	}
	if r.ClickRel > 0.15 {
		return nil, fmt.Errorf("Klickfehler %.0f %% des Zellabstands: zu ungenau für eine Aussage. Bitte stärker vergrößern", 100*r.ClickRel)
	}
	near := 0
	for i := range x {
		for j := 0; j < i; j++ {
			if math.Hypot(x[i]-x[j], y[i]-y[j]) < 0.35*l {
				near++
			}
		}
	}
	if near > 0 {
		r.Warnings = append(r.Warnings, fmt.Sprintf("%d Punktpaar(e) liegen sehr dicht beieinander: vermutlich doppelt geklickt.", near))
	}
	big := 0
	for _, c := range C {
		if c.ok && c.big {
			big++
		}
	}
	if big > 0 {
		r.Warnings = append(r.Warnings, fmt.Sprintf("%d auffallend große Gebiete (gelb) zählen nicht mit: vergessene Zelle, Gutta oder Lücke.", big))
	}
	if st.N < 60 {
		r.Warnings = append(r.Warnings, fmt.Sprintf("Nur %d auswertbare Zellen; ab etwa 100 wird die Aussage sicherer.", st.N))
	}

	// Vergleichsmosaike im gleichen Ausschnitt
	H := hull(x, y)
	mx, my := 0.0, 0.0
	for _, p := range H {
		mx, my = mx+p[0]/float64(len(H)), my+p[1]/float64(len(H))
	}
	rad := 0.0
	for i, p := range H {
		H[i] = [2]float64{(p[0] - mx) / l, (p[1] - my) / l}
		rad = math.Max(rad, math.Hypot(H[i][0], H[i][1]))
	}
	const M = 64
	base := references()
	var refs []mosRef // jeder Zustand mit jedem in Frage kommenden Zählfehler
	var es []countErr
	for _, e := range errs {
		for _, b := range base {
			refs, es = append(refs, b), append(es, e)
		}
	}
	type sum struct {
		m    [4]float64
		s    [4][4]float64
		area float64 // Streuung der mittleren Zellfläche zwischen Ausschnitten (Anteil)
	}
	S := make([]sum, len(refs))
	var wg sync.WaitGroup
	lim := make(chan bool, runtime.NumCPU())
	for i := range refs {
		wg.Add(1)
		lim <- true
		go func(i int) {
			defer func() { <-lim; wg.Done() }()
			rng := rand.New(rand.NewSource(int64(i + 1)))
			var V [][4]float64
			a1, a2 := 0.0, 0.0
			for k := 0; k < M; k++ {
				X, Y := refs[i].window(H, rad, es[i], rng)
				c := openMosaic(X, Y)
				t := statOf(c)
				if t.N < 5 {
					continue
				}
				V = append(V, t.vec())
				a1, a2 = a1+t.Area, a2+t.Area*t.Area
			}
			if k := float64(len(V)); k > 0 {
				S[i].area = math.Sqrt(math.Max(a2*k/a1/a1-1, 0))
			}
			for _, v := range V {
				for a := range v {
					S[i].m[a] += v[a] / float64(len(V))
				}
			}
			for _, v := range V {
				for a := range v {
					for b := range v {
						S[i].s[a][b] += (v[a] - S[i].m[a]) * (v[b] - S[i].m[b]) / float64(max(len(V)-1, 1))
					}
				}
			}
		}(i)
	}
	wg.Wait()
	z := st.vec()
	D, ll := make([]float64, len(refs)), make([]float64, len(refs))
	best := 0
	for i := range refs {
		// etwas verbreitert: Schätzfehler der Vergleichsgruppen und Stufen zwischen den Zuständen
		var c [4][4]float64
		for a := range c {
			for b := range c {
				c[a][b] = 1.1 * S[i].s[a][b]
			}
			c[a][a] += [4]float64{1e-5, 1e-4, 1e-4, 1e-6}[a]
		}
		d, det := mahal(c, z, S[i].m)
		D[i], ll[i] = d, -0.5*(d+math.Log(det))
		if d < D[best] {
			best = i
		}
	}
	r.Fit = math.Exp(-D[best]/2) * (1 + D[best]/2) // Chi-Quadrat, 4 Freiheitsgrade
	r.ClickRel = es[best].click
	hi := math.Inf(-1)
	for _, v := range ll {
		hi = math.Max(hi, v)
	}
	var cnt [3]float64
	for _, f := range refs {
		cnt[f.kind]++
	}
	W, tot := make([]float64, len(refs)), 0.0
	for i, f := range refs { // gleiche Vorannahme je Zustand
		W[i] = math.Exp(ll[i]-hi) / cnt[f.kind]
		tot += W[i]
	}
	for i, f := range refs {
		W[i] /= tot
		r.Weights[f.kind] += W[i]
	}
	r.LossLo, r.LossHi = 100, 0
	for i, f := range refs {
		if f.kind == mosMove && W[i] > 0.05*r.Weights[mosMove] {
			r.LossLo, r.LossHi = math.Min(r.LossLo, 100*f.loss), math.Max(r.LossHi, 100*f.loss)
		}
	}
	switch {
	case r.Fit < 0.001:
		r.State, r.Title = "fremd", "Passt zu keinem Zustand des Zellmodells"
	case r.Weights[mosFlow] >= 0.9:
		r.State, r.Title = "fliessend", "Fließend: Das Mosaik ist ausgeglichen"
	case r.Weights[mosRest] >= 0.9:
		r.State, r.Title = "eingerastet", "Eingerastet: Das Mosaik ruht"
	case r.Weights[mosMove] >= 0.9:
		r.State, r.Title = "bewegung", "In Bewegung: Das Mosaik ist gestört und noch nicht zur Ruhe gekommen"
	case r.Weights[mosFlow]+r.Weights[mosRest] >= 0.9:
		r.State, r.Title = "ausgeglichen", "Ausgeglichen: fließend oder eingerastet, am Foto nicht zu trennen"
	default:
		r.State, r.Title = "unklar", "Nicht eindeutig: Das Foto passt zu mehreren Zuständen"
	}
	if r.State != "bewegung" {
		r.LossLo, r.LossHi = 0, 0
	}

	span := func(kind, a int, f float64, d int) string {
		lo, hi := math.Inf(1), math.Inf(-1)
		for i := range refs {
			if refs[i].kind == kind && es[i] == es[best] {
				lo, hi = math.Min(lo, f*S[i].m[a]), math.Max(hi, f*S[i].m[a])
			}
		}
		if fmtv(d)(lo) == fmtv(d)(hi) {
			return fmtv(d)(lo)
		}
		return fmtv(d)(lo) + "–" + fmtv(d)(hi)
	}
	for a, t := range []struct {
		n string
		f float64
		d int
	}{{"Sechsecke (%)", 100, 0}, {"Streuung der Zellfläche (%)", 100, 0}, {"Umfang/√Fläche", 1, 2}, {"Versatz der Mitte (% von √Fläche)", 100, 1}} {
		k := []int{1, 2, 0, 3}[a]
		r.Table = append(r.Table, [5]string{t.n, fmtv(t.d)(t.f * z[k]), span(mosFlow, k, t.f, t.d), span(mosRest, k, t.f, t.d), span(mosMove, k, t.f, t.d)})
	}

	// Anzeige: „versetzt“ sind Zellen, deren Mitte weiter verschoben ist als bei 99 % der Zellen eines ruhenden Mosaiks
	// ohne vergessene und doppelte Zellen (die lägen sonst selbst über der Grenze und höben sie an)
	lim99 := math.Inf(1)
	var offs []float64
	rng := rand.New(rand.NewSource(1))
	for k := 0; k < M; k++ {
		for _, c := range openMosaic(base[0].window(H, rad, countErr{click: es[best].click}, rng)) {
			if c.ok && !c.big {
				offs = append(offs, c.off)
			}
		}
	}
	if len(offs) > 0 {
		sort.Float64s(offs)
		lim99 = offs[int(0.99*float64(len(offs)-1))]
	}
	moved := 0
	for _, c := range C {
		m := MosaicCell{Class: "normal", Nb: c.nb, Poly: c.poly}
		switch {
		case !c.ok:
			m.Class = "rand"
		case c.big:
			m.Class = "gross"
		case c.off > lim99:
			m.Class = "versetzt"
			moved++
		}
		r.Cells = append(r.Cells, m)
	}
	r.text(st, moved)
	if q.UmPerPx > 0 {
		r.density(st, q.UmPerPx, S[best].area)
	}
	return r, nil
}

func (r *MosaicResult) text(st mosStat, moved int) {
	add := func(f string, a ...interface{}) { r.Text = append(r.Text, fmt.Sprintf(f, a...)) }
	switch r.State {
	case "fliessend":
		add("Die Zellen sind so gleichmäßig, wie es im Modell nur entsteht, wenn sie sich frei gegeneinander verschieben konnten.")
		add("Folge im Modell: Nur wenn die Zellen auch weiter wandern, verteilt sich ein örtlicher Zellverlust über die Fläche. Ob sie das tun, zeigt das Foto nicht.")
	case "eingerastet":
		add("Die Zellform entspricht dem ruhenden Mosaik des Modells: Kleine Verschiebungen gleichen sich nicht mehr aus.")
		add("Folge im Modell: Ein örtlicher Zellverlust bleibt örtlich. Eine Zählung an dieser Stelle kann einen Schaden daneben übersehen.")
		add("Ein früherer, inzwischen beruhigter Zellverlust ist an der Form nicht zu erkennen, nur an der Dichte.")
	case "ausgeglichen":
		add("Die Zellen sind geordnet; für einen frischen, verstreuten Zellverlust spricht nichts. Ein ruhendes und ein fließendes Mosaik sehen bei dieser Zellzahl und diesen Zählfehlern gleich aus.")
		add("Ob eine Zählung an dieser Stelle für die Umgebung steht, bleibt damit offen. Ein früherer, beruhigter Zellverlust ist nur an der Dichte zu erkennen.")
		add("Mehr Zellen, keine vergessenen Zellen und ein kleinerer Klickfehler können die beiden trennen.")
	case "bewegung":
		if r.LossLo == r.LossHi {
			add("Die Unordnung entspricht im Modell einem frischen, verstreuten Zellverlust von etwa %.0f %%, der noch nicht ausgeglichen ist.", r.LossLo)
		} else {
			add("Die Unordnung entspricht im Modell einem frischen, verstreuten Zellverlust von etwa %.0f bis %.0f %%, der noch nicht ausgeglichen ist.", r.LossLo, r.LossHi)
		}
		add("Andere Ursachen ungleicher Zellen (z. B. Kontaktlinsen, Diabetes, Guttae) kennt das Modell nicht; sie sehen in dieser Auswertung gleich aus.")
	case "fremd":
		add("Die Zellform weicht stärker ab, als Zellzahl und Zählfehler erklären. Bitte die Punkte prüfen (vergessene oder doppelte Zellen, schräge Aufnahme). Sonst folgt dieses Endothel nicht den Regeln des Modells.")
	default:
		add("Mehr Zellen, keine vergessenen Zellen und ein kleinerer Klickfehler können die Zustände trennen.")
	}
	add("%d von %d ausgewerteten Zellen liegen weiter neben ihrem Schwerpunkt als 99 %% der Zellen eines ruhenden Mosaiks (rot); in Ruhe wären es etwa %.0f.", moved, st.N, 0.01*float64(st.N))
}

func (r *MosaicResult) density(st mosStat, um, spread float64) {
	a := st.Area * um * um
	r.Density = 1e6 / a
	// so weit streuen im Modell Ausschnitte dieser Größe aus demselben Endothel (Zustand mit der besten Anpassung)
	e := 1.96 * spread
	r.DensityCI = [2]float64{r.Density / (1 + e), r.Density / math.Max(1-e, 0.1)}
	c := cornea.Default().CXL
	r.Reserve = 100 * math.Max(1-c.EndoCoverMin/r.Density, 0)
	g := ""
	switch d := r.Density; {
	case d < c.EndoCoverMin:
		g = fmt.Sprintf("unter der Deckungsgrenze des Modells (%.0f/mm²): Die Zellen können die Fläche nicht mehr schließen", c.EndoCoverMin)
	case d < c.EndoReserveOut:
		g = fmt.Sprintf("kleine Reserve, unter der im Zwilling gesetzten Mindestdichte außerhalb der Pupille (%.0f/mm²)", c.EndoReserveOut)
	case d < c.EndoReservePupil:
		g = fmt.Sprintf("verminderte Reserve, unter der im Zwilling gesetzten Mindestdichte in der Pupille (%.0f/mm²)", c.EndoReservePupil)
	default:
		g = fmt.Sprintf("gute Reserve, über der im Zwilling gesetzten Mindestdichte in der Pupille (%.0f/mm²)", c.EndoReservePupil)
	}
	r.Text = append(r.Text, fmt.Sprintf("Dichte in diesem Ausschnitt %.0f/mm² (andere Stellen desselben Endothels im Modell %.0f bis %.0f): %s.", r.Density, r.DensityCI[0], r.DensityCI[1], g))
	if r.Reserve > 0 {
		r.Text = append(r.Text, fmt.Sprintf("Bis zur Deckungsgrenze von %.0f/mm² könnten im Modell noch %.0f %% der Zellen ausfallen. Die Pumpleistung ist darin nicht berücksichtigt.", c.EndoCoverMin, r.Reserve))
	}
}

// mahal: quadrierter Abstand nach Mahalanobis und Determinante (Cholesky)
func mahal(c [4][4]float64, z, m [4]float64) (d, det float64) {
	var L [4][4]float64
	var u [4]float64
	det = 1
	for i := range c {
		for j := 0; j <= i; j++ {
			s := c[i][j]
			for k := 0; k < j; k++ {
				s -= L[i][k] * L[j][k]
			}
			if i == j {
				L[i][i] = math.Sqrt(math.Max(s, 1e-12))
				det *= L[i][i] * L[i][i]
			} else {
				L[i][j] = s / L[j][j]
			}
		}
		s := z[i] - m[i]
		for k := 0; k < i; k++ {
			s -= L[i][k] * u[k]
		}
		u[i] = s / L[i][i]
		d += u[i] * u[i]
	}
	return
}

// MosaicExample: künstliches Foto in bekanntem Zustand (für Probelauf und Tests), Zellmitten in Bildpunkten.
// Rückgabe: Zellgrenzen zum Zeichnen, Mitten der Zellen im Inneren, Maßstab (µm je Bildpunkt), Klickfehler (Bildpunkte),
// Bildgröße.
func MosaicExample(state string, seed int64) (cells [][][2]float64, pts [][2]float64, um, click, width, height float64) {
	rng := rand.New(rand.NewSource(seed))
	kind, v, rho, n := mosRest, 0.0, 2400.0, 500
	switch state {
	case "fliessend":
		kind, v = mosFlow, 150
	case "bewegung":
		kind, v, rho, n = mosMove, 0.55, 1400, 900 // auch nach dem Verlust größer als der Bildausschnitt
	}
	r := refSheet(kind, v, n, rng)
	const w, h = 14.0, 10.5 // Bildausschnitt in Zellabständen
	um = 0.5
	k := math.Sqrt(1e6/rho) / um
	width, height, click = w*k, h*k, 0.04*k
	var X, Y []float64
	for i := range r.x {
		if r.px[i] < w+4 && r.py[i] < h+4 {
			X, Y = append(X, (r.px[i]-2)*k), append(Y, (r.py[i]-2)*k)
		}
		if u, v := (r.x[i]-2)*k+click*rng.NormFloat64(), (r.y[i]-2)*k+click*rng.NormFloat64(); u > 0.3*k && v > 0.3*k && u < (w-0.3)*k && v < (h-0.3)*k {
			pts = append(pts, [2]float64{u, v})
		}
	}
	for _, c := range openMosaic(X, Y) {
		if len(c.poly) > 2 {
			cells = append(cells, c.poly)
		}
	}
	return
}

// mosCell: Voronoi-Gebiet eines angeklickten Zentroids. Längen in der Einheit der Punkte.
type mosCell struct {
	area, peri, off float64 // off: Abstand Punkt–Schwerpunkt ÷ √Fläche
	nb              int
	ok              bool // vollständig umschlossen, zählt mit
	big             bool // auffallend groß: Zelle vergessen oder Lücke
	poly            [][2]float64
}

func hull(x, y []float64) [][2]float64 {
	id := make([]int, len(x))
	for i := range id {
		id[i] = i
	}
	sort.Slice(id, func(a, b int) bool {
		return x[id[a]] < x[id[b]] || x[id[a]] == x[id[b]] && y[id[a]] < y[id[b]]
	})
	var h [][2]float64
	for pass := 0; pass < 2; pass++ {
		n0 := len(h)
		for k := range id {
			i := id[k]
			if pass == 1 {
				i = id[len(id)-1-k]
			}
			p := [2]float64{x[i], y[i]}
			for len(h)-n0 >= 2 {
				a, b := h[len(h)-2], h[len(h)-1]
				if (b[0]-a[0])*(p[1]-a[1])-(b[1]-a[1])*(p[0]-a[0]) > 0 {
					break
				}
				h = h[:len(h)-1]
			}
			h = append(h, p)
		}
		h = h[:len(h)-1]
	}
	return h
}

// openMosaic: Voronoi-Gebiete ohne periodischen Rand. Randzellen (Ecken außerhalb der angeklickten Fläche) zählen nicht.
func openMosaic(x, y []float64) []mosCell {
	n := len(x)
	out := make([]mosCell, n)
	if n < 4 {
		return out
	}
	H := hull(x, y)
	A := 0.0
	for i, p := range H {
		q := H[(i+1)%len(H)]
		A += (p[0]*q[1] - q[0]*p[1]) / 2
	}
	if A <= 0 {
		return out
	}
	s := math.Sqrt(A / float64(n))
	B := 5 * s
	type nbr struct{ dx, dy, d float64 }
	var N []nbr
	near := func(i int, r float64) {
		N = N[:0]
		for j := range x {
			dx, dy := x[j]-x[i], y[j]-y[i]
			if d := dx*dx + dy*dy; j != i && d < r*r && d > 0 {
				N = append(N, nbr{dx, dy, d})
				for k := len(N) - 1; k > 0 && N[k].d < N[k-1].d; k-- {
					N[k], N[k-1] = N[k-1], N[k]
				}
			}
		}
	}
	p, q := make([][3]float64, 0, 64), make([][3]float64, 0, 64)
	for i := range x {
		R := 4 * s // die nächsten rund 50 Nachbarn genügen fast immer
	again:
		near(i, R)
		p = append(p[:0], [][3]float64{{-B, -B, -1}, {B, -B, -1}, {B, B, -1}, {-B, B, -1}}...)
		for id, m := range N {
			mx := 0.0
			for _, v := range p {
				mx = math.Max(mx, v[0]*v[0]+v[1]*v[1])
			}
			if m.d > 4*mx {
				break
			}
			q = q[:0]
			h := m.d / 2
			for k, v := range p {
				w := p[(k+1)%len(p)]
				f, g := v[0]*m.dx+v[1]*m.dy-h, w[0]*m.dx+w[1]*m.dy-h
				t := 0.0
				if f != g {
					t = f / (f - g)
				}
				if f <= 0 {
					q = append(q, v)
					if g > 0 {
						q = append(q, [3]float64{v[0] + t*(w[0]-v[0]), v[1] + t*(w[1]-v[1]), float64(id)})
					}
				} else if g <= 0 {
					q = append(q, [3]float64{v[0] + t*(w[0]-v[0]), v[1] + t*(w[1]-v[1]), v[2]})
				}
			}
			p, q = q, p
		}
		if R < 3*B {
			mx, open := 0.0, false
			for _, v := range p {
				open = open || v[2] < 0
				mx = math.Max(mx, v[0]*v[0]+v[1]*v[1])
			}
			if 4*mx > R*R && !open { // offene Randzellen zählen ohnehin nicht
				R = 3 * B
				goto again
			}
		}
		c := &out[i]
		c.ok = len(p) > 2
		cx, cy := 0.0, 0.0
		for k, v := range p {
			u := p[(k+1)%len(p)]
			l, cr := math.Hypot(u[0]-v[0], u[1]-v[1]), v[0]*u[1]-u[0]*v[1]
			c.area += cr / 2
			c.peri += l
			cx += (v[0] + u[0]) * cr / 6
			cy += (v[1] + u[1]) * cr / 6
			if v[2] < 0 {
				c.ok = false
			} else if l > 1e-9*s {
				c.nb++
			}
			c.poly = append(c.poly, [2]float64{x[i] + v[0], y[i] + v[1]})
			for a, P := range H {
				Q := H[(a+1)%len(H)]
				if (Q[0]-P[0])*(y[i]+v[1]-P[1])-(Q[1]-P[1])*(x[i]+v[0]-P[0]) < 0 {
					c.ok = false
				}
			}
		}
		if c.area > 0 {
			c.off = math.Hypot(cx, cy) / math.Pow(c.area, 1.5)
		}
	}
	var a []float64
	for _, c := range out {
		if c.ok {
			a = append(a, c.area)
		}
	}
	if len(a) > 0 {
		sort.Float64s(a)
		for i := range out {
			out[i].big = out[i].area > 3.5*a[len(a)/2]
		}
	}
	return out
}

// mosStat: Formkennzahlen der mitzählenden Zellen
type mosStat struct {
	N                           int
	Q, Hex, CV, Off, Over, Area float64 // Umfang/√Fläche, Sechsecke, Flächenstreuung, mittlerer Versatz, Anteil über der Schwelle
}

func statOf(C []mosCell) (s mosStat) {
	var a2 float64
	for _, c := range C {
		if !c.ok || c.big {
			continue
		}
		s.N++
		s.Q += c.peri / math.Sqrt(c.area)
		s.Area += c.area
		a2 += c.area * c.area
		s.Off += c.off
		if c.nb == 6 {
			s.Hex++
		}
		if c.off > EndoJam {
			s.Over++
		}
	}
	if n := float64(s.N); s.N > 0 {
		s.Q, s.Hex, s.Off, s.Over, s.Area = s.Q/n, s.Hex/n, s.Off/n, s.Over/n, s.Area/n
		s.CV = math.Sqrt(math.Max(a2/n/s.Area/s.Area-1, 0))
	}
	return
}
