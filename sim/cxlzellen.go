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
)

// EndoRest: kleinste Verschiebung (µm), die noch als Bewegung zählt; darunter gilt das Mosaik als zur Ruhe gekommen.
var EndoRest = 0.05

// tiledSheet baut ein großes ruhendes Mosaik aus einer kleinen, periodisch ausgeglichenen Kachel (µm).
func tiledSheet(rho, W, H float64, rng *rand.Rand) *endoSheet {
	T := math.Max(300, 22*math.Sqrt(1e6/rho))
	nx, ny := max(int(math.Round(W/T)), 1), max(int(math.Round(H/T)), 1)
	t := newEndoSheet(rho, T, T, rng)
	s := &endoSheet{W: float64(nx) * T, H: float64(ny) * T, L: t.L}
	for a := 0; a < nx; a++ {
		for b := 0; b < ny; b++ {
			for i := range t.x {
				s.x, s.y = append(s.x, t.x[i]+float64(a)*T), append(s.y, t.y[i]+float64(b)*T)
			}
		}
	}
	return s
}

// activeSheet rechnet nur die Zellen neu, in deren Nachbarschaft sich etwas bewegt hat.
type activeSheet struct {
	*endoSheet
	mark   []bool // je Gitterfeld: im nächsten Schritt rechnen
	fixed  func(i int) bool
	Moved  int
	gx, gy int
	area   []float64 // Fläche je Zelle (µm²), nachgeführt; nil = nicht geführt
	sum    float64
}

func newActiveSheet(s *endoSheet) *activeSheet {
	a := &activeSheet{endoSheet: s}
	a.gx, a.gy = s.grid()
	a.mark = make([]bool, a.gx*a.gy)
	for i := range a.mark {
		a.mark[i] = true
	}
	return a
}

func (a *activeSheet) cell(x, y float64) (int, int) {
	return min(int(x/a.W*float64(a.gx)), a.gx-1), min(int(y/a.H*float64(a.gy)), a.gy-1)
}

func (a *activeSheet) touch(x, y float64) {
	u, v := a.cell(x, y)
	for dv := -1; dv <= 1; dv++ {
		for du := -1; du <= 1; du++ {
			a.mark[((v+dv+a.gy)%a.gy)*a.gx+(u+du+a.gx)%a.gx] = true
		}
	}
}

// sweep: ein Schritt der Schwerpunktregel (wie endoSheet.sweep) für die aktiven Zellen; liefert die Zahl bewegter Zellen.
func (a *activeSheet) sweep(jam, step float64) int {
	gx, gy := a.grid()
	var act []int32
	for k, m := range a.mark {
		if !m {
			continue
		}
		for j := a.head[k]; j >= 0; j = a.next[j] {
			if a.fixed == nil || !a.fixed(int(j)) {
				act = append(act, j)
			}
		}
		a.mark[k] = false
	}
	type mv struct {
		i      int32
		dx, dy float64
		ar     float64
	}
	nw := runtime.NumCPU()
	res := make([][]mv, nw)
	var wg sync.WaitGroup
	for w := 0; w < nw; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			b1, b2, b3 := make([][3]float64, 0, 64), make([][3]float64, 0, 64), make([][3]float64, 0, 128)
			for _, i := range act[w*len(act)/nw : (w+1)*len(act)/nw] {
				p := a.poly(int(i), gx, gy, b1, b2, b3)
				var ar, cx, cy float64
				free := false
				for k, v := range p {
					u := p[(k+1)%len(p)]
					cr := v[0]*u[1] - u[0]*v[1]
					ar += cr / 2
					cx += (v[0] + u[0]) * cr / 6
					cy += (v[1] + u[1]) * cr / 6
					if v[2] < 0 && math.Hypot(u[0]-v[0], u[1]-v[1]) > 0.5 {
						free = true
					}
				}
				if ar <= 0 {
					res[w] = append(res[w], mv{i, 0, 0, 0})
					continue
				}
				cx, cy = cx/ar, cy/ar
				d, y := math.Hypot(cx, cy), jam*math.Sqrt(ar)
				if free {
					y = 0
				}
				f := 0.0
				if d > y {
					f = step * (1 - y/d)
				}
				if f*d < EndoRest { // Zittern unterhalb der Auflösung zählt nicht als Bewegung
					f = 0
				}
				res[w] = append(res[w], mv{i, f * cx, f * cy, ar})
			}
		}(w)
	}
	wg.Wait()
	a.Moved = 0
	for _, r := range res {
		for _, m := range r {
			if a.area != nil {
				a.area[m.i] = m.ar
			}
			if m.dx == 0 && m.dy == 0 {
				continue
			}
			a.x[m.i] = wrapTo(a.x[m.i]+m.dx, a.W)
			a.y[m.i] = wrapTo(a.y[m.i]+m.dy, a.H)
			a.touch(a.x[m.i], a.y[m.i])
			a.Moved++
		}
	}
	return a.Moved
}

// kill entfernt Zellen und weckt ihre Nachbarschaft.
func (a *activeSheet) kill(dead func(i int) bool) {
	n := 0
	for i := range a.x {
		if dead(i) {
			a.touch(a.x[i], a.y[i])
			continue
		}
		a.x[n], a.y[n] = a.x[i], a.y[i]
		n++
	}
	a.x, a.y = a.x[:n], a.y[:n]
}

// covered: von Zellen gedeckte Fläche (µm²).
func (a *activeSheet) covered() float64 {
	s := 0.0
	for _, v := range a.area {
		s += v
	}
	return s
}

// windowSVG: Mosaik in einem Ausschnitt um (cx, cy), Farbe nach der Zellgröße.
func (a *activeSheet) windowSVG(cx, cy, rho float64) string {
	const PW, PH, top = 720.0, 300.0, 30.0
	ww, hh := 700.0, 270.0 // µm
	k := (PW - 68) / ww
	hh = math.Min(hh, (PH-top-24)/k)
	gx, gy := a.grid()
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" width="%.0f" height="%.0f" viewBox="0 0 %.0f %.0f"><rect width="100%%" height="100%%" fill="#ffffff"/><text x="52" y="18" font-size="13" font-weight="bold" fill="%s" %s>Mosaik an der dünnsten Stelle in Ruhe (weiß = freie Descemet-Membran, Zellradius höchstens %s µm)</text>`, PW, PH, PW, PH, cInk, font, f0(a.L))
	fmt.Fprintf(&b, `<clipPath id="cxm"><rect x="52" y="%.0f" width="%.0f" height="%.1f"/></clipPath><rect x="52" y="%.0f" width="%.0f" height="%.1f" fill="#ffffff" stroke="%s"/><g clip-path="url(#cxm)" stroke="#ffffff" stroke-width="0.8">`, top, PW-68, hh*k, top, PW-68, hh*k, cInk2)
	b1, b2, b3 := make([][3]float64, 0, 64), make([][3]float64, 0, 64), make([][3]float64, 0, 128)
	for i := range a.x {
		dx, dy := a.x[i]-cx, a.y[i]-cy
		if math.Abs(dx) > ww/2+2*a.L || math.Abs(dy) > hh/2+2*a.L {
			continue
		}
		p := a.poly(i, gx, gy, b1, b2, b3)
		ar := 0.0
		for j, v := range p {
			u := p[(j+1)%len(p)]
			ar += (v[0]*u[1] - u[0]*v[1]) / 2
		}
		t := math.Max(0, math.Min(1, (1e6/math.Max(ar, 1)/rho-0.2)/1.0))
		fmt.Fprintf(&b, `<path fill="#%02x%02x%02x" d="`, int(27+t*190), int(58+t*172), int(92+t*150))
		for j, v := range p {
			fmt.Fprintf(&b, "%s%.1f %.1f", map[bool]string{true: "M", false: "L"}[j == 0], 52+(dx+v[0]+ww/2)*k, top+(hh/2-dy-v[1])*k)
		}
		b.WriteString(`Z"/>`)
	}
	fmt.Fprintf(&b, `</g><line x1="52" x2="%.1f" y1="%.1f" y2="%.1f" stroke="%s" stroke-width="2"/><text x="52" y="%.1f" font-size="11" fill="%s" %s>100 µm</text></svg>`, 52+100*k, top+hh*k+6, top+hh*k+6, cInk, top+hh*k+18, cInk2, font)
	return b.String()
}
