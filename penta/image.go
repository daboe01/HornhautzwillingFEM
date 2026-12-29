// Copyright © 2026 Prof. Dr. Daniel Böhringer, Klinik für Augenheilkunde, Universitätsklinikum Freiburg.
// Alle Rechte vorbehalten. Nur für Forschung sowie Aus- und Weiterbildung, kein Medizinprodukt.

package penta

import (
	"image"
	"math"
	"sort"
)

// rgbImage: Bild mit drei Kanälen als float32
type rgbImage struct {
	w, h int
	p    []float32 // 3 Werte je Punkt
}

func toRGB(im image.Image) *rgbImage {
	b := im.Bounds()
	o := &rgbImage{w: b.Dx(), h: b.Dy(), p: make([]float32, 3*b.Dx()*b.Dy())}
	i := 0
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, _ := im.At(x, y).RGBA()
			o.p[i], o.p[i+1], o.p[i+2] = float32(r>>8), float32(g>>8), float32(bl>>8)
			i += 3
		}
	}
	return o
}

// at liest bilinear; außerhalb gilt der Rand
func (m *rgbImage) at(x, y float64) [3]float64 {
	x, y = math.Max(0, math.Min(float64(m.w-1), x)), math.Max(0, math.Min(float64(m.h-1), y))
	i, j := int(x), int(y)
	fx, fy := x-float64(i), y-float64(j)
	i1, j1 := i, j
	if i < m.w-1 {
		i1++
	}
	if j < m.h-1 {
		j1++
	}
	var o [3]float64
	a, b, c, d := 3*(j*m.w+i), 3*(j*m.w+i1), 3*(j1*m.w+i), 3*(j1*m.w+i1)
	for k := range o {
		o[k] = (1-fy)*((1-fx)*float64(m.p[a+k])+fx*float64(m.p[b+k])) + fy*((1-fx)*float64(m.p[c+k])+fx*float64(m.p[d+k]))
	}
	return o
}

func lum(c [3]float64) float64 { return .3*c[0] + .59*c[1] + .11*c[2] }

// plane: Ebene aus Fließkommawerten
type plane struct {
	w, h int
	v    []float64
}

func newPlane(w, h int) *plane { return &plane{w, h, make([]float64, w*h)} }

func (p *plane) at(x, y float64) float64 {
	x, y = math.Max(0, math.Min(float64(p.w-1), x)), math.Max(0, math.Min(float64(p.h-1), y))
	i, j := int(x), int(y)
	fx, fy := x-float64(i), y-float64(j)
	i1, j1 := i, j
	if i < p.w-1 {
		i1++
	}
	if j < p.h-1 {
		j1++
	}
	return (1-fy)*((1-fx)*p.v[j*p.w+i]+fx*p.v[j*p.w+i1]) + fy*((1-fx)*p.v[j1*p.w+i]+fx*p.v[j1*p.w+i1])
}

// extremum: gleitendes Maximum (sgn 1) oder Minimum (sgn -1) im Quadrat mit halber Breite r
func (p *plane) extremum(r int, sgn float64) *plane {
	o, t := newPlane(p.w, p.h), newPlane(p.w, p.h)
	for y := 0; y < p.h; y++ {
		for x := 0; x < p.w; x++ {
			m := math.Inf(-1)
			for k := -r; k <= r; k++ {
				if i := x + k; i >= 0 && i < p.w {
					m = math.Max(m, sgn*p.v[y*p.w+i])
				}
			}
			t.v[y*p.w+x] = m
		}
	}
	for y := 0; y < p.h; y++ {
		for x := 0; x < p.w; x++ {
			m := math.Inf(-1)
			for k := -r; k <= r; k++ {
				if j := y + k; j >= 0 && j < p.h {
					m = math.Max(m, t.v[j*p.w+x])
				}
			}
			o.v[y*p.w+x] = sgn * m
		}
	}
	return o
}

func (p *plane) closing(r int) *plane { return p.extremum(r, 1).extremum(r, -1) }
func (p *plane) opening(r int) *plane { return p.extremum(r, -1).extremum(r, 1) }

func dilate(m []bool, w, h, n int) []bool { return morph(m, w, h, n, true) }
func erode(m []bool, w, h, n int) []bool  { return morph(m, w, h, n, false) }

// morph: n Schritte Ausdehnen oder Schrumpfen mit vier Nachbarn; außerhalb des Bildes gilt „falsch"
func morph(m []bool, w, h, n int, grow bool) []bool {
	a := append([]bool(nil), m...)
	b := make([]bool, len(m))
	for ; n > 0; n-- {
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				i := y*w + x
				l, r, u, d := x > 0 && a[i-1], x < w-1 && a[i+1], y > 0 && a[i-w], y < h-1 && a[i+w]
				if grow {
					b[i] = a[i] || l || r || u || d
				} else {
					b[i] = a[i] && l && r && u && d
				}
			}
		}
		a, b = b, a
	}
	return a
}

type box struct{ x0, y0, x1, y1 int }

func components(m []bool, w, h int) []box {
	seen := make([]bool, len(m))
	var o []box
	var st []int
	for s := range m {
		if !m[s] || seen[s] {
			continue
		}
		seen[s] = true
		st = append(st[:0], s)
		b := box{w, h, 0, 0}
		for len(st) > 0 {
			i := st[len(st)-1]
			st = st[:len(st)-1]
			x, y := i%w, i/w
			b.x0, b.y0, b.x1, b.y1 = min(b.x0, x), min(b.y0, y), max(b.x1, x+1), max(b.y1, y+1)
			for _, d := range [4][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
				X, Y := x+d[0], y+d[1]
				if X >= 0 && Y >= 0 && X < w && Y < h && m[Y*w+X] && !seen[Y*w+X] {
					seen[Y*w+X] = true
					st = append(st, Y*w+X)
				}
			}
		}
		o = append(o, b)
	}
	return o
}

func median(v []float64) float64 {
	if len(v) == 0 {
		return math.NaN()
	}
	s := append([]float64(nil), v...)
	sort.Float64s(s)
	n := len(s)
	return (s[(n-1)/2] + s[n/2]) / 2
}

func quantile(v []float64, q float64) float64 {
	s := append([]float64(nil), v...)
	sort.Float64s(s)
	return s[int(math.Round(q*float64(len(s)-1)))]
}

func lab(c [3]float64) [3]float64 {
	var l [3]float64
	for i, v := range c {
		v /= 255
		if v > .04045 {
			l[i] = math.Pow((v+.055)/1.055, 2.4)
		} else {
			l[i] = v / 12.92
		}
	}
	f := func(x float64) float64 {
		if x > .008856 {
			return math.Cbrt(x)
		}
		return 7.787*x + 16./116
	}
	x := f((.4124*l[0] + .3576*l[1] + .1805*l[2]) / .9505)
	y := f(.2126*l[0] + .7152*l[1] + .0722*l[2])
	z := f((.0193*l[0] + .1192*l[1] + .9505*l[2]) / 1.089)
	return [3]float64{116*y - 16, 500 * (x - y), 200 * (y - z)}
}

func dist2(a, b [3]float64) float64 {
	return (a[0]-b[0])*(a[0]-b[0]) + (a[1]-b[1])*(a[1]-b[1]) + (a[2]-b[2])*(a[2]-b[2])
}

// solve löst A x = b (symmetrisch, positiv definit) mit Cholesky; A wird überschrieben
func solve(a [][]float64, b []float64) []float64 {
	n := len(b)
	for i := 0; i < n; i++ {
		for j := 0; j <= i; j++ {
			s := a[i][j]
			for k := 0; k < j; k++ {
				s -= a[i][k] * a[j][k]
			}
			if i == j {
				a[i][i] = math.Sqrt(math.Max(s, 1e-12))
			} else {
				a[i][j] = s / a[j][j]
			}
		}
	}
	x := append([]float64(nil), b...)
	for i := 0; i < n; i++ {
		for k := 0; k < i; k++ {
			x[i] -= a[i][k] * x[k]
		}
		x[i] /= a[i][i]
	}
	for i := n - 1; i >= 0; i-- {
		for k := i + 1; k < n; k++ {
			x[i] -= a[k][i] * x[k]
		}
		x[i] /= a[i][i]
	}
	return x
}
