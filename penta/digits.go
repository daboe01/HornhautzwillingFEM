// Copyright © 2026 Prof. Dr. Daniel Böhringer, Klinik für Augenheilkunde, Universitätsklinikum Freiburg.
// Alle Rechte vorbehalten. Nur für Forschung sowie Aus- und Weiterbildung, kein Medizinprodukt.

package penta

import "math"

// Zahlen lesen: Der Ausdruck benutzt eine Bildschirmschrift mit fester Ziffernbreite. Verglichen wird jede Stelle mit
// den gespeicherten Ziffernbildern (normierte Kreuzkorrelation), ohne Texterkennung von außen.

const (
	glW, glH = 9, 21
	inkF     = 2 // Abtastung je Bezugspunkt
)

var glyphN [10][glW * glH]float64 // mittelwertfrei, Länge 1

func init() {
	for d, s := range glyphs {
		m, q := 0., 0.
		for i := range glyphN[d] {
			glyphN[d][i] = float64(s[i] - '0')
			m += glyphN[d][i]
		}
		m /= glW * glH
		for i := range glyphN[d] {
			glyphN[d][i] -= m
			q += glyphN[d][i] * glyphN[d][i]
		}
		for i := range glyphN[d] {
			glyphN[d][i] /= math.Sqrt(q)
		}
	}
}

// inkPatch: Schwärzung der Schrift im Rechteck um (x, y) in Bildpunkten; hw, hh halbe Breite und Höhe in Bezugspunkten;
// light: helle Schrift auf dunkler Farbe
func inkPatch(im *rgbImage, s, x, y float64, hw, hh int, light bool) *plane {
	w, h := 2*hw*inkF+1, 2*hh*inkF+1
	a := newPlane(w, h)
	for j := 0; j < h; j++ {
		for i := 0; i < w; i++ {
			a.v[j*w+i] = lum(im.at(x+float64(i-hw*inkF)/inkF*s, y+float64(j-hh*inkF)/inkF*s))
		}
	}
	c, o := a.closing(8), a.opening(8)
	d := make([]float64, len(a.v))
	for i, v := range a.v {
		if d[i] = c.v[i] - v; light {
			d[i] = v - o.v[i]
		}
	}
	m := math.Max(25, quantile(d, .95))
	for i := range d {
		a.v[i] = math.Max(0, math.Min(1, d[i]/m))
	}
	return a
}

// glyph: beste Ziffer an der Stelle (x, y) relativ zur Mitte der Fläche
func (p *plane) glyph(x, y float64) (int, float64) {
	cx, cy := float64(p.w/2)+x*inkF, float64(p.h/2)+y*inkF
	var v [glW * glH]float64
	m, q := 0., 0.
	for j := 0; j < glH; j++ {
		for i := 0; i < glW; i++ {
			t := p.at(cx+float64(i-glW/2)*inkF, cy+float64(j-glH/2)*inkF)
			v[j*glW+i] = t
			m += t
		}
	}
	m /= glW * glH
	for i := range v {
		v[i] -= m
		q += v[i] * v[i]
	}
	if q < 1 {
		return 0, 0
	}
	q = math.Sqrt(q)
	best, bs := 0, -1.
	for d := range glyphN {
		s := 0.
		for i := range v {
			s += v[i] * glyphN[d][i]
		}
		if s/q > bs {
			best, bs = d, s/q
		}
	}
	return best, bs
}

// ink: mittlere Schwärzung einer Zeichenstelle
func (p *plane) ink(x, y float64) float64 {
	cx, cy, s := float64(p.w/2)+x*inkF, float64(p.h/2)+y*inkF, 0.
	for j := -8; j <= 7; j += 2 {
		for i := -4; i <= 4; i += 2 {
			s += p.at(cx+float64(i)*inkF, cy+float64(j)*inkF)
		}
	}
	return s / 40
}

// number liest eine zentrierte Zahl mit lo bis hi Ziffern. sign: 0 ohne Vorzeichen, -1 mit Minus, +1 mit Plus; das
// Vorzeichen verschiebt die Ziffern um seine halbe Breite nach rechts (manche Fassungen drucken nach dem Plus ein Leerzeichen).
func number(p *plane, lo, hi, sign int) (int, float64, bool) {
	x0, x1 := -1.5, 1.5
	if sign < 0 {
		x0, x1 = 1.5, 5
	} else if sign > 0 {
		x0, x1 = 4, 9.5
	}
	bv, bs := 0, 0.
	for n := lo; n <= hi; n++ {
		for dx := x0; dx <= x1; dx += .5 {
			for dy := -2.5; dy <= 1.5; dy += .5 {
				v, q, w := 0, 0., 1.
				for i := 0; i < n; i++ {
					d, c := p.glyph(dx+(float64(i)-float64(n-1)/2)*glyphAdv, dy)
					if i == 0 && d == 0 && (n > 1 || sign != 0) {
						w = 0
						break
					}
					v, q, w = 10*v+d, q+c, math.Min(w, c)
				}
				// Neben der Zahl darf keine weitere Ziffer stehen
				q = q/float64(n) - .3*p.ink(dx+float64(n+1)/2*glyphAdv, dy)
				if sign == 0 {
					q -= .3 * p.ink(dx-float64(n+1)/2*glyphAdv, dy)
				}
				if w > .7 && q > bs {
					bv, bs = v, q
				}
			}
		}
	}
	return bv, bs, bs > .78
}

// fixed liest eine Zahl mit fester Lage, z. B. 7.45: Ziffern vor und nach dem Punkt
func fixed(im *rgbImage, s, x, y float64, before, after int, rx, ry float64) (float64, float64) {
	p := inkPatch(im, s, x+20*s, y, 38, 20, false)
	bv, bs := 0., 0.
	const dot = 5.5 // Breite des Punkts
	for dx := -rx; dx <= rx; dx += .5 {
		for dy := -ry; dy <= ry; dy += .5 {
			v, q, w := 0., 0., 1.
			for i := 0; i < before+after; i++ {
				o := float64(i) * glyphAdv
				if i >= before {
					o += dot
				}
				d, c := p.glyph(dx+o-20, dy)
				v, q, w = 10*v+float64(d), q+c, math.Min(w, c)
			}
			if q /= float64(before + after); w > .6 && q > bs {
				bv, bs = v/math.Pow(10, float64(after)), q
			}
		}
	}
	return bv, bs
}
