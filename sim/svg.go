// Copyright © 2026 Prof. Dr. Daniel Böhringer, Klinik für Augenheilkunde, Universitätsklinikum Freiburg.
// Alle Rechte vorbehalten. Nur für Forschung sowie Aus- und Weiterbildung, kein Medizinprodukt.

package sim

import (
	"fmt"
	"math"
	"strings"
)

// Farben (validierte kategoriale Reihenfolge) und Textfarben
const (
	cS1   = "#257de0"
	cS2   = "#f47230"
	cS3   = "#00b894"
	cS4   = "#f2a600"
	cInk  = "#191919"
	cInk2 = "#666666"
	cGrid = "#e6e6e6"
	font  = `font-family="Helvetica, Arial, sans-serif"`
)

type chart struct {
	b              strings.Builder
	W, H           float64
	l, r, t, bm    float64
	x0, x1, y0, y1 float64
}

func newChart(W, H, x0, x1, y0, y1 float64) *chart {
	c := &chart{W: W, H: H, l: 52, r: 16, t: 28, bm: 40, x0: x0, x1: x1, y0: y0, y1: y1}
	fmt.Fprintf(&c.b, `<svg xmlns="http://www.w3.org/2000/svg" width="%.0f" height="%.0f" viewBox="0 0 %.0f %.0f"><rect width="100%%" height="100%%" fill="#ffffff"/>`, W, H, W, H)
	return c
}
func (c *chart) X(v float64) float64 { return c.l + (v-c.x0)/(c.x1-c.x0)*(c.W-c.l-c.r) }
func (c *chart) Y(v float64) float64 { return c.H - c.bm - (v-c.y0)/(c.y1-c.y0)*(c.H-c.t-c.bm) }

func (c *chart) axes(xt, yt []float64, xfmt, yfmt func(float64) string, xlabel, ylabel, title string) {
	for _, v := range yt {
		y := c.Y(v)
		fmt.Fprintf(&c.b, `<line x1="%.1f" x2="%.1f" y1="%.1f" y2="%.1f" stroke="%s" stroke-width="1"/>`, c.l, c.W-c.r, y, y, cGrid)
		fmt.Fprintf(&c.b, `<text x="%.1f" y="%.1f" font-size="11" fill="%s" text-anchor="end" %s>%s</text>`, c.l-6, y+4, cInk2, font, yfmt(v))
	}
	for _, v := range xt {
		x := c.X(v)
		fmt.Fprintf(&c.b, `<line x1="%.1f" x2="%.1f" y1="%.1f" y2="%.1f" stroke="%s" stroke-width="1"/>`, x, x, c.H-c.bm, c.H-c.bm+4, cInk2)
		fmt.Fprintf(&c.b, `<text x="%.1f" y="%.1f" font-size="11" fill="%s" text-anchor="middle" %s>%s</text>`, x, c.H-c.bm+17, cInk2, font, xfmt(v))
	}
	fmt.Fprintf(&c.b, `<line x1="%.1f" x2="%.1f" y1="%.1f" y2="%.1f" stroke="%s" stroke-width="1"/>`, c.l, c.W-c.r, c.H-c.bm, c.H-c.bm, cInk2)
	fmt.Fprintf(&c.b, `<text x="%.1f" y="%.1f" font-size="11" fill="%s" text-anchor="middle" %s>%s</text>`, (c.l+c.W-c.r)/2, c.H-6, cInk2, font, xlabel)
	fmt.Fprintf(&c.b, `<text x="12" y="%.1f" font-size="11" fill="%s" text-anchor="middle" transform="rotate(-90 12 %.1f)" %s>%s</text>`, (c.t+c.H-c.bm)/2, cInk2, (c.t+c.H-c.bm)/2, font, ylabel)
	fmt.Fprintf(&c.b, `<text x="%.1f" y="17" font-size="13" font-weight="bold" fill="%s" %s>%s</text>`, c.l, cInk, font, title)
}

func (c *chart) line(xs, ys []float64, col string, dash string, w float64) {
	var pts []string
	for i := range xs {
		if math.IsNaN(ys[i]) {
			continue
		}
		y := math.Max(c.y0, math.Min(c.y1, ys[i]))
		if c.y0 > c.y1 {
			y = math.Max(c.y1, math.Min(c.y0, ys[i]))
		}
		if xs[i] < math.Min(c.x0, c.x1)-1e-9 || xs[i] > math.Max(c.x0, c.x1)+1e-9 {
			continue
		}
		pts = append(pts, fmt.Sprintf("%.1f,%.1f", c.X(xs[i]), c.Y(y)))
	}
	da := ""
	if dash != "" {
		da = fmt.Sprintf(` stroke-dasharray="%s"`, dash)
	}
	fmt.Fprintf(&c.b, `<polyline points="%s" fill="none" stroke="%s" stroke-width="%.1f" stroke-linejoin="round"%s/>`, strings.Join(pts, " "), col, w, da)
}

func (c *chart) legend(items [][3]string, x, y float64) {
	for i, it := range items {
		yy := y + float64(i)*16
		da := ""
		if it[2] != "" {
			da = fmt.Sprintf(` stroke-dasharray="%s"`, it[2])
		}
		fmt.Fprintf(&c.b, `<line x1="%.1f" x2="%.1f" y1="%.1f" y2="%.1f" stroke="%s" stroke-width="2"%s/>`, x, x+22, yy, yy, it[1], da)
		fmt.Fprintf(&c.b, `<text x="%.1f" y="%.1f" font-size="11" fill="%s" %s>%s</text>`, x+28, yy+4, cInk, font, it[0])
	}
}

func (c *chart) end() string { c.b.WriteString("</svg>"); return c.b.String() }

func niceCeil(v float64) float64 {
	e := math.Pow(10, math.Floor(math.Log10(v)))
	for _, m := range []float64{1, 2, 2.5, 5, 10} {
		if m*e >= v {
			return m * e
		}
	}
	return 10 * e
}

func niceStep(x float64) float64 {
	p := math.Pow(10, math.Floor(math.Log10(x)))
	for _, m := range []float64{1, 2, 5, 10} {
		if m*p >= x {
			return m * p
		}
	}
	return 10 * p
}
