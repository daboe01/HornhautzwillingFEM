// Copyright © 2026 Prof. Dr. Daniel Böhringer, Klinik für Augenheilkunde, Universitätsklinikum Freiburg.
// Alle Rechte vorbehalten. Nur für Forschung sowie Aus- und Weiterbildung, kein Medizinprodukt.

package sim

import (
	"fmt"
	"math"
	"math/rand"
	"runtime"
	"strings"
	"sync"

	"hornhautzwilling/cornea"
)

// Endothel auf Zellebene. Jede Zelle ist ein Voronoi-Gebiet mit begrenzter Ausbreitung (Scheibe mit Radius L); ihr
// Mittelpunkt wandert schrittweise zum Schwerpunkt des Gebiets, dabei nimmt der Zellumfang ab (verwandt mit Honda 1982).
// Verklemmt: Eine Zelle bewegt sich nur, wenn der Schwerpunkt um mehr als EndoJam·√Fläche verschoben ist; die Schwelle ist
// so gewählt, dass das ruhende Mosaik, mit denselben Zählfehlern gemessen, die Zellform von Hand gezählter Endothelien der
// Hornhautbank hat (96 Bilder, TestEndothelHandzaehlung). Verglichen wird Gleiches mit Gleichem: Zellgrenzen aus
// Zellmitten auf beiden Seiten. Die an gezeichneten Zellgrenzen gemessene Form (Umfang/√Fläche 3,87; Brookes 2018), an die
// die Schwelle bis Dezember 2026 angepasst war (0,065), wird damit nicht mehr erreicht (3,80); der Unterschied ist offen.
// Wandergeschwindigkeit und Ausbreitung sind an 1-mm-Wunden in Organkultur angepasst (Bhogal 2016).
// Gerechnet wird auf der abgewickelten Fläche (Falten sind biegbar, nicht dehnbar), Ränder periodisch.
var (
	EndoJam    = 0.015
	EndoSweeps = 330.0 / 0.86 // Schritte je Tag bei freier Wanderung (je Schritt 86 % des Wegs zum Schwerpunkt)
	EndoStep   = 0.86
	EndoLUm    = 24.0 // größte Ausbreitung einer Zelle am Wundrand (µm)
)

type endoSheet struct {
	x, y    []float64
	W, H, L float64
	head    []int32
	next    []int32
}

// CellResult: Zellverlust an Falten und Wundschluss.
type CellResult struct {
	Day, Loss, Flat []float64 // Tage; wirklicher Verlust und Abnahme auf flachen Stellen (%)
	Ridge           float64   // Dichte auf dem Faltenkamm am Ende (Zellen/mm²)
	Shape, Hex, CV  float64   // Umfang/√Fläche, Sechsecke (%), Streuung der Zellfläche
	WDay, WOpen     []float64 // Wunde: Tage, noch offen (%)
	WCloseD         float64   // Tag des Schlusses (0 = offen)
	WDens, WNear    float64   // Dichte in der Wunde beim Schluss, vorherige Dichte
	mosaic          string
}

type endoCell struct {
	area, peri, cx, cy float64
	nb                 int
	free               bool
}

func newEndoSheet(rho, W, H float64, rng *rand.Rand) *endoSheet {
	return restSheet(rho, W, H, EndoJam, rng)
}

// restSheet: ruhendes Mosaik mit eigener Schwelle. Je kleiner die Schwelle, desto länger dauert es bis zur Ruhe.
func restSheet(rho, W, H, jam float64, rng *rand.Rand) *endoSheet {
	n := int(math.Round(rho * W * H / 1e6))
	s := &endoSheet{W: W, H: H, L: math.Max(EndoLUm, 0.93*math.Sqrt(1e6/rho))}
	for i := 0; i < n; i++ {
		s.x, s.y = append(s.x, rng.Float64()*W), append(s.y, rng.Float64()*H)
	}
	l := s.L
	s.L = 2.5 * l // zufälliger Anfang mit Lücken
	for i := 0; i < 250; i++ {
		if i == 30 {
			s.L = 1.5 * l
		}
		s.sweep(jam, 1)
	}
	s.L = l
	return s
}

// poly schneidet das Gebiet der Zelle i aus der Scheibe; id < 0: freier Rand.
func (s *endoSheet) poly(i, gx, gy int, p, q [][3]float64, nb [][3]float64) [][3]float64 {
	const m0 = 14
	R := s.L * math.Sqrt(2*math.Pi/(m0*math.Sin(2*math.Pi/m0)))
	p = p[:0]
	for k := 0; k < m0; k++ {
		sn, cs := math.Sincos(2 * math.Pi * float64(k) / m0)
		p = append(p, [3]float64{R * cs, R * sn, -1})
	}
	a, b := int(s.x[i]/s.W*float64(gx)), int(s.y[i]/s.H*float64(gy))
	nb = nb[:0]
	du, dv := 1, 1
	for v := -dv; v <= dv; v++ {
		for u := -du; u <= du; u++ {
			for j := s.head[((b+v+gy)%gy)*gx+(a+u+gx)%gx]; j >= 0; j = s.next[j] {
				if int(j) == i {
					continue
				}
				dx, dy := s.x[j]-s.x[i], s.y[j]-s.y[i]
				if dx > s.W/2 {
					dx -= s.W
				} else if dx < -s.W/2 {
					dx += s.W
				}
				if dy > s.H/2 {
					dy -= s.H
				} else if dy < -s.H/2 {
					dy += s.H
				}
				d := dx*dx + dy*dy
				if d > 4*R*R || d < 1e-12 {
					continue
				}
				nb = append(nb, [3]float64{dx, dy, d})
				for k := len(nb) - 1; k > 0 && nb[k][2] < nb[k-1][2]; k-- {
					nb[k], nb[k-1] = nb[k-1], nb[k]
				}
			}
		}
	}
	for id, n := range nb {
		mx := 0.0
		for _, v := range p {
			mx = math.Max(mx, v[0]*v[0]+v[1]*v[1])
		}
		if n[2] > 4*mx {
			break
		}
		h := n[2] / 2
		q = q[:0]
		for k, v := range p {
			w := p[(k+1)%len(p)]
			f, g := v[0]*n[0]+v[1]*n[1]-h, w[0]*n[0]+w[1]*n[1]-h
			if f <= 0 {
				q = append(q, v)
				if g > 0 {
					t := f / (f - g)
					q = append(q, [3]float64{v[0] + t*(w[0]-v[0]), v[1] + t*(w[1]-v[1]), float64(id)})
				}
			} else if g <= 0 {
				t := f / (f - g)
				q = append(q, [3]float64{v[0] + t*(w[0]-v[0]), v[1] + t*(w[1]-v[1]), v[2]})
			}
		}
		p, q = q, p
		if len(p) < 3 {
			break
		}
	}
	return p
}

func (s *endoSheet) grid() (int, int) {
	c := 2 * s.L * 1.04
	gx, gy := max(int(s.W/c), 3), max(int(s.H/c), 3)
	if len(s.head) != gx*gy {
		s.head = make([]int32, gx*gy)
	}
	if len(s.next) < len(s.x) {
		s.next = make([]int32, len(s.x))
	}
	for i := range s.head {
		s.head[i] = -1
	}
	for i := range s.x {
		k := min(int(s.y[i]/s.H*float64(gy)), gy-1)*gx + min(int(s.x[i]/s.W*float64(gx)), gx-1)
		s.next[i], s.head[k] = s.head[k], int32(i)
	}
	return gx, gy
}

func (s *endoSheet) geo(each func(i int, p [][3]float64)) []endoCell {
	gx, gy := s.grid()
	out := make([]endoCell, len(s.x))
	nw := runtime.NumCPU()
	if each != nil {
		nw = 1
	}
	var wg sync.WaitGroup
	for w := 0; w < nw; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			b1, b2, b3 := make([][3]float64, 0, 64), make([][3]float64, 0, 64), make([][3]float64, 0, 128)
			for i := w * len(out) / nw; i < (w+1)*len(out)/nw; i++ {
				p := s.poly(i, gx, gy, b1, b2, b3)
				c := &out[i]
				for k, v := range p {
					u := p[(k+1)%len(p)]
					cr, l := v[0]*u[1]-u[0]*v[1], math.Hypot(u[0]-v[0], u[1]-v[1])
					c.area += cr / 2
					c.cx += (v[0] + u[0]) * cr / 6
					c.cy += (v[1] + u[1]) * cr / 6
					c.peri += l
					if v[2] < 0 {
						c.free = c.free || l > 0.5
					} else if l > 1e-9 {
						c.nb++
					}
				}
				if c.area > 0 {
					c.cx, c.cy = c.cx/c.area, c.cy/c.area
				}
				if each != nil {
					each(i, p)
				}
			}
		}(w)
	}
	wg.Wait()
	return out
}

func (s *endoSheet) sweep(jam, step float64) {
	for i, c := range s.geo(nil) {
		d, y := math.Hypot(c.cx, c.cy), jam*math.Sqrt(c.area)
		if c.free { // am freien Rand wandern die Zellen wie an einer Wunde
			y = 0
		}
		if d <= y {
			continue
		}
		f := step * (1 - y/d)
		s.x[i] = wrapTo(s.x[i]+f*c.cx, s.W)
		s.y[i] = wrapTo(s.y[i]+f*c.cy, s.H)
	}
}

func wrapTo(v, w float64) float64 {
	v -= w * math.Floor(v/w)
	if v >= w {
		return 0
	}
	return v
}

func (s *endoSheet) keep(ok func(i int) bool) {
	n := 0
	for i := range s.x {
		if ok(i) {
			s.x[n], s.y[n] = s.x[i], s.y[i]
			n++
		}
	}
	s.x, s.y = s.x[:n], s.y[:n]
}

// RunCells: Zelltod an Falten über die Kulturdauer und Schluss einer streifenförmigen Verletzung.
func RunCells(c cornea.Culture) *CellResult {
	r := &CellResult{}
	rng := rand.New(rand.NewSource(5))
	rho := math.Max(c.CellsPerMm, 300)
	F := math.Max(c.FoldSpaceUm, 100)
	T := c.DaysI + c.HoursII/24
	W, H, jam, per := 2*F, math.Max(300, 1500*1e6/rho/(2*F)), EndoJam, 10.0
	if c.Flow {
		jam, per = 0, EndoSweeps
		W, H = F, math.Max(150, 260*1e6/rho/F)
	}
	s := newEndoSheet(rho, W, H, rng)
	if c.Flow {
		for i := 0; i < 20; i++ {
			s.sweep(0, 1)
		}
	}
	s.L = math.Max(s.L, 0.93*math.Sqrt(1e6/(0.35*rho))) // ohne Wunde breiten sich die Zellen aus, bis keine Lücke bleibt
	off := func(i int) float64 { return math.Abs(s.x[i] - F*math.Round(s.x[i]/F)) }
	flatFrom := math.Min(math.Max(F/4, c.FoldBandUm/2), 0.45*F)
	flat := func() (n float64) {
		for i := range s.x {
			if off(i) > flatFrom {
				n++
			}
		}
		return
	}
	n0, f0n := float64(len(s.x)), flat()
	steps := max(int(math.Ceil(T*per)), 1)
	dt := T / float64(steps)
	every := max(steps/80, 1)
	// Die flache Zone wird bei fließendem Mosaik klein; geglättet wird nicht, das Rauschen ist die Zählstatistik.
	for k := 0; k <= steps; k++ {
		if k%every == 0 || k == steps {
			r.Day, r.Loss, r.Flat = append(r.Day, dt*float64(k)), append(r.Loss, 100*(1-float64(len(s.x))/n0)), append(r.Flat, 100*(1-flat()/f0n))
		}
		if k == steps {
			break
		}
		s.keep(func(i int) bool {
			q := c.DeathPct / 100
			if off(i) < c.FoldBandUm/2 {
				q *= c.FoldFactor
			}
			return rng.Float64() >= 1-math.Exp(-q*dt)
		})
		s.sweep(jam, EndoStep)
	}
	var nr, hex, sq, a1, a2, nc float64
	cells := s.geo(nil)
	for i, e := range cells {
		if off(i) < 25 {
			nr++
		}
		if !e.free && e.area > 0 {
			nc++
			sq += e.peri / math.Sqrt(e.area)
			a1 += e.area
			a2 += e.area * e.area
			if e.nb == 6 {
				hex++
			}
		}
	}
	r.Ridge = nr / (50 * H * math.Round(W/F)) * 1e6
	if nc > 0 {
		r.Shape, r.Hex, r.CV = sq/nc, 100*hex/nc, math.Sqrt(math.Max(a2/nc-a1*a1/nc/nc, 0))/(a1/nc)
	}
	r.mosaic = s.svg(F, rho)
	if c.WoundMm > 0 {
		r.wound(c.WoundMm*1000, rho, rng)
	}
	return r
}

// wound: Streifen der Breite w wird freigelegt; bis zum Schluss wandern die Zellen frei, danach erstarrt das Mosaik.
func (r *CellResult) wound(w, rho float64, rng *rand.Rand) {
	W, H := w+2500, math.Max(100, 5*math.Sqrt(1e6/rho))
	s := newEndoSheet(rho, W, H, rng)
	in := func(i int) bool { return math.Abs(s.x[i]-W/2) < w/2 }
	s.keep(func(i int) bool { return !in(i) })
	const maxDays = 15
	for k := 0; k <= int(maxDays*EndoSweeps); k++ {
		if k%20 == 0 {
			a := 0.0
			for _, c := range s.geo(nil) {
				a += c.area
			}
			o := math.Max(100*(W*H-a)/(w*H), 0)
			r.WDay, r.WOpen = append(r.WDay, float64(k)/EndoSweeps), append(r.WOpen, o)
			if o < 1 {
				r.WCloseD = float64(k) / EndoSweeps
				break
			}
		}
		s.sweep(0, EndoStep)
	}
	n := 0.0
	for i := range s.x {
		if in(i) {
			n++
		}
	}
	r.WDens, r.WNear = n/(w*H)*1e6, rho
}

// svg: Mosaik um eine Falte (Kamm in der Mitte), Farbe nach der Dichte gegenüber dem Anfang.
func (s *endoSheet) svg(F, rho float64) string {
	const PW, PH, top = 720.0, 250.0, 30.0
	half := math.Min(F/2-s.L, 330)
	k := (PW - 68) / (2 * half)
	hh := math.Min((PH-top-22)/k, s.H)
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" width="%.0f" height="%.0f" viewBox="0 0 %.0f %.0f"><rect width="100%%" height="100%%" fill="#ffffff"/><text x="52" y="18" font-size="13" font-weight="bold" fill="%s" %s>Mosaik um eine Falte am Ende der Kultur (Mitte = Faltenkamm, dunkel = große Zellen)</text>`, PW, PH, PW, PH, cInk, font)
	fmt.Fprintf(&b, `<clipPath id="mos"><rect x="52" y="%.0f" width="%.0f" height="%.1f"/></clipPath><g clip-path="url(#mos)" stroke="#ffffff" stroke-width="0.8">`, top, PW-68, hh*k)
	s.geo(func(i int, p [][3]float64) {
		x := s.x[i] - F*math.Round(s.x[i]/F)
		if math.Round(s.x[i]/F) != 0 && s.W > 1.5*F && math.Round(s.x[i]/F) != 2 { // nur eine Falte zeigen
			return
		}
		a := 0.0
		for j, v := range p {
			u := p[(j+1)%len(p)]
			a += (v[0]*u[1] - u[0]*v[1]) / 2
		}
		t := math.Max(0, math.Min(1, (1e6/math.Max(a, 1)/rho-0.3)/1.1))
		col := fmt.Sprintf("#%02x%02x%02x", int(27+t*190), int(58+t*172), int(92+t*150))
		for _, sx := range []float64{0, -F, F} {
			for _, sy := range []float64{0, s.H, -s.H} {
				X, Y := 52+(x+sx+half)*k, top+(s.y[i]+sy)*k
				if X < 20 || X > PW+20 || Y < top-40 || Y > top+hh*k+40 || (sx != 0 && math.Abs(x+sx) > F/2+s.L) {
					continue
				}
				b.WriteString(`<path d="`)
				for j, v := range p {
					fmt.Fprintf(&b, "%s%.1f %.1f", map[bool]string{true: "M", false: "L"}[j == 0], X+v[0]*k, Y+v[1]*k)
				}
				fmt.Fprintf(&b, `Z" fill="%s"/>`, col)
			}
		}
	})
	fmt.Fprintf(&b, `</g><line x1="52" x2="%.1f" y1="%.1f" y2="%.1f" stroke="%s" stroke-width="2"/><text x="52" y="%.1f" font-size="11" fill="%s" %s>100 µm</text></svg>`, 52+100*k, top+hh*k+6, top+hh*k+6, cInk, top+hh*k+18, cInk2, font)
	return b.String()
}

func (r *CellResult) charts() []string {
	const W, HH = 720.0, 270.0
	leg := func(c *chart, y float64, col, dash, t string) {
		fmt.Fprintf(&c.b, `<line x1="66" x2="92" y1="%.0f" y2="%.0f" stroke="%s" stroke-width="2.2" stroke-dasharray="%s"/><text x="98" y="%.0f" font-size="11" fill="%s" %s>%s</text>`, y, y, col, dash, y+4, cInk, font, t)
	}
	n := len(r.Day)
	hi := 2.0
	for i := range r.Loss {
		hi = math.Max(hi, math.Max(r.Loss[i], r.Flat[i]))
	}
	hi = niceCeil(hi * 1.25)
	T := r.Day[n-1]
	c := newChart(W, HH, 0, T, math.Min(0, -hi/20), hi)
	c.axes(ticks(0, T, 8), ticks(0, hi, 5), fmtv(0), fmtv(map[bool]int{true: 0, false: 1}[hi >= 5]), "Tage in Kultur", "Zellverlust (%)", "Zelltod an Falten: wirklicher Verlust und was die Zählung auf flachen Stellen sieht")
	c.line(r.Day, r.Loss, cS1, "", 2.2)
	c.line(r.Day, r.Flat, cS2, "6 3", 2.2)
	leg(c, 40, cS1, "", "wirklicher Verlust der ganzen Fläche")
	leg(c, 56, cS2, "6 3", "auf flachen Stellen gezählt")
	out := []string{c.end(), r.mosaic}
	if len(r.WDay) > 1 {
		x := math.Max(math.Ceil(r.WDay[len(r.WDay)-1]), 1)
		w := newChart(W, HH, 0, x, 0, 100)
		w.axes(ticks(0, x, 8), ticks(0, 100, 5), fmtv(map[bool]int{true: 0, false: 1}[x >= 5]), fmtv(0), "Tage nach der Verletzung", "noch offen (%)", "Schluss einer streifenförmigen Verletzung")
		w.line(r.WDay, r.WOpen, cS1, "", 2.2)
		out = append(out, w.end())
	}
	return out
}

func (r *CellResult) metrics(c cornea.Culture) []KV {
	n := len(r.Loss) - 1
	kv := []KV{
		{"Endothel: Zellverlust in der Kultur wirklich / auf flachen Stellen gezählt (%)", fmtv(1)(r.Loss[n]) + " / " + fmtv(1)(r.Flat[n])},
		{"Endothel: Dichte auf dem Faltenkamm am Ende (Zellen/mm²)", f0(r.Ridge)},
		{"Endothel: Zellform Umfang/√Fläche / Sechsecke (%) / Streuung der Zellfläche", fmtv(2)(r.Shape) + " / " + f0(r.Hex) + " / " + fmtv(2)(r.CV)},
	}
	if c.WoundMm > 0 {
		t := "nach 15 Tagen noch offen"
		if r.WCloseD > 0 {
			t = fmtv(1)(r.WCloseD) + " Tage"
		}
		kv = append(kv, KV{"Endothel: Wunde geschlossen nach / Dichte in der Wunde (vorher, Zellen/mm²)", t + " / " + f0(r.WDens) + " (" + f0(r.WNear) + ")"})
	}
	return kv
}
