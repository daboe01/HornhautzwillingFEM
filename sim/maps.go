// Copyright © 2026 Prof. Dr. Daniel Böhringer, Klinik für Augenheilkunde, Universitätsklinikum Freiburg.
// Alle Rechte vorbehalten. Nur für Forschung sowie Aus- und Weiterbildung, kein Medizinprodukt.

package sim

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"strings"

	"hornhautzwilling/fem"
)

// Farbskalen
var (
	// Topographie (blau = flach, grün, gelb, rot = steil)
	scaleTopo = [][4]float64{{0, 30, 50, 150}, {0.18, 40, 100, 220}, {0.36, 40, 170, 200}, {0.5, 60, 180, 80}, {0.62, 230, 220, 60}, {0.78, 240, 140, 40}, {0.9, 220, 40, 40}, {1, 140, 20, 60}}
	// divergierend (blau – weiß – rot)
	scaleDiv = [][4]float64{{0, 37, 80, 180}, {0.25, 110, 160, 230}, {0.5, 248, 248, 248}, {0.75, 240, 140, 100}, {1, 180, 30, 40}}
	// sequenziell (hell → dunkel violett) für Pachymetrie umgekehrt: dünn = rot
	scalePachy = [][4]float64{{0, 150, 20, 40}, {0.2, 230, 80, 40}, {0.4, 245, 200, 70}, {0.6, 120, 200, 120}, {0.8, 60, 140, 210}, {1, 40, 60, 150}}
	scaleSeq   = [][4]float64{{0, 245, 245, 245}, {0.3, 250, 210, 120}, {0.6, 240, 120, 50}, {1, 120, 20, 40}}
)

func colorAt(sc [][4]float64, v float64) color.RGBA {
	v = math.Max(0, math.Min(1, v))
	for i := 1; i < len(sc); i++ {
		if v <= sc[i][0] {
			w := (v - sc[i-1][0]) / (sc[i][0] - sc[i-1][0])
			return color.RGBA{uint8(sc[i-1][1] + w*(sc[i][1]-sc[i-1][1])), uint8(sc[i-1][2] + w*(sc[i][2]-sc[i-1][2])), uint8(sc[i-1][3] + w*(sc[i][3]-sc[i-1][3])), 255}
		}
	}
	l := sc[len(sc)-1]
	return color.RGBA{uint8(l[1]), uint8(l[2]), uint8(l[3]), 255}
}

func hexOf(c color.RGBA) string { return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B) }

// polarSampler interpoliert Knotenwerte auf dem Polargitter.
type polarSampler struct {
	m *fem.Mesh
}

func (p polarSampler) at(v []float64, x, y float64) float64 {
	m := p.m
	r := math.Hypot(x, y)
	if r >= m.R[m.NR] {
		return math.NaN()
	}
	i := 0
	for i < m.NR-1 && m.R[i+1] <= r {
		i++
	}
	wr := (r - m.R[i]) / (m.R[i+1] - m.R[i])
	th := math.Atan2(y, x)
	if th < 0 {
		th += 2 * math.Pi
	}
	fj := th / (2 * math.Pi) * float64(m.NM)
	j := int(math.Floor(fj))
	wj := fj - float64(j)
	val := func(ii, jj int) float64 { return v[m.Node(ii, jj)] }
	var inner float64
	if i == 0 {
		inner = v[0]
		o := val(1, j)*(1-wj) + val(1, j+1)*wj
		return inner*(1-wr) + o*wr
	}
	a := val(i, j)*(1-wj) + val(i, j+1)*wj
	b := val(i+1, j)*(1-wj) + val(i+1, j+1)*wj
	return a*(1-wr) + b*wr
}

// mapPanel zeichnet eine Karte (Rasterbild in SVG) mit Titel, Farbleiste und Gitterkreisen.
type mapSpec struct {
	Title    string
	Vals     []float64
	Lo, Hi   float64
	Scale    [][4]float64
	Unit     string
	Step     float64      // Beschriftungsschritt der Farbleiste
	Marks    [][3]float64 // Markierungen (x, y, Typ)
	Contours bool
}

func pngDataURL(img image.Image) string {
	var buf bytes.Buffer
	png.Encode(&buf, img)
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
}

// mapsSVG setzt mehrere Karten nebeneinander (Spalten cols).
func mapsSVG(m *fem.Mesh, specs []mapSpec, cols int, radiusMm float64) string {
	const S = 250.0 // Kartengröße (px)
	const pw, ph = 330.0, 320.0
	rows := (len(specs) + cols - 1) / cols
	W, H := pw*float64(cols)+10, ph*float64(rows)+30
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" width="%.0f" height="%.0f" viewBox="0 0 %.0f %.0f"><rect width="100%%" height="100%%" fill="#ffffff"/>`, W, H, W, H)
	ps := polarSampler{m}
	n := int(S)
	for k, sp := range specs {
		ox := 10 + float64(k%cols)*pw
		oy := 10 + float64(k/cols)*ph
		img := image.NewRGBA(image.Rect(0, 0, n, n))
		for py := 0; py < n; py++ {
			for px := 0; px < n; px++ {
				x := (float64(px)+0.5)/S*2*radiusMm - radiusMm
				y := radiusMm - (float64(py)+0.5)/S*2*radiusMm
				if math.Hypot(x, y) > radiusMm {
					img.Set(px, py, color.RGBA{255, 255, 255, 0})
					continue
				}
				v := ps.at(sp.Vals, x, y)
				if math.IsNaN(v) {
					img.Set(px, py, color.RGBA{230, 230, 230, 255})
					continue
				}
				t := (v - sp.Lo) / (sp.Hi - sp.Lo)
				if sp.Step > 0 {
					// Stufen wie bei Topographen
					nst := math.Round((sp.Hi - sp.Lo) / sp.Step)
					t = (math.Floor(t*nst) + 0.5) / nst
				}
				img.Set(px, py, colorAt(sp.Scale, t))
			}
		}
		fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" font-size="13" font-weight="bold" fill="%s" %s>%s</text>`, ox, oy+12, cInk, font, sp.Title)
		mx, my := ox, oy+20
		fmt.Fprintf(&b, `<image x="%.1f" y="%.1f" width="%.0f" height="%.0f" xlink:href="%s" href="%s"/>`, mx, my, S, S, pngDataURL(img), pngDataURL(img))
		cx, cy := mx+S/2, my+S/2
		sc := S / 2 / radiusMm
		for _, rr := range []float64{1.5, 3, 4.5} {
			if rr <= radiusMm {
				fmt.Fprintf(&b, `<circle cx="%.1f" cy="%.1f" r="%.1f" fill="none" stroke="#000" stroke-opacity="0.25" stroke-width="0.8"/>`, cx, cy, rr*sc)
			}
		}
		fmt.Fprintf(&b, `<line x1="%.1f" x2="%.1f" y1="%.1f" y2="%.1f" stroke="#000" stroke-opacity="0.25"/><line x1="%.1f" x2="%.1f" y1="%.1f" y2="%.1f" stroke="#000" stroke-opacity="0.25"/>`, cx-S/2, cx+S/2, cy, cy, cx, cx, cy-S/2, cy+S/2)
		for _, mk := range sp.Marks {
			px, py := cx+mk[0]*sc, cy-mk[1]*sc
			switch int(mk[2]) {
			case 0: // Kmax
				fmt.Fprintf(&b, `<path d="M%.1f %.1f l5 5 m-10 0 l5 -5 l5 -5 m-10 0 l5 5" stroke="#000" stroke-width="1.6"/>`, px-5, py-5)
			case 1: // dünnste Stelle
				fmt.Fprintf(&b, `<circle cx="%.1f" cy="%.1f" r="4" fill="none" stroke="#000" stroke-width="1.6"/>`, px, py)
			}
		}
		// Maßstab 1 mm
		fmt.Fprintf(&b, `<line x1="%.1f" x2="%.1f" y1="%.1f" y2="%.1f" stroke="#c0392b" stroke-width="2"/><text x="%.1f" y="%.1f" font-size="10" fill="#c0392b" %s>1 mm</text>`, mx+4, mx+4+sc, my+S-4, my+S-4, mx+4, my+S-8, font)
		// Farbleiste
		bx, by, bh := mx+S+12, my, S
		const nb = 40
		for q := 0; q < nb; q++ {
			t := 1 - (float64(q)+0.5)/nb
			fmt.Fprintf(&b, `<rect x="%.1f" y="%.1f" width="12" height="%.2f" fill="%s"/>`, bx, by+float64(q)*bh/nb, bh/nb+0.5, hexOf(colorAt(sp.Scale, t)))
		}
		for q := 0; q <= 4; q++ {
			v := sp.Hi - float64(q)/4*(sp.Hi-sp.Lo)
			fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" font-size="10" fill="%s" %s>%s</text>`, bx+15, by+float64(q)*bh/4+4, cInk2, font, trimNum(v))
		}
		fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" font-size="10" fill="%s" %s>%s</text>`, bx-2, by+bh+14, cInk2, font, sp.Unit)
	}
	fmt.Fprintf(&b, `<text x="10" y="%.0f" font-size="10" fill="%s" %s>Draufsicht wie beim Topographen (oben = superior, rechts = 0°). Kreise 3/6/9 mm Ø. ✕ Kmax, ○ dünnste Stelle.</text>`, H-8, cInk2, font)
	b.WriteString("</svg>")
	return b.String()
}

func trimNum(v float64) string {
	s := fmt.Sprintf("%.1f", v)
	if math.Abs(v) >= 100 {
		s = fmt.Sprintf("%.0f", v)
	}
	s = strings.TrimSuffix(s, ".0")
	return strings.Replace(s, ".", ",", 1)
}
