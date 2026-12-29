// Copyright © 2026 Prof. Dr. Daniel Böhringer, Klinik für Augenheilkunde, Universitätsklinikum Freiburg.
// Alle Rechte vorbehalten. Nur für Forschung sowie Aus- und Weiterbildung, kein Medizinprodukt.

// Package penta liest Pentacam-Ausdrucke „4 Maps Refractive" (Bild): Die Farben der Höhen- und Dickenkarte werden
// über die im selben Bild gedruckte Farbskala in µm zurückgerechnet und an den aufgedruckten Zahlen geprüft.
package penta

import (
	"fmt"
	"math"
)

// Bezugsmaße des Ausdrucks (Vorlage 2340 Punkte breit): Kartenradius 4,5 mm = refR
const (
	refR   = 261.2
	mapMm  = 4.5
	gridN  = 181 // Karte 181 × 181 Punkte
	gridD  = .05 // mm
	levels = 61  // Felder der Farbskala
)

type mapKind int

const (
	front mapKind = iota
	back
	thick
)

// Lage der aufgedruckten Zahlen, bezogen auf die Kartenmitte (y nach unten)
var numberPos = [][2]float64{{0, -175}, {-75, -156}, {76, -156}, {-136, -108}, {0, -116}, {137, -108}, {-83, -82}, {83, -82}, {-168, -38}, {-41, -38}, {41, -38}, {169, -38}, {-115, 1}, {0, 1}, {116, 1},
	{-168, 41}, {-41, 41}, {41, 41}, {169, 41}, {-83, 83}, {83, 83}, {-136, 109}, {0, 117}, {137, 109}, {-75, 157}, {76, 157}, {0, 175}}

func gridXY(i int) (x, y float64) { // mm, y nach oben
	return float64(i%gridN-gridN/2) * gridD, -float64(i/gridN-gridN/2) * gridD
}

type layout struct {
	c [3][2]float64 // Mitten von Vorderfläche, Rückfläche, Dicke
	s float64       // Bildpunkte je Bezugspunkt
}

// locate sucht die vier runden Karten
func locate(im *rgbImage) (*layout, bool) {
	const W = 1200
	f := float64(im.w) / W
	H := int(math.Round(float64(im.h) / f))
	if H < 200 {
		return nil, false
	}
	m := make([]bool, W*H)
	n := max(1, int(math.Round(f)))
	for y := 0; y < H; y++ {
		for x := 0; x < W; x++ {
			var c [3]float64
			for a := 0; a < n; a++ {
				for b := 0; b < n; b++ {
					v := im.at((float64(x)+(float64(a)+.5)/float64(n))*f-.5, (float64(y)+(float64(b)+.5)/float64(n))*f-.5)
					c[0], c[1], c[2] = c[0]+v[0], c[1]+v[1], c[2]+v[2]
				}
			}
			m[y*W+x] = (math.Max(c[0], math.Max(c[1], c[2]))-math.Min(c[0], math.Min(c[1], c[2])))/float64(n*n) > 45
		}
	}
	m = erode(dilate(m, W, H, 2), W, H, 2)
	fill := append([]bool(nil), m...) // graue und schwarze Kartenteile sind farblos: Löcher und Kerben nur über die Hülle ausgeglichen
	fill = dilate(erode(fill, W, H, 4), W, H, 4)
	type circ struct{ x, y, d float64 }
	var c []circ
	var ds []float64
	for _, b := range components(fill, W, H) {
		w, h := float64(b.x1-b.x0), float64(b.y1-b.y0)
		if w > 100 && w < 500 && w/h > .85 && w/h < 1.18 {
			c = append(c, circ{float64(b.x0+b.x1) / 2, float64(b.y0+b.y1) / 2, math.Max(w, h)})
			ds = append(ds, math.Max(w, h))
		}
	}
	if len(c) < 2 {
		return nil, false
	}
	d := median(ds)
	rows := func(get func(circ) float64) []float64 {
		var v []float64
		for _, q := range c {
			if math.Abs(q.d/d-1) < .08 {
				v = append(v, get(q))
			}
		}
		var g [][]float64
		for len(v) > 0 { // kleinsten Rest nehmen, Nahes zusammenfassen
			lo := v[0]
			for _, x := range v {
				lo = math.Min(lo, x)
			}
			var in, out []float64
			for _, x := range v {
				if x < lo+.25*d {
					in = append(in, x)
				} else {
					out = append(out, x)
				}
			}
			g, v = append(g, in), out
		}
		var o []float64
		for _, x := range g {
			o = append(o, median(x)*f)
		}
		return o
	}
	x, y := rows(func(q circ) float64 { return q.x }), rows(func(q circ) float64 { return q.y })
	R := d / 2 * f
	if len(x) != 2 || len(y) != 2 || (x[1]-x[0])/R < 2.4 || (x[1]-x[0])/R > 2.9 || (y[1]-y[0])/R < 2.4 || (y[1]-y[0])/R > 3.2 {
		return nil, false
	}
	return &layout{c: [3][2]float64{front: {x[1], y[0]}, back: {x[1], y[1]}, thick: {x[0], y[1]}}, s: R / refR}, true
}

// colourScale liest die 61 Felder der gedruckten Farbskala neben der Karte (oberstes zuerst)
func colourScale(im *rgbImage, L *layout, q mapKind) ([][3]float64, bool) {
	c, R := L.c[q], L.s*refR
	z := 1.
	if q == thick {
		z = -1
	}
	// Helligkeit auf einem feinen Streifen über die Skala
	const y0, dy, ny = -1.6, .003, 1034
	xs := make([]float64, 0, 19)
	for x := 1.38; x < 1.60; x += .012 {
		xs = append(xs, x*z)
	}
	G := make([][]float64, len(xs))
	for i, x := range xs {
		G[i] = make([]float64, ny)
		for j := range G[i] {
			G[i][j] = lum(im.at(c[0]+x*R, c[1]+(y0+float64(j)*dy)*R))
		}
	}
	at := func(g []float64, y float64) float64 {
		return g[min(ny-1, max(0, int(math.Round((y-y0)/dy))))]
	}
	best, bx, by, bp := -1e9, 0., 0., 0.
	try := func(p float64) {
		for i, x := range xs {
			for y := -1.5; y < 1.45-60.5*p; y += .004 {
				a, b := 0., 0.
				for j := 0; j < levels; j++ {
					t := y + float64(j)*p
					a += at(G[i], t)
					b += at(G[i], t+.5*p) + at(G[i], t-.5*p)
				}
				if s := (a - .5*b) / levels; s > best {
					best, bx, by, bp = s, x, y, p
				}
			}
		}
	}
	for p := .0325; p < .0360; p += .0001 {
		try(p)
	}
	for p := .0385; p < .0420; p += .0001 {
		try(p)
	}
	if best < 25 {
		return nil, false
	}
	colour := func(x, y, hx, hy float64) [3]float64 {
		var v [3][]float64
		for a := -1; a <= 1; a++ {
			for b := -2; b <= 2; b++ {
				q := im.at(c[0]+(x+hx*float64(b)/2)*R, c[1]+(y+hy*float64(a))*R)
				for k := range v {
					v[k] = append(v[k], q[k])
				}
			}
		}
		return [3]float64{median(v[0]), median(v[1]), median(v[2])}
	}
	F := func(i int) ([3]float64, bool) {
		y := by + float64(i)*bp
		return colour(bx, y, .012, .15*bp), y > -1.62 && y < 1.5
	}
	spread := func(v [3]float64) (lo, d float64) {
		lo = math.Min(v[0], math.Min(v[1], v[2]))
		return lo, math.Max(v[0], math.Max(v[1], v[2])) - lo
	}
	end := 30 // unter dem letzten Feld steht ein heller, farbloser Kasten
	for {
		v, ok := F(end + 1)
		lo, d := spread(v)
		if !ok || lo > 222 || (lo > 150 && d < 22) {
			break
		}
		end++
	}
	a := end - levels + 1
	if by+float64(a)*bp <= -1.62 {
		return nil, false
	}
	P := make([][3]float64, levels)
	for i := range P {
		P[i], _ = F(a + i)
	}
	// In kleinen Bildern dunkeln die Trennlinien die feinen Felder ab: an den großen Feldern daneben (jede vierte Stufe) ausgleichen
	wx := 1.222
	if z < 0 {
		wx = -1.755
	}
	var O [16][3]float64
	var ok [16]bool
	for i := range O {
		O[i] = colour(wx, by+float64(a+4*i)*bp, .012, .8*bp)
		ok[i] = math.Sqrt(dist2(lab(O[i]), lab(P[4*i]))) < 45
	}
	var A [3][]float64
	count := func() (n int) {
		for _, v := range ok {
			if v {
				n++
			}
		}
		return
	}
	apply := func(p [3]float64) (o [3]float64) {
		for k := range o {
			o[k] = math.Max(0, math.Min(255, A[k][0]*p[0]+A[k][1]*p[1]+A[k][2]*p[2]+A[k][3]*40))
		}
		return
	}
	fitted := false
	for it := 0; it < 3 && count() >= 11; it++ {
		for k := 0; k < 3; k++ {
			M := make([][]float64, 4)
			b := make([]float64, 4)
			for i := range M {
				M[i] = make([]float64, 4)
				M[i][i] = 60
			}
			b[k] = 60
			for i := range O {
				if ok[i] {
					r := [4]float64{P[4*i][0], P[4*i][1], P[4*i][2], 40}
					for u := range r {
						b[u] += r[u] * O[i][k]
						for w := range r {
							M[u][w] += r[u] * r[w]
						}
					}
				}
			}
			A[k] = solve(M, b)
		}
		fitted = true
		e := make([]float64, 16)
		for i := range e {
			e[i] = math.Sqrt(dist2(lab(apply(P[4*i])), lab(O[i])))
		}
		g, same := math.Max(12, 2.5*median(e)), true
		for i := range ok {
			if v := e[i] < g; v != ok[i] {
				ok[i], same = v, false
			}
		}
		if same {
			break
		}
	}
	if fitted && count() >= 11 {
		N := make([][3]float64, levels)
		for i := range N {
			N[i] = apply(P[i])
		}
		for i := range N { // Rest an den großen Feldern stufenweise verteilen
			lo, hi := -1, -1
			for j := 0; j < 16; j++ {
				if ok[j] && 4*j <= i {
					lo = j
				}
				if ok[j] && 4*j >= i && hi < 0 {
					hi = j
				}
			}
			if lo < 0 {
				lo = hi
			}
			if hi < 0 {
				hi = lo
			}
			t := 0.
			if hi > lo {
				t = float64(i-4*lo) / float64(4*(hi-lo))
			}
			for k := range P[i] {
				r := (1-t)*(O[lo][k]-apply(P[4*lo])[k]) + t*(O[hi][k]-apply(P[4*hi])[k])
				N[i][k] = math.Max(0, math.Min(255, N[i][k]+r))
			}
		}
		P = N
	}
	return P, true
}

// decode ordnet jedem Punkt der Karte eine Stufe der Farbskala zu (0 bis 60); Schrift, Linien und Unlesbares = NaN
func decode(im *rgbImage, L *layout, q mapKind, P [][3]float64) []float64 {
	const n = 541
	c := L.c[q]
	a := make([][3]float64, n*n)
	h := newPlane(n, n)
	for j := 0; j < n; j++ {
		for i := 0; i < n; i++ {
			v := im.at(c[0]+float64(i-n/2)*L.s, c[1]+float64(j-n/2)*L.s)
			a[j*n+i], h.v[j*n+i] = v, lum(v)
		}
	}
	cl, op := h.closing(7), h.opening(7)
	ink := make([]bool, n*n)
	for i, v := range h.v {
		p := a[i]
		sat := math.Max(p[0], math.Max(p[1], p[2])) - math.Min(p[0], math.Min(p[1], p[2]))
		ink[i] = cl.v[i]-v > 9 || (v-op.v[i] > 9 && sat < 70)
	}
	ink = dilate(ink, n, n, 2)
	ip := newPlane(n, n)
	for i, v := range ink {
		if v {
			ip.v[i] = 1
		}
	}
	S := make([][3]float64, len(P))
	for i := range P {
		S[i] = lab(P[i])
	}
	o := make([]float64, gridN*gridN)
	white := make([]bool, len(o))
	for i := range o {
		o[i] = math.NaN()
		x, y := gridXY(i)
		if math.Hypot(x, y) > 4.35 {
			continue
		}
		u, w := x/mapMm*refR, -y/mapMm*refR
		F := lab(im.at(c[0]+u*L.s, c[1]+w*L.s))
		if F[0] > 84 && math.Hypot(F[1], F[2]) < 14 {
			white[i] = true
		}
		if ip.at(u+n/2, w+n/2) > .2 {
			continue
		}
		bd, bv := math.Inf(1), 0.
		for k := 0; k+1 < len(S); k++ {
			var B, D [3]float64
			bb, pb := 0., 0.
			for t := range B {
				B[t], D[t] = S[k+1][t]-S[k][t], F[t]-S[k][t]
				bb += B[t] * B[t]
				pb += B[t] * D[t]
			}
			t := math.Max(0, math.Min(1, pb/math.Max(bb, 1e-6)))
			if bb > 900 {
				t = math.Round(t) // Farbsprung in der Skala: keine Zwischenwerte
			}
			e := 0.
			for r := range B {
				e += (D[r] - t*B[r]) * (D[r] - t*B[r])
			}
			if e < bd {
				bd, bv = e, float64(k)+t
			}
		}
		if bd <= 196 {
			o[i] = bv
		}
	}
	for i, w := range dilate(white, gridN, gridN, 3) {
		if w {
			o[i] = math.NaN()
		}
	}
	// einzelne falsch zugeordnete Farben entfernen
	r := append([]float64(nil), o...)
	var v []float64
	for i := range o {
		if math.IsNaN(o[i]) {
			continue
		}
		x, y := i%gridN, i/gridN
		v = append(v[:0], o[i])
		for _, dy := range [4]int{-3, -1, 1, 3} {
			for _, dx := range [4]int{-3, -1, 1, 3} {
				if X, Y := x+dx, y+dy; X >= 0 && Y >= 0 && X < gridN && Y < gridN && !math.IsNaN(o[Y*gridN+X]) {
					v = append(v, o[Y*gridN+X])
				}
			}
		}
		if math.Abs(o[i]-median(v)) > 6 {
			r[i] = math.NaN()
		}
	}
	return r
}

// around: Mittel und Streuung der lesbaren Stufen im Umkreis r (mm)
func around(v []float64, x, y, r float64) (mean, sd float64, n int) {
	i0, j0 := int(math.Round(x/gridD))+gridN/2, int(math.Round(-y/gridD))+gridN/2
	k := int(r/gridD) + 1
	s, q := 0., 0.
	for j := max(0, j0-k); j <= min(gridN-1, j0+k); j++ {
		for i := max(0, i0-k); i <= min(gridN-1, i0+k); i++ {
			gx, gy := gridXY(j*gridN + i)
			if w := v[j*gridN+i]; !math.IsNaN(w) && math.Hypot(gx-x, gy-y) <= r {
				s, q, n = s+w, q+w*w, n+1
			}
		}
	}
	if n == 0 {
		return math.NaN(), 0, 0
	}
	mean = s / float64(n)
	return mean, math.Sqrt(math.Max(0, q/float64(n)-mean*mean)), n
}

func describe(k mapKind) string {
	return [...]string{"Vorderfläche", "Rückfläche", "Dicke"}[k]
}

func percent(v float64) string { return fmt.Sprintf("%.0f %%", 100*v) }
