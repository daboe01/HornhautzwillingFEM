// Copyright © 2026 Prof. Dr. Daniel Böhringer, Klinik für Augenheilkunde, Universitätsklinikum Freiburg.
// Alle Rechte vorbehalten. Nur für Forschung sowie Aus- und Weiterbildung, kein Medizinprodukt.

// Package pentacam verbindet den Kartenleser (penta) mit dem Zwilling: vom Ausdruck zur Konfiguration des Auges und zur
// individuellen Crosslinking-Grenze. Benutzt vom Server (POST /api/pentacam) und vom Stapellauf (cmd/pentacam).
//
// Datenschutz: Kopfzeile und Patientenfeld des Ausdrucks werden nicht gelesen, nicht gespeichert und nicht ausgegeben.
package pentacam

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"
	"os/exec"
	"time"

	"hornhautzwilling/cornea"
	"hornhautzwilling/penta"
)

// Options: Angaben zur Auswertung.
type Options struct {
	BFSmm      float64 // 0 = aus dem Ausdruck
	EpiUm      float64 // Epitheldicke (µm)
	SoakUm     float64 // Entquellung vom Abrasio bis zum UV-Beginn (µm)
	RuleUm     float64 // pauschale Regel (µm Stroma)
	Protocol   string
	LossMaxPct float64 // hinnehmbarer Zelltod an der dünnsten Stelle (%)
	ToleranceX float64 // Faktor auf die Schadensschwelle
}

// DefaultOptions: Standardannahmen. Die Entquellung ist dieselbe, mit der die Schadenskurve an Kymionis 2012 geeicht ist.
func DefaultOptions() Options {
	c := cornea.Default()
	return Options{EpiUm: c.Eye.EpiUm, SoakUm: cornea.CXLSoakThinUm, RuleUm: 400, Protocol: c.CXL.Protocol, LossMaxPct: c.CXL.EndoLossMaxPct, ToleranceX: c.CXL.EndoToleranceX}
}

// Check weist unsinnige Angaben zurück.
func (o Options) Check() error {
	in := func(v, lo, hi float64) bool { return v >= lo && v <= hi } // NaN fällt durch
	switch {
	case o.BFSmm != 0 && !in(o.BFSmm, 5, 11):
		return errors.New("bfs: erlaubt sind 5 bis 11 mm")
	case !in(o.EpiUm, 0, 100):
		return errors.New("epithel: erlaubt sind 0 bis 100 µm")
	case !in(o.SoakUm, -200, 200):
		return errors.New("entquellung: erlaubt sind -200 bis 200 µm")
	case !in(o.RuleUm, 200, 600):
		return errors.New("regel: erlaubt sind 200 bis 600 µm")
	case !in(o.LossMaxPct, 0.01, 50):
		return errors.New("zelltod: erlaubt sind 0,01 bis 50 %")
	case !in(o.ToleranceX, 0.1, 10):
		return errors.New("toleranz: erlaubt sind 0,1 bis 10")
	case cornea.ProtocolByKey(o.Protocol).Key != o.Protocol:
		return fmt.Errorf("protokoll: unbekannt; erlaubt sind %s", keys())
	case cornea.ProtocolByKey(o.Protocol).EpiOn || cornea.ProtocolByKey(o.Protocol).ELZA:
		return errors.New("protokoll: die Endothelgrenze gilt nur für Protokolle mit Abrasio und gleichmäßiger Bestrahlung")
	}
	return nil
}

func keys() (s string) {
	for _, p := range cornea.Protocols {
		if !p.EpiOn && !p.ELZA {
			s += p.Key + " "
		}
	}
	return
}

// CXL: individuelle Grenze für dieses Auge. Alle Dicken an der dünnsten Stelle in µm.
type CXL struct {
	Protocol     string  `json:"protocol"`
	StromaUm     float64 `json:"stromaUm"`     // nach Abrasio, vor Riboflavin
	StromaUVUm   float64 `json:"stromaUvUm"`   // bei UV-Beginn
	LossPct      float64 `json:"lossPct"`      // vorhergesagter Zelltod beim vollen Protokoll (%)
	LimitUVUm    float64 `json:"limitUvUm"`    // individuelle Grenze: Stroma bei UV-Beginn, ab dem das volle Protokoll vertretbar ist
	LimitPrintUm float64 `json:"limitPrintUm"` // dieselbe Grenze als dünnste Stelle im Ausdruck (mit Epithel)
	MaxMin       float64 `json:"maxMin"`       // längste vertretbare Bestrahlung (min), höchstens das Protokoll
	FullMin      float64 `json:"fullMin"`      // Dauer des Protokolls (min)
	DepthUm      float64 `json:"depthUm"`      // vernetzte Tiefe bei dieser Dauer (µm; 0 = Demarkation nicht erreicht)
	RuleBefore   bool    `json:"ruleBefore"`   // pauschale Regel erfüllt, gemessen nach Abrasio vor Riboflavin
	RuleAtUV     bool    `json:"ruleAtUv"`     // pauschale Regel erfüllt, gemessen bei UV-Beginn
	Individual   bool    `json:"individual"`   // volles Protokoll hält den hinnehmbaren Zelltod ein
}

// Evaluate rechnet die individuelle Grenze aus der dünnsten Stelle (µm mit Epithel).
func Evaluate(thinnestUm float64, o Options) CXL {
	pr := cornea.ProtocolByKey(o.Protocol)
	c := cornea.Default().CXL
	c.Protocol, c.EndoLossMaxPct, c.EndoToleranceX, c.SoakUm = o.Protocol, o.LossMaxPct, o.ToleranceX, o.SoakUm
	r := CXL{Protocol: o.Protocol, StromaUm: thinnestUm - o.EpiUm, FullMin: pr.UVMin}
	pl := cornea.NewPlan(c, pr, r.StromaUm)
	r.StromaUVUm = pl.UVStartUm
	r.LossPct = pl.B.EndoLossPctX(o.ToleranceX)
	r.LimitUVUm = pl.SafeUm - o.SoakUm
	r.LimitPrintUm = pl.SafeUm + o.EpiUm
	r.MaxMin = math.Min(pl.EndoMin, pr.UVMin)
	b := pl.B
	b.Minutes = r.MaxMin
	r.DepthUm = math.Min(b.DepthFor(pl.YieldCrit), math.Max(r.StromaUVUm, 0))
	r.RuleBefore, r.RuleAtUV = r.StromaUm >= o.RuleUm, r.StromaUVUm >= o.RuleUm
	r.Individual = r.LossPct <= o.LossMaxPct
	return r
}

// Befund: Ergebnis für einen Ausdruck.
type Befund struct {
	OK          bool           `json:"ok"` // Dicke verwendbar, Grenze gerechnet
	Reason      string         `json:"reason"`
	Eye         string         `json:"eye"` // R, L oder leer
	ApexUm      float64        `json:"apexUm"`
	ThinnestUm  float64        `json:"thinnestUm"` // mit Epithel
	ThinnestSrc string         `json:"thinnestSrc"`
	ThinX       float64        `json:"thinX"`
	ThinY       float64        `json:"thinY"`
	CXL         *CXL           `json:"cxl"`
	Geometry    bool           `json:"geometry"` // Vorderfläche verwendbar, Auge angepasst
	SimK        float64        `json:"simK"`
	Fit         *cornea.MapFit `json:"fit"`
	Config      *cornea.Config `json:"config"` // für /api/simulate
	Warnings    []string       `json:"warnings"`
	Maps        *penta.Result  `json:"maps"`
}

// Analyze liest einen Ausdruck und rechnet Auge und Grenze.
func Analyze(img image.Image, o Options) (*Befund, error) {
	r, err := penta.Read(img, penta.Options{BFSmm: o.BFSmm})
	if err != nil {
		return nil, err
	}
	b := &Befund{Eye: r.Eye, Maps: r, Warnings: append([]string{}, r.Warnings...)}
	if !r.Thick.OK {
		b.Reason = "Dicke: " + r.Thick.Reason
		return b, nil
	}
	b.OK, b.ApexUm, b.ThinnestUm, b.ThinnestSrc, b.ThinX, b.ThinY = true, r.ApexUm, r.MinUm, "Karte", r.MinX, r.MinY
	// Die gedruckte Zahl ist genauer als die geglättete Karte; sie gilt aber nur, wenn die Karte sie bestätigt
	if r.MinPrint > 0 && math.Abs(r.MinPrint-r.MinUm) <= 15 {
		b.ThinnestUm, b.ThinnestSrc = r.MinPrint, "gedruckt"
	}
	c := Evaluate(b.ThinnestUm, o)
	b.CXL = &c
	if !r.Front.OK {
		b.Reason = "Vorderfläche: " + r.Front.Reason
		return b, nil
	}
	cfg := cornea.Default()
	cfg.Eye.EpiUm = o.EpiUm
	cfg.CXL.Protocol, cfg.CXL.EndoLossMaxPct, cfg.CXL.EndoToleranceX, cfg.CXL.SoakUm = o.Protocol, o.LossMaxPct, o.ToleranceX, o.SoakUm
	cfg, fit := cornea.FitMaps(cfg, r.Front.At, r.BFSmm, r.Thick.At, b.ThinnestUm, r.MinX, r.MinY)
	round(&cfg)
	b.Geometry, b.SimK, b.Fit, b.Config = true, r.SimK, &fit, &cfg
	if fit.RestUm > 6 || fit.RestDicke > 10 {
		b.Warnings = append(b.Warnings, fmt.Sprintf("Die Form passt nur ungefähr zum Modell (Restfehler Vorderfläche %.0f µm, Dicke %.0f µm), etwa bei Narben oder nach Operation", fit.RestUm, fit.RestDicke))
	}
	return b, nil
}

func round(c *cornea.Config) {
	q := func(v *float64, f float64) { *v = math.Round(*v*f) / f }
	e, k := &c.Eye, &c.Keratoconus
	for _, v := range []*float64{&e.KMeanD, &e.CylD, &e.Q, &k.XMm, &k.YMm, &k.WidthMm, &k.Stage, &k.KmaxD} {
		q(v, 100)
	}
	for _, v := range []*float64{&e.CylAxisDeg, &e.CCTUm, &e.PeriphUm, &k.ThinnestUm} {
		q(v, 1)
	}
}

// ErrFormat: Dateiart wird nicht gelesen.
var ErrFormat = errors.New("Dateiart nicht lesbar; erwartet werden PNG, JPEG oder PDF")

// ErrPDF: Für PDF fehlt das Hilfsprogramm.
var ErrPDF = errors.New("für PDF wird pdftoppm gebraucht (macOS: brew install poppler)")

// Images liefert die Bilder einer Datei (PNG, JPEG; PDF über pdftoppm, höchstens vier Seiten). Nichts davon geht auf die Platte.
func Images(data []byte) ([]image.Image, error) {
	if bytes.Contains(data[:min(len(data), 1024)], []byte("%PDF")) {
		bin := pdftoppm()
		if bin == "" {
			return nil, ErrPDF
		}
		var o []image.Image
		for p := 1; p <= 4; p++ {
			ctx, stop := context.WithTimeout(context.Background(), 60*time.Second)
			c := exec.CommandContext(ctx, bin, "-r", "200", "-f", fmt.Sprint(p), "-l", fmt.Sprint(p), "-singlefile", "-png", "-")
			var out bytes.Buffer
			c.Stdin, c.Stdout = bytes.NewReader(data), &out
			err := c.Run()
			stop()
			if err != nil || out.Len() == 0 {
				break
			}
			im, err := decode(out.Bytes())
			if err != nil {
				break
			}
			o = append(o, im)
		}
		if len(o) == 0 {
			return nil, errors.New("PDF nicht lesbar")
		}
		return o, nil
	}
	im, err := decode(data)
	if err != nil {
		return nil, err
	}
	return []image.Image{im}, nil
}

func decode(data []byte) (image.Image, error) {
	c, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, ErrFormat
	}
	if c.Width < 1 || c.Height < 1 || c.Width > 12000 || c.Height > 12000 || c.Width*c.Height > 60e6 {
		return nil, fmt.Errorf("Bild zu groß (%d × %d Punkte)", c.Width, c.Height)
	}
	im, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, errors.New("Bilddatei beschädigt")
	}
	return im, nil
}

func pdftoppm() string {
	if p, err := exec.LookPath("pdftoppm"); err == nil {
		return p
	}
	for _, p := range []string{"/opt/homebrew/bin/pdftoppm", "/usr/local/bin/pdftoppm"} {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

// AnalyzeFile wertet alle Seiten einer Datei aus. Ohne Treffer kommt der Grund der letzten Seite zurück.
func AnalyzeFile(data []byte, o Options) ([]*Befund, error) {
	ims, err := Images(data)
	if err != nil {
		return nil, err
	}
	var out []*Befund
	for _, im := range ims {
		b, e := Analyze(im, o)
		if e != nil {
			err = e
			continue
		}
		out = append(out, b)
	}
	if len(out) == 0 {
		return nil, err
	}
	return out, nil
}

// Demo zeichnet einen künstlichen Ausdruck zu einer Zwillingskonfiguration (für Tests und Probelauf).
func Demo(c cornea.Config, scale float64) image.Image {
	bfs := math.Round(33750/c.Eye.KMeanD*1.0) / 100
	h, t := cornea.Surface(c, bfs)
	// die Bezugskugel schwebt: mittlere Höhe im Umkreis 4 mm null
	s, n, lo := 0., 0., math.Inf(1)
	for x := -4.0; x <= 4; x += .1 {
		for y := -4.0; y <= 4; y += .1 {
			if math.Hypot(x, y) <= 4 {
				s, n = s+h(x, y), n+1
				lo = math.Min(lo, t(x, y))
			}
		}
	}
	m := s / n
	return penta.Synthetic(penta.Print{Front: func(x, y float64) float64 { return h(x, y) - m }, Thick: t, BFSmm: bfs,
		ThickTop: 300, ThickStep: 10, FrontStep: 5, Scale: scale, ApexUm: t(0, 0), MinUm: lo})
}
