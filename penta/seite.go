// Copyright © 2026 Prof. Dr. Daniel Böhringer, Klinik für Augenheilkunde, Universitätsklinikum Freiburg.
// Alle Rechte vorbehalten. Nur für Forschung sowie Aus- und Weiterbildung, kein Medizinprodukt.

package penta

import "math"

// Seite des Auges ohne Texterkennung von außen: OD/OS im Feld der Dicken- und Rückflächenkarte, dazu T (temporal) und N
// (nasal) unter den Karten. Unterschieden werden nur diese wenigen Buchstaben, und zwar an ihrer Form (Löcher, gerade
// Kanten, Lücken) statt an Schablonen; Schriftart und Größe spielen deshalb kaum eine Rolle. Was nicht eindeutig ist,
// zählt nicht. Die Seite gilt erst bei zwei übereinstimmenden Funden ohne Widerspruch, sonst bleibt sie leer.
func readSide(im *rgbImage, L *layout) string {
	n := map[string]int{}
	for _, k := range []mapKind{thick, back} { // Kasten relativ zur Kartenmitte in Bezugsmaßen
		n[eyeWord(letters(im, L.c[k][0]+(1335-1144.2)*L.s, L.c[k][1]+(945-1224.3)*L.s, 90*L.s, 50*L.s))]++
	}
	for _, k := range []mapKind{thick, back, front} {
		var t [2]string
		for i, x := range [2]float64{-250, 250} {
			t[i] = nasalTemporal(letters(im, L.c[k][0]+(x-22)*L.s, L.c[k][1]+246*L.s, 44*L.s, 40*L.s))
		}
		n[map[[2]string]string{{"T", "N"}: "R", {"N", "T"}: "L"}[t]]++
	}
	switch r, l := n["R"], n["L"]; {
	case r >= 2 && l == 0:
		return "R"
	case l >= 2 && r == 0:
		return "L"
	}
	return ""
}

// letter: ein Buchstabe, auf 24 × 32 Felder gebracht
type letter struct {
	w, h float64 // Größe in Bezug auf den Kasten
	m    [ltH][ltW]bool
	hole float64 // Fläche des größten eingeschlossenen Lochs, Anteil am Buchstabenfeld
	n    int     // Zahl der Löcher
}

const ltW, ltH = 24, 32

// letters zerlegt den Kasten in Buchstaben, von links nach rechts; versucht dunkle und helle Schrift. Liefert alle Lesarten.
func letters(im *rgbImage, x0, y0, w, h float64) (out [][]letter) {
	const H = 120
	W := int(math.Round(H * w / h))
	g := newPlane(W, H)
	for i := range g.v {
		g.v[i] = lum(im.at(x0+(float64(i%W)+.5)/float64(W)*w-.5, y0+(float64(i/W)+.5)/H*h-.5))
	}
	bg := median(g.v)
	for _, sgn := range [2]float64{1, -1} {
		d := make([]float64, len(g.v))
		for i, v := range g.v {
			d[i] = sgn * (bg - v)
		}
		top := quantile(d, .99)
		if top < 40 {
			continue
		}
		ink := make([]bool, len(d))
		for i, v := range d {
			ink[i] = v > .5*top
		}
		var l []letter
		bad := false
		for _, b := range components(ink, W, H) {
			bw, bh := b.x1-b.x0, b.y1-b.y0
			if bw*bh < 60 {
				continue // Körnung
			}
			if b.x0 == 0 || b.y0 == 0 || b.x1 == W || b.y1 == H {
				if bw > W/2 || bh > H/2 {
					continue // Rahmen
				}
				bad = true // angeschnittene Schrift
				continue
			}
			if bh < H/5 || float64(bw) < .3*float64(bh) || float64(bw) > 1.6*float64(bh) {
				continue
			}
			l = append(l, newLetter(ink, W, b))
		}
		if len(l) > 0 && !bad {
			for i := range l { // von links nach rechts
				for j := i + 1; j < len(l); j++ {
					if l[j].w < l[i].w {
						l[i], l[j] = l[j], l[i]
					}
				}
			}
			out = append(out, l)
		}
	}
	return
}

func newLetter(ink []bool, W int, b box) (l letter) {
	l.w, l.h = float64(b.x0), float64(b.y1-b.y0)
	bw, bh := b.x1-b.x0, b.y1-b.y0
	for j := range l.m {
		for i := range l.m[j] {
			l.m[j][i] = ink[(b.y0+(2*j+1)*bh/(2*ltH))*W+b.x0+(2*i+1)*bw/(2*ltW)]
		}
	}
	// Löcher in voller Auflösung: heller Rest, der den Rand nicht berührt
	pw, ph := bw+2, bh+2
	free := make([]bool, pw*ph)
	for j := 0; j < ph; j++ {
		for i := 0; i < pw; i++ {
			in := i > 0 && j > 0 && i <= bw && j <= bh
			free[j*pw+i] = !in || !ink[(b.y0+j-1)*W+b.x0+i-1]
		}
	}
	for _, c := range components(free, pw, ph) {
		if c.x0 == 0 {
			continue
		}
		if a := float64((c.x1-c.x0)*(c.y1-c.y0)) / float64(bw*bh); a > .01 {
			l.n++
			l.hole = math.Max(l.hole, a)
		}
	}
	return
}

// part: Anteil der Schwärzung im Teilfeld (Grenzen als Anteile von Breite und Höhe)
func (l *letter) part(x0, x1, y0, y1 float64) float64 {
	n, s := 0, 0
	for j := int(y0 * ltH); j < int(y1*ltH); j++ {
		for i := int(x0 * ltW); i < int(x1*ltW); i++ {
			n++
			if l.m[j][i] {
				s++
			}
		}
	}
	return float64(s) / float64(max(n, 1))
}

// edge: Anteil der Zeilen, in denen der äußere Streifen (Anteil f der Breite) links oder rechts Schwärzung enthält
func (l *letter) edge(left bool, f, y0, y1 float64) float64 {
	n, s, w := 0, 0, int(f*ltW)
	for j := int(y0 * ltH); j < int(y1*ltH); j++ {
		n++
		for i := 0; i < w; i++ {
			k := i
			if !left {
				k = ltW - 1 - i
			}
			if l.m[j][k] {
				s++
				break
			}
		}
	}
	return float64(s) / float64(max(n, 1))
}

// ring: O und D haben genau ein großes Loch
func (l *letter) ring() bool { return l.n == 1 && l.hole > .2 }

// isS: kein Loch, oben rechts und unten links offen, die Gegenseiten geschlossen
func (l *letter) isS() bool {
	return l.n == 0 && l.edge(true, .2, .56, .66) < .35 && l.edge(false, .2, .34, .44) < .35 &&
		l.edge(true, .3, .2, .36) > .7 && l.edge(false, .3, .64, .8) > .7 && l.part(.3, .7, 0, .16) > .5 && l.part(.3, .7, .84, 1) > .5
}

func eyeWord(R [][]letter) string {
	r := ""
	for _, l := range R {
		if len(l) != 2 || math.Abs(l[0].h/l[1].h-1) > .15 || !l[0].ring() {
			continue
		}
		v := ""
		if l[1].ring() && l[1].edge(true, .12, .05, .95) > .9 {
			v = "R" // D: durchgehend gerade linke Kante
		} else if l[1].isS() {
			v = "L"
		}
		if v != "" && r != "" && r != v {
			return ""
		}
		if v != "" {
			r = v
		}
	}
	return r
}

func nasalTemporal(R [][]letter) string {
	for _, l := range R {
		if len(l) != 1 || l[0].n > 0 {
			continue
		}
		c := &l[0]
		if c.part(.4, .6, .2, 1) > .75 && c.part(0, .25, .4, 1) < .1 && c.part(.75, 1, .4, 1) < .1 && c.part(0, 1, 0, .1) > .8 {
			return "T"
		}
		if c.edge(true, .2, 0, 1) > .95 && c.edge(false, .2, 0, 1) > .95 && c.part(.35, .65, 0, .15) < .35 && c.part(.35, .65, .85, 1) < .35 &&
			c.part(.25, .5, .25, .5) > .2 && c.part(.5, .75, .5, .75) > .2 && c.part(.55, .75, .05, .3) < .2 {
			return "N"
		}
	}
	return ""
}
