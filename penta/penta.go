// Copyright © 2026 Prof. Dr. Daniel Böhringer, Klinik für Augenheilkunde, Universitätsklinikum Freiburg.
// Alle Rechte vorbehalten. Nur für Forschung sowie Aus- und Weiterbildung, kein Medizinprodukt.

package penta

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"strings"
)

// Map: eine zurückgerechnete Karte
type Map struct {
	Name     string  `json:"name"`
	OK       bool    `json:"ok"`
	Reason   string  `json:"reason"`   // warum nicht verwendbar
	StepUm   float64 `json:"stepUm"`   // µm je Farbstufe
	Numbers  int     `json:"numbers"`  // aufgedruckte Zahlen, die zu den Farben passen
	Checked  int     `json:"checked"`  // geprüfte Zahlen
	DevUm    float64 `json:"devUm"`    // Streuung der gelesenen Karte gegen die aufgedruckten Zahlen
	Overflow float64 `json:"overflow"` // Anteil jenseits der Farbskala im Umkreis von 2,5 mm
	Order    int     `json:"order"`    // Ordnung der Glättung (Zernike)
	CSV      string  `json:"csv"`
	Preview  string  `json:"preview"` // Original und Rückrechnung nebeneinander

	fit func(x, y float64) float64
}

// Result: Ergebnis für einen Ausdruck
type Result struct {
	Front     Map      `json:"front"`
	Thick     Map      `json:"thick"`
	Back      Map      `json:"back"` // nur zur Kontrolle: Fuchs- und Ektasiezeichen
	BFSmm     float64  `json:"bfsMm"`
	ApexUm    float64  `json:"apexUm"`
	MinUm     float64  `json:"minUm"`
	MinX      float64  `json:"minX"`
	MinY      float64  `json:"minY"`
	ApexPrint float64  `json:"apexPrint"` // gedruckte Dicke am Scheitel (0 = nicht gelesen)
	MinPrint  float64  `json:"minPrint"`  // gedruckte dünnste Stelle (0 = nicht gelesen)
	Eye       string   `json:"eye"`       // R oder L; leer = nicht lesbar
	SimK      float64  `json:"simK"`      // aus der zurückgerechneten Vorderfläche, Ring Ø 3 mm
	RmPrint   float64  `json:"rmPrint"`
	Signs     []Sign   `json:"signs"`
	Warnings  []string `json:"warnings"`
}

// Sign: Kennzahl aus den Karten
type Sign struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// ErrLayout: kein Ausdruck „4 Maps Refractive"
var ErrLayout = errors.New("vier runde Karten nicht gefunden – erwartet wird der Ausdruck „4 Maps Refractive“ bzw. „4 Farbdarstellungen Refraktiv“ als ganzes, gerades Bild")

// Options: Angaben des Nutzers, wenn das Lesen nicht gelingt
type Options struct {
	BFSmm float64 `json:"bfsMm"` // 0 = aus dem Bild
}

// Read wertet einen Ausdruck aus
func Read(img image.Image, o Options) (*Result, error) {
	im := toRGB(img)
	if min(im.w, im.h) < 500 {
		return nil, fmt.Errorf("Bild zu klein (%d × %d Punkte); mindestens etwa 1200 Punkte Breite nötig", im.w, im.h)
	}
	L, ok := locate(im)
	if !ok {
		return nil, ErrLayout
	}
	r := &Result{Front: readMap(im, L, front), Thick: readMap(im, L, thick), Back: readMap(im, L, back)}
	r.BFSmm = o.BFSmm
	if r.BFSmm <= 0 {
		c := L.c[front]
		v, q := fixed(im, L.s, c[0]-84.5*L.s, c[1]-298*L.s, 1, 2, 4, 5)
		if q > .8 && v >= 5 && v <= 11 {
			r.BFSmm = v
		} else if r.Front.OK {
			r.Front.OK, r.Front.Reason = false, "BFS-Radius nicht lesbar; bitte von Hand eintragen"
		}
	}
	// Tabelle links: mittlerer Radius der Vorderfläche und Dicke am Scheitel zur Kontrolle
	T := func(x, y float64) (float64, float64) { // Bezugspunkte des Ausdrucks → Bildpunkte
		return L.c[thick][0] + (x-1144.2)*L.s, L.c[thick][1] + (y-1224.3)*L.s
	}
	if x, y := T(320, 573); x > 0 {
		if v, q := fixed(im, L.s, x, y, 1, 2, 5, 4); q > .8 && v > 4 && v < 11 {
			r.RmPrint = v
		}
	}
	apex := 0.
	if x, y := T(320, 1193); x > 0 {
		if v, q := fixed(im, L.s, x, y, 3, 0, 5, 4); q > .8 && v >= 250 {
			apex = v
		}
	}
	r.ApexPrint = apex
	if x, y := T(320, 1243); x > 0 {
		if v, q := fixed(im, L.s, x, y, 3, 0, 5, 4); q > .8 && v >= 200 && v <= 900 {
			r.MinPrint = v
		}
	}
	r.evaluate(apex)
	r.Eye = readSide(im, L)
	// Qualitätsangabe des Geräts (Feld „QS" je Fläche): gelb oder rot unterlegt
	for i, y := range [2]float64{631, 968} {
		n, bad := 0, 0
		for u := 160.; u <= 222; u += 2 {
			for w := -13.; w <= 13; w += 2 {
				X, Y := T(u, y+w)
				c := im.at(X, Y)
				n++
				if c[0] > 170 && c[2] < 90 {
					bad++
				}
			}
		}
		if float64(bad) > .3*float64(n) {
			r.warn("Das Pentacam hat die Aufnahme der %s selbst beanstandet (Feld QS). Bitte die Karte mit besonderer Vorsicht beurteilen", [2]string{"Vorderfläche", "Rückfläche"}[i])
		}
	}
	return r, nil
}

func (r *Result) warn(f string, a ...interface{}) {
	r.Warnings = append(r.Warnings, fmt.Sprintf(f, a...))
}

func readMap(im *rgbImage, L *layout, q mapKind) Map {
	m := Map{Name: describe(q)}
	P, ok := colourScale(im, L, q)
	if !ok {
		m.Reason = "Farbskala nicht gefunden"
		return m
	}
	v := decode(im, L, q, P)
	sc := calibrate(im, L, q, v)
	m.StepUm, m.Numbers, m.Checked, m.DevUm = sc.b, sc.n, sc.of, sc.sd
	n, over, all := 0, 0, 0
	for i, w := range v {
		x, y := gridXY(i)
		if d := math.Hypot(x, y); d <= 2.5 {
			all++
			if !math.IsNaN(w) {
				n++
				if w < .6 || w > levels-1.6 {
					over++
				}
			}
		}
	}
	if n > 0 {
		m.Overflow = float64(over) / float64(n)
	}
	switch {
	case float64(n) < .3*float64(all):
		m.Reason = "Karte unvollständig oder verdeckt"
	case !sc.ok:
		m.Reason = "Farben und aufgedruckte Zahlen passen nicht zusammen"
		if m.Overflow > .1 {
			m.Reason = fmt.Sprintf("Die Werte laufen im Zentrum zu %s über das Ende der Farbskala hinaus", percent(m.Overflow))
		}
	case m.Overflow > .1:
		m.Reason = fmt.Sprintf("Die Werte laufen im Zentrum zu %s über das Ende der Farbskala hinaus", percent(m.Overflow))
	case q == front && sc.sd > 3.5 || q == back && sc.sd > 5 || q == thick && sc.sd > 8:
		m.Reason = fmt.Sprintf("Farben und aufgedruckte Zahlen weichen zu stark voneinander ab (%.1f µm)", sc.sd)
	default:
		m.OK = true
	}
	if !sc.ok {
		m.Preview = preview(im, L, q, v, P, func(x, y float64) float64 { return math.NaN() }, scale{b: 1})
		return m
	}
	m.Order = 10
	if m.StepUm >= 10 && q != thick {
		m.Order = 6
	} else if m.StepUm >= 5 && q != thick {
		m.Order = 8
	}
	m.fit = smoothFit(v, sc, m.Order)
	m.CSV = csv(m.fit)
	m.Preview = preview(im, L, q, v, P, m.fit, sc)
	return m
}

type scale struct {
	ok      bool
	a, b    float64 // Wert = a + b · Stufe
	n, of   int     // passende und geprüfte Zahlen
	sd      float64
	printed [][3]float64 // x, y, Wert der passenden Zahlen
	corr    func(m float64) float64
}

// value: µm zur Farbstufe m
func (s scale) value(m float64) float64 {
	if s.corr != nil {
		return s.a + s.b*m + s.corr(m)
	}
	return s.a + s.b*m
}

// calibrate bestimmt µm je Farbstufe und Nullpunkt aus den aufgedruckten Zahlen
func calibrate(im *rgbImage, L *layout, q mapKind, v []float64) scale {
	type pt struct{ x, y, m, sd, val, slope float64 }
	var P []pt
	c := L.c[q]
	for _, k := range numberPos {
		x, y := k[0]/refR*mapMm, -k[1]/refR*mapMm
		mean, sd, n := around(v, x, y, .3)
		if n < 12 {
			continue
		}
		// dunkle und helle Schrift versuchen; das Vorzeichen folgt aus der Farbe, nahe null kommen beide in Frage
		z, ok, bg := 0, false, 0.
		for _, light := range [2]bool{false, true} {
			pl := inkPatch(im, L.s, c[0]+k[0]*L.s, c[1]+k[1]*L.s, 26, 14, light)
			if q == thick {
				if v, g, o := number(pl, 3, 4, 0); o && g > bg {
					z, bg, ok = v, g, true
				}
				continue
			}
			for _, sg := range [3]int{-1, 0, 1} {
				if float64(sg)*(mean-30) < -1.2 || sg == 0 && math.Abs(mean-30) > 1.2 {
					continue
				}
				hi := 3
				if sg == 0 {
					hi = 1
				}
				if v, g, o := number(pl, 1, hi, sg); o && g > bg {
					z, bg, ok = sg*v, g, true
				}
			}
		}
		if ok {
			P = append(P, pt{x: x, y: y, m: mean, sd: sd, val: float64(z)})
		}
	}
	best := scale{}
	if len(P) < 6 {
		return scale{of: len(P)}
	}
	steps := []float64{2.5, 5, 10, 20}
	if q == thick {
		steps = []float64{2.5, 5, 10, 15, 20, 25}
	}
	bs := math.Inf(-1)
	for _, b := range steps {
		var A []float64
		if q == thick {
			for _, p := range P {
				A = append(A, math.Round((p.val-b*p.m)/b)*b)
			}
		} else {
			for _, d := range []float64{0, -1, 1, -2, 2} {
				A = append(A, -(30+d)*b)
			}
		}
		for _, a := range A {
			s, n, e2 := 0., 0, 0.
			var pr [][3]float64
			var ms, es []float64
			lo, hi := math.Inf(1), math.Inf(-1)
			for _, p := range P {
				g := 5 + math.Min(1.5*p.sd*b, 10)
				if q == thick {
					g += 10
				}
				w := a + b*p.m
				val := p.val
				e := val - w
				s += math.Min(1, (e/g)*(e/g))
				if math.Abs(e) < g {
					n++
					e2 += e * e
					ms, es = append(ms, p.m), append(es, e)
					pr = append(pr, [3]float64{p.x, p.y, val})
					lo, hi = math.Min(lo, p.m), math.Max(hi, p.m)
				}
			}
			s = -s / float64(len(P))
			if q != thick {
				s -= .03 * math.Abs(a/b+30)
			}
			if n >= 6 && s > bs && (q != thick || b*(hi-lo) >= 25) {
				bs = s
				best = scale{ok: float64(n) >= .65*float64(len(P)), a: a, b: b, n: n, of: len(P), sd: math.Sqrt(e2 / float64(n-1)), printed: pr}
				if q == thick && n >= 12 {
					best.colourFit(ms, es, lo, hi)
				}
			}
		}
	}
	if best.b == 0 {
		return scale{of: len(P)}
	}
	return best
}

// colourFit gleicht kleine Farbfehler der Skala an den aufgedruckten Zahlen aus (Parabel, gedämpft)
func (s *scale) colourFit(m, e []float64, lo, hi float64) {
	u := 0.
	for _, x := range m {
		u += x / float64(len(m))
	}
	M := [][]float64{{0, 0, 0}, {0, .5, 0}, {0, 0, 2}}
	b := make([]float64, 3)
	for i, x := range m {
		t := (x - u) / 10
		r := [3]float64{1, t, t * t}
		for j := range r {
			b[j] += r[j] * e[i]
			for k := range r {
				M[j][k] += r[j] * r[k]
			}
		}
	}
	c := solve(M, b)
	s.corr = func(x float64) float64 {
		t := (math.Max(lo, math.Min(hi, x)) - u) / 10
		return c[0] + c[1]*t + c[2]*t*t
	}
	q := 0.
	for i, x := range m {
		q += (e[i] - s.corr(x)) * (e[i] - s.corr(x))
	}
	s.sd = math.Sqrt(q / float64(len(m)-3))
}

const fitR = 4.3 // mm

// At: geglättete Karte in µm an der Stelle (x, y) in mm, x nach rechts im Bild, y nach oben; NaN ohne lesbare Karte.
func (m *Map) At(x, y float64) float64 {
	if m.fit == nil {
		return math.NaN()
	}
	return m.fit(x, y)
}

// zernikeRow: alle Terme bis Ordnung n an der Stelle (x, y) auf dem Einheitskreis
func zernikeRow(n int, x, y float64, o []float64) []float64 {
	o = o[:0]
	r, t := math.Hypot(x, y), math.Atan2(y, x)
	var pw [16]float64
	pw[0] = 1
	for i := 1; i <= n; i++ {
		pw[i] = pw[i-1] * r
	}
	for k := 0; k <= n; k++ {
		for m := -k; m <= k; m += 2 {
			a := m
			if a < 0 {
				a = -a
			}
			s := 0.
			for j := 0; j <= (k-a)/2; j++ {
				c := fact(k-j) / (fact(j) * fact((k+a)/2-j) * fact((k-a)/2-j))
				if j%2 == 1 {
					c = -c
				}
				s += c * pw[k-2*j]
			}
			f := math.Sqrt(float64(2 * (k + 1)))
			if m == 0 {
				f = math.Sqrt(float64(k + 1))
			}
			if m >= 0 {
				o = append(o, f*s*math.Cos(float64(a)*t))
			} else {
				o = append(o, f*s*math.Sin(float64(a)*t))
			}
		}
	}
	return o
}

func fact(n int) float64 {
	f := 1.
	for ; n > 1; n-- {
		f *= float64(n)
	}
	return f
}

// smoothFit legt eine glatte Fläche (Zernike bis Ordnung n) durch die gelesenen Farben. Wo die Farbskala zu Ende ist,
// zählen nur die aufgedruckten Zahlen. Außerhalb von 4,3 mm gilt der Randwert.
func smoothFit(v []float64, sc scale, order int) func(x, y float64) float64 {
	N := (order + 1) * (order + 2) / 2
	M := make([][]float64, N)
	for i := range M {
		M[i] = make([]float64, N)
	}
	b, row := make([]float64, N), make([]float64, 0, N)
	add := func(x, y, z, w float64) {
		row = zernikeRow(order, x/fitR, y/fitR, row)
		for i, p := range row {
			b[i] += w * p * z
			for j := 0; j <= i; j++ {
				M[i][j] += w * p * row[j]
			}
		}
	}
	for i, s := range v {
		if x, y := gridXY(i); !math.IsNaN(s) && s >= .6 && s <= levels-1.6 && math.Hypot(x, y) <= fitR {
			add(x, y, sc.value(s), 1)
		}
	}
	for _, p := range sc.printed {
		if math.Hypot(p[0], p[1]) <= fitR {
			add(p[0], p[1], p[2], 25)
		}
	}
	i := 0
	for k := 0; k <= order; k++ { // hohe Ordnungen leicht dämpfen, damit Lücken nicht überschwingen
		for m := 0; m <= k; m++ {
			M[i][i] += .02 * math.Pow(float64(k), 3)
			i++
		}
	}
	c := solve(M, b)
	return func(x, y float64) float64 {
		if r := math.Hypot(x, y); r > fitR {
			x, y = x*fitR/r, y*fitR/r
		}
		s := 0.
		for i, p := range zernikeRow(order, x/fitR, y/fitR, make([]float64, 0, N)) {
			s += c[i] * p
		}
		return s
	}
}

// csv: Karte in µm auf 0,1 mm mit Koordinaten, wie sie der Kartenimport des Modells liest (y von oben nach unten)
func csv(f func(x, y float64) float64) string {
	var s strings.Builder
	s.WriteString("y\\x")
	for i := -46; i <= 46; i++ {
		fmt.Fprintf(&s, ";%.1f", float64(i)/10)
	}
	for j := 46; j >= -46; j-- {
		fmt.Fprintf(&s, "\n%.1f", float64(j)/10)
		for i := -46; i <= 46; i++ {
			fmt.Fprintf(&s, ";%.2f", f(float64(i)/10, float64(j)/10))
		}
	}
	return s.String()
}

// preview: Originalkarte und Rückrechnung in denselben Farben; enthält nur den Kreis der Karte, keine Kopfzeile
func preview(im *rgbImage, L *layout, q mapKind, v []float64, P [][3]float64, f func(x, y float64) float64, sc scale) string {
	const n = 240
	o := image.NewRGBA(image.Rect(0, 0, 2*n+10, n))
	c := L.c[q]
	for j := 0; j < n; j++ {
		for i := 0; i < 2*n+10; i++ {
			o.Set(i, j, color.White)
		}
		for i := 0; i < n; i++ {
			x, y := (float64(i)+.5-n/2)/(n/2)*mapMm, -(float64(j)+.5-n/2)/(n/2)*mapMm
			if math.Hypot(x, y) > mapMm {
				continue
			}
			p := im.at(c[0]+x/mapMm*refR*L.s, c[1]-y/mapMm*refR*L.s)
			o.Set(i, j, color.RGBA{uint8(p[0]), uint8(p[1]), uint8(p[2]), 255})
			g := color.RGBA{225, 225, 225, 255}
			if z := (f(x, y) - sc.a) / sc.b; !math.IsNaN(z) && math.Hypot(x, y) <= fitR {
				k := P[min(len(P)-1, max(0, int(math.Round(z))))]
				g = color.RGBA{uint8(k[0]), uint8(k[1]), uint8(k[2]), 255}
			}
			o.Set(i+n+10, j, g)
		}
	}
	var b bytes.Buffer
	if png.Encode(&b, o) != nil {
		return ""
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(b.Bytes())
}

// evaluate: Kontrollen über die Karten hinweg und Kennzahlen
func (r *Result) evaluate(apex float64) {
	num := func(v float64, d int) string { return strings.Replace(fmt.Sprintf("%.*f", d, v), ".", ",", 1) }
	add := func(n, v string) { r.Signs = append(r.Signs, Sign{n, v}) }
	if r.Thick.fit != nil {
		f := r.Thick.fit
		r.ApexUm, r.MinUm = f(0, 0), math.Inf(1)
		for i := 0; i < gridN*gridN; i++ {
			if x, y := gridXY(i); math.Hypot(x, y) <= 3 {
				if z := f(x, y); z < r.MinUm {
					r.MinUm, r.MinX, r.MinY = z, x, y
				}
			}
		}
		if apex > 0 && math.Abs(apex-r.ApexUm) > 15 && r.Thick.OK {
			r.Thick.OK, r.Thick.Reason = false, fmt.Sprintf("Gedruckte Dicke am Scheitel %.0f µm, zurückgerechnet %.0f µm", apex, r.ApexUm)
		}
		if r.MinPrint > 0 && math.Abs(r.MinPrint-r.MinUm) > 15 {
			r.warn("Gedruckte dünnste Stelle %.0f µm, zurückgerechnet %.0f µm", r.MinPrint, r.MinUm)
		}
		if r.Thick.OK {
			add("Dicke am Scheitel", num(r.ApexUm, 0)+" µm")
			add("Dünnste Stelle", fmt.Sprintf("%s µm, %s mm vom Scheitel", num(r.MinUm, 0), num(math.Hypot(r.MinX, r.MinY), 1)))
			add("Dicke Zentrum/3-mm-Kreis", num(ringMean(f, 0, 0, .3)/ringMean(f, 0, 0, 3), 2))
		}
	}
	if r.Front.fit != nil && r.BFSmm > 0 {
		r.SimK = 337.5 / ringRadius(r.Front.fit, r.BFSmm)
		if r.RmPrint > 0 && r.Front.OK {
			if d := r.SimK - 337.5/r.RmPrint; math.Abs(d) > 2.5 {
				r.Front.OK, r.Front.Reason = false, fmt.Sprintf("Gedruckter mittlerer Radius %s mm passt nicht zur zurückgerechneten Vorderfläche (%s dpt Unterschied)", num(r.RmPrint, 2), num(d, 1))
			}
		}
		if r.Front.OK {
			add("Mittlere Brechkraft der Vorderfläche (Ring Ø 3 mm)", num(r.SimK, 1)+" dpt")
			add("Größte Vorwölbung vorn gegen BFS (Umkreis 2,5 mm)", num(peak(r.Front.fit), 0)+" µm")
		}
	}
	if r.Back.OK {
		add("Größte Vorwölbung hinten gegen BFS (Umkreis 2,5 mm)", num(peak(r.Back.fit), 0)+" µm")
		b := -1e9
		for x := -2.; x <= 2; x += .25 {
			for y := -2.; y <= 2; y += .25 {
				if math.Hypot(x, y) <= 2.001 {
					b = math.Max(b, ringMean(r.Back.fit, x, y, 1.5)-ringMean(r.Back.fit, x, y, .15))
				}
			}
		}
		add("Größte Eindellung der Rückfläche zur Vorderkammer", num(math.Max(0, b), 0)+" µm")
	}
	for _, m := range []*Map{&r.Front, &r.Thick} {
		if m.OK && m.StepUm >= 10 && m == &r.Front {
			r.warn("%s: grobe Farbskala (%s µm je Stufe), feine Unregelmäßigkeiten gehen verloren", m.Name, num(m.StepUm, 0))
		}
		if m.OK && m.Overflow > .02 {
			r.warn("%s: %s der Fläche im Zentrum liegen jenseits der Farbskala; dort zählen nur die aufgedruckten Zahlen", m.Name, percent(m.Overflow))
		}
	}
}

func ringMean(f func(x, y float64) float64, x, y, r float64) float64 {
	s := 0.
	for i := 0; i < 72; i++ {
		a := float64(i) * math.Pi / 36
		s += f(x+r*math.Cos(a), y+r*math.Sin(a))
	}
	return s / 72
}

func peak(f func(x, y float64) float64) float64 {
	m := math.Inf(-1)
	for i := 0; i < gridN*gridN; i++ {
		if x, y := gridXY(i); math.Hypot(x, y) <= 2.5 {
			m = math.Max(m, f(x, y))
		}
	}
	return m
}

// ringRadius: mittlerer axialer Krümmungsradius der Vorderfläche am Ring Ø 3 mm (aus der Steigung, wie bei Keratometrie)
func ringRadius(f func(x, y float64) float64, bfs float64) float64 {
	const h, d = 1.5, .15
	slope := h/math.Sqrt(bfs*bfs-h*h) - (ringMean(f, 0, 0, h+d)-ringMean(f, 0, 0, h-d))/(2*d)*1e-3
	return h * math.Sqrt(1+slope*slope) / slope
}
