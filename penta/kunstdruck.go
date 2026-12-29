// Copyright © 2026 Prof. Dr. Daniel Böhringer, Klinik für Augenheilkunde, Universitätsklinikum Freiburg.
// Alle Rechte vorbehalten. Nur für Forschung sowie Aus- und Weiterbildung, kein Medizinprodukt.

package penta

import (
	"fmt"
	"image"
	"image/color"
	"math"
)

// Künstlicher Ausdruck mit bekannter Form; echte Ausdrucke gehören nicht ins Repository.
type drawing struct {
	im *image.RGBA
	s  float64
}

func palette(i float64) [3]float64 { // 61 Stufen, angelehnt an eine Regenbogenskala
	k := [][3]float64{{50, 50, 50}, {175, 175, 175}, {240, 190, 245}, {230, 50, 220}, {130, 25, 105}, {200, 35, 35}, {235, 110, 50}, {240, 200, 60}, {250, 250, 90}, {128, 218, 73}, {60, 150, 40}, {30, 90, 40}, {35, 85, 100}, {20, 45, 150}, {5, 5, 230}, {80, 180, 245}, {180, 250, 250}}
	t := math.Max(0, math.Min(60, i)) / 60 * float64(len(k)-1)
	a := min(len(k)-2, int(t))
	var o [3]float64
	for c := range o {
		o[c] = k[a][c] + (t-float64(a))*(k[a+1][c]-k[a][c])
	}
	return o
}

func (d *drawing) rect(x0, y0, x1, y1 float64, c [3]float64) {
	for y := int(y0 * d.s); y < int(y1*d.s); y++ {
		for x := int(x0 * d.s); x < int(x1*d.s); x++ {
			d.im.Set(x, y, color.RGBA{uint8(c[0]), uint8(c[1]), uint8(c[2]), 255})
		}
	}
}

// text druckt Ziffern mit den Vorlagen der Bildschirmschrift; x ist die Mitte der ersten Ziffer
func (d *drawing) text(t string, x, y float64) {
	for _, r := range t {
		if r == '.' {
			d.rect(x-3, y+5, x-1, y+7, [3]float64{})
			x += 5.5
			continue
		}
		if r >= '0' && r <= '9' {
			p := newPlane(glW, glH)
			for i := range p.v {
				p.v[i] = float64(glyphs[r-'0'][i]-'0') / 9
			}
			for Y := math.Floor((y - 10) * d.s); Y <= (y+10)*d.s; Y++ {
				for X := math.Floor((x - 4.4) * d.s); X <= (x+4.4)*d.s; X++ {
					if a := p.at(X/d.s-x+glW/2, Y/d.s-y+glH/2); a > .1 {
						c := d.im.RGBAAt(int(X), int(Y))
						f := func(v uint8) uint8 { return uint8(float64(v) * (1 - a)) }
						d.im.SetRGBA(int(X), int(Y), color.RGBA{f(c.R), f(c.G), f(c.B), 255})
					}
				}
			}
		}
		x += glyphAdv
	}
}

func (d *drawing) chart(cx, cy, side, a, b float64, f func(x, y float64) float64, elevation bool) {
	for y := -refR; y <= refR; y += .5 / d.s {
		for x := -refR; x <= refR; x += .5 / d.s {
			if math.Hypot(x, y) <= refR {
				c := palette(math.Round((f(x/refR*mapMm, -y/refR*mapMm) - a) / b))
				d.im.Set(int((cx+x)*d.s), int((cy+y)*d.s), color.RGBA{uint8(c[0]), uint8(c[1]), uint8(c[2]), 255})
			}
		}
	}
	const p = .0342 * refR
	top := cy - 1.12*refR
	for i := 0; i < levels; i++ {
		y := top + float64(i)*p
		d.rect(cx+side*1.49*refR-28, y-p/2, cx+side*1.49*refR+28, y+p/2, palette(float64(i)))
		d.rect(cx+side*1.49*refR-28, y-p/2-.8, cx+side*1.49*refR+28, y-p/2+.8, [3]float64{})
	}
	for i := 0; i < levels; i += 4 { // große Felder daneben
		x := cx + 1.222*refR
		if side < 0 {
			x = cx - 1.755*refR
		}
		d.rect(x-24, top+(float64(i)-2)*p, x+24, top+(float64(i)+2)*p, palette(float64(i)))
	}
	d.rect(cx+side*1.49*refR-28, top+60.5*p+1, cx+side*1.49*refR+28, top+64*p, [3]float64{240, 240, 240})
	for _, k := range numberPos {
		v := math.Round(f(k[0]/refR*mapMm, -k[1]/refR*mapMm))
		t, sh := fmt.Sprintf("%.0f", math.Abs(v)), 0.
		if elevation && v != 0 {
			sh = 3.2
			if v > 0 {
				sh = 5.6
			}
			w := float64(len(t)) * glyphAdv / 2
			d.rect(cx+k[0]-w+sh-7, cy+k[1]-.8, cx+k[0]-w+sh-2, cy+k[1]+.8, [3]float64{})
			if v > 0 {
				d.rect(cx+k[0]-w+sh-5.3, cy+k[1]-3, cx+k[0]-w+sh-3.7, cy+k[1]+3, [3]float64{})
			}
		}
		d.text(t, cx+k[0]+sh-float64(len(t)-1)/2*glyphAdv, cy+k[1]-.7)
	}
}

// Print: Angaben für einen künstlichen Ausdruck. Höhen und Dicke in µm, Ort in mm (y nach oben).
type Print struct {
	Front, Thick func(x, y float64) float64
	BFSmm        float64
	ThickTop     float64 // Dicke am oberen Ende der Farbskala (µm)
	ThickStep    float64 // µm je Farbstufe
	FrontStep    float64 // µm je Farbstufe; 0 = 2,5
	Scale        float64 // Bildgröße, 1 = 2340 Punkte breit
	ApexUm       float64 // gedruckte Dicke am Scheitel; 0 = nicht gedruckt
	Eye          string  // R oder L: OD/OS und T/N eintragen
	MinUm        float64 // gedruckte dünnste Stelle; 0 = nicht gedruckt
}

// Synthetic zeichnet einen Ausdruck mit bekannter Form für Tests und Probeläufe; echte Ausdrucke gehören nicht ins Repository.
func Synthetic(p Print) image.Image {
	s, fs := p.Scale, p.FrontStep
	if s <= 0 {
		s = 1
	}
	if fs <= 0 {
		fs = 2.5
	}
	d := &drawing{im: image.NewRGBA(image.Rect(0, 0, int(2340*s), int(1620*s))), s: s}
	d.rect(0, 0, 2340, 1620, [3]float64{240, 240, 240})
	d.chart(1835.1, 529.7, 1, -30*fs, fs, p.Front, true)
	d.chart(1835.1, 1224.3, 1, -30*fs, fs, p.Front, true)
	d.chart(1144.2, 1224.3, -1, p.ThickTop, p.ThickStep, p.Thick, false)
	d.chart(1144.2, 529.7, -1, p.ThickTop, p.ThickStep, p.Thick, false)
	d.text(fmt.Sprintf("%.2f", p.BFSmm), 1835.1-84.5, 529.7-298)
	if p.ApexUm > 0 {
		d.text(fmt.Sprintf("%.0f", p.ApexUm), 320, 1193)
	}
	if p.MinUm > 0 {
		d.text(fmt.Sprintf("%.0f", p.MinUm), 320, 1243)
	}
	if p.Eye == "R" || p.Eye == "L" {
		w, t := "OD", "TN"
		if p.Eye == "L" {
			w, t = "OS", "NT"
		}
		for _, c := range [][2]float64{{1144.2, 1224.3}, {1835.1, 1224.3}, {1835.1, 529.7}} {
			if c[1] > 1000 {
				d.strokes(w[0], c[0]+213, c[1]-268, 18, 25)
				d.strokes(w[1], c[0]+238, c[1]-268, 18, 25)
			}
			d.strokes(t[0], c[0]-257, c[1]+258, 14, 18)
			d.strokes(t[1], c[0]+243, c[1]+258, 14, 18)
		}
	}
	return d.im
}

// strokes zeichnet einen der Buchstaben O, D, S, T, N als Linienzug in das Feld ab (x, y)
func (d *drawing) strokes(c byte, x, y, w, h float64) {
	arc := func(cx, cy, rx, ry, a, b float64) (o [][2]float64) {
		for i := 0; i <= 24; i++ {
			t := (a + (b-a)*float64(i)/24) * math.Pi / 180
			o = append(o, [2]float64{cx + rx*math.Cos(t), cy - ry*math.Sin(t)})
		}
		return
	}
	var L [][2]float64
	switch c {
	case 'O':
		L = arc(.5, .5, .5, .5, 0, 360)
	case 'D':
		L = append(append([][2]float64{{0, 0}, {.4, 0}}, arc(.4, .5, .6, .5, 90, -90)...), [2]float64{0, 1}, [2]float64{0, 0})
	case 'S':
		L = append(arc(.5, .25, .5, .25, 20, 270), arc(.5, .75, .5, .25, 90, -160)...)
	case 'T':
		L = [][2]float64{{0, 0}, {1, 0}, {.5, 0}, {.5, 1}}
	case 'N':
		L = [][2]float64{{0, 1}, {0, 0}, {1, 1}, {1, 0}}
	}
	for i := 1; i < len(L); i++ {
		for t := 0.; t <= 1; t += .02 {
			X, Y := x+w*(L[i-1][0]+t*(L[i][0]-L[i-1][0])), y+h*(L[i-1][1]+t*(L[i][1]-L[i-1][1]))
			d.rect(X-1.4, Y-1.4, X+1.4, Y+1.4, [3]float64{})
		}
	}
}
