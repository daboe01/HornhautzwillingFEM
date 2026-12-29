// Copyright © 2026 Prof. Dr. Daniel Böhringer, Klinik für Augenheilkunde, Universitätsklinikum Freiburg.
// Alle Rechte vorbehalten. Nur für Forschung sowie Aus- und Weiterbildung, kein Medizinprodukt.

package cornea

import "math"

// UV-Optik des Crosslinkings über die Stromatiefe.
//
// Das riboflavingetränkte Stroma schwächt das UV nach Lambert-Beer. Der Riboflavingehalt fällt von der Vorderfläche
// nach hinten ab (Zwei-Photonen-Messung am Menschen, Seiler 2019: vorn 0,05–0,09 %, hinteres Stroma 0,035 %, Endothel
// 0,015 %). Die Absorption ist auf Spoerl et al. 2007 kalibriert: In einer 400 µm dicken, gesättigten Hornhaut kommen
// von 3 mW/cm² noch 0,18 mW/cm² am Endothel an. Schwelle für Endothelschaden 0,35 mW/cm² bzw. 0,65 J/cm²
// (Zellkultur und Kaninchen, Wollensak 2003/2004); menschliches Endothel ist ex vivo deutlich widerstandsfähiger
// (Mooren 2016: achtfache Dosis ohne Zellverlust) – siehe Handbuch.
const (
	CXLBetaStroma = 13.0  // 1/cm, Stroma ohne Riboflavin (Lima 2024: 12,85)
	CXLAbsAnt     = 83.3  // 1/cm, Riboflavinabsorption an der Vorderfläche (auf Spoerl 2007 kalibriert)
	CXLRiboLamUm  = 500.0 // µm, Abklinglänge des Riboflavingradienten (Seiler 2019)
	CXLEndoMWcm2  = 0.35  // mW/cm², Schwelle Endothel (Wollensak 2003)
	CXLEndoJcm2   = 0.65  // J/cm², Schwelle Endothel (Wollensak 2004)
	CXLEndoHalf   = 0.78  // J/cm², Dosis, bei der die Hälfte der Zellen stirbt (an Kymionis 2012 angepasst)
	CXLEndoSteep  = 10.1  // Steilheit der Dosis-Wirkungs-Kurve (an Kymionis 2012 angepasst)
	CXLSoakThinUm = 55.0  // µm, Entquellung unter Dextran-Riboflavin vor der Bestrahlung (Kaya 2012)
	CXLSwellHalf  = 42.0  // min, Halbwertszeit der hypoosmolaren Quellung (Nassaralla 2013)
	CXLSwellEff   = 0.94  // Wirksamkeit nach Quellung (Kling 2015: −6 % Langzeitmodul)
	CXLMarginUm   = 70.0  // µm, unvernetzter Saum über dem Endothel (sub400, Hafezi 2021)
)

// EndoLoss: Anteil der Endothelzellen (%), der bei einer photodynamischen Dosis p (J/cm²) abstirbt: Schwellenkurve
// mit zwei Zahlen, der Dosis für 50 % (CXLEndoHalf) und der Steilheit. Beide sind an der Serie von Kymionis et al.
// 2012 angepasst (TestCXLEndothelEichung): 14 Augen mit 340 bis 399 µm dünnstem Stroma, Dresden-CXL ohne Quellung,
// zentrale Zelldichte nach einem Jahr im Mittel −10,7 %, das schlechteste Auge etwa −45 %. Gerechnet wird jedes Auge
// der Serie für sich, weil bei einer steilen Kurve die dünnsten Augen den Mittelwert bestimmen. Bei der Schwelle
// des Tierversuchs (0,65 J/cm², Wollensak 2003) sterben danach 14 %. Menschliches Endothel war ex vivo deutlich
// widerstandsfähiger (Mooren 2016); die Kurve ist eher eine obere Schranke.
func EndoLoss(p float64) float64 { return EndoLossX(p, 1) }

// EndoLossX rechnet mit einer um tol verschobenen Schwelle: tol = 1 ist die an Kymionis 2012 angepasste Kurve,
// größere Werte stehen für widerstandsfähigeres Gewebe (Mooren 2016 fand am menschlichen Endothel ex vivo auch bei
// der achtfachen Dosis keinen Zellverlust).
func EndoLossX(p, tol float64) float64 {
	if p <= 0 || tol <= 0 {
		return 0
	}
	return 100 / (1 + math.Pow(tol*CXLEndoHalf/p, CXLEndoSteep))
}

// EndoDoseFor: photodynamische Dosis (J/cm²), bei der an einer Stelle gerade loss Prozent der Zellen sterben.
func EndoDoseFor(loss, tol float64) float64 {
	switch {
	case loss <= 0:
		return 0
	case loss >= 100:
		return math.Inf(1)
	}
	return tol * CXLEndoHalf / math.Pow(100/loss-1, 1/CXLEndoSteep)
}

// EndoRibo: Riboflavin am Endothel relativ zu einer gesättigten, 400 µm dicken Hornhaut – dem Zustand, für den die
// Schwelle bestimmt wurde. Der Schaden ist photodynamisch, also proportional zu UV-Dosis mal Riboflavin am Ort
// (Wollensak 2003: UV allein schadet erst ab der gut zehnfachen Bestrahlungsstärke; Marcovich 2020).
func EndoRibo(stromaUm, ribo float64) float64 {
	return ribo * math.Exp(-(stromaUm*ribo-400)/CXLRiboLamUm)
}

// Beam: Bestrahlung einer Hornhaut mit bekannter Stromadicke bei UV-Beginn.
type Beam struct {
	IrradMW   float64 // Bestrahlungsstärke an der Oberfläche (mW/cm²)
	Minutes   float64 // Bestrahlungsdauer (min)
	StromaUm  float64 // Stromadicke bei UV-Beginn (nach Quellung, ohne Epithel)
	Ribo      float64 // Riboflavingehalt relativ zur Sättigung (1 = gesättigt; < 1 nach Verdünnung)
	FloorUm   float64 // Dicke, auf die die Quellung zurückfällt (0 = keine Quellung, Dicke bleibt)
	HalfMin   float64 // Halbwertszeit des Rückgangs (min; 0 = Quellung hält an)
	RiboSwell bool    // mit riboflavinhaltiger Lösung gequollen (Gehalt bleibt erhalten)
}

// at liefert Dicke und Riboflavingehalt nach t Minuten Bestrahlung. Die hypoosmolare Quellung geht während der
// Bestrahlung zurück (Nassaralla 2013: 418 → 384 µm über 30 min bei isoosmolaren Tropfen; Kaya 2012 sah unter
// durchgehend isoosmolarer Dextranlösung einen deutlich schnelleren Rückgang).
func (b Beam) at(t float64) (float64, float64) {
	d := b.StromaUm
	if b.FloorUm > 0 && b.FloorUm < b.StromaUm && b.HalfMin > 0 {
		d = b.FloorUm + (b.StromaUm-b.FloorUm)*math.Exp2(-t/b.HalfMin)
	}
	r := b.Ribo
	if b.FloorUm > 0 {
		r = SwellRibo(b.FloorUm, d, b.RiboSwell)
	}
	return d, r
}

// EndoCourse: Dicke und Bestrahlungsstärke am Endothel über die Bestrahlung, in n Schritten.
func (b Beam) EndoCourse(n int) (min, um, mw []float64) {
	for i := 0; i <= n; i++ {
		t := b.Minutes * float64(i) / float64(n)
		d, r := b.at(t)
		c := b
		c.StromaUm, c.Ribo, c.FloorUm = d, r, 0
		min, um, mw = append(min, t), append(um, d), append(mw, c.Irrad(d))
	}
	return
}

// OD: optische Dichte (natürlicher Logarithmus) von der Stromavorderfläche bis zur Tiefe z (µm). Ribo < 1 heißt:
// mit Wasser gequollen. Das Gewebe ist dann gestreckt, Riboflavin und Stroma sind dieselben wie vorher, nur auf mehr
// Tiefe verteilt; die optische Dichte bis zur Tiefe z ist die des ungequollenen Gewebes bis z·Ribo.
func (b Beam) OD(zUm float64) float64 {
	r := b.Ribo
	if r <= 0 {
		r = 1e-6
	}
	z, l := zUm*r*1e-4, CXLRiboLamUm*1e-4
	return CXLBetaStroma*z + CXLAbsAnt*l*(1-math.Exp(-z/l))
}

// Irrad: Bestrahlungsstärke in der Tiefe z (mW/cm²).
func (b Beam) Irrad(zUm float64) float64 { return b.IrradMW * math.Exp(-b.OD(zUm)) }

// Dose: Dosis in der Tiefe z über die ganze Bestrahlung (J/cm²).
func (b Beam) Dose(zUm float64) float64 { return b.Irrad(zUm) * b.Minutes * 60 / 1000 }

// Yield: Vernetzungsausbeute je Volumen in der Tiefe z (J/cm³): absorbierte Dosis, nur der Riboflavinanteil zählt.
func (b Beam) Yield(zUm float64) float64 {
	r := b.Ribo
	if r <= 0 {
		return 0
	}
	return b.Dose(zUm) * r * CXLAbsAnt * math.Exp(-zUm*r/CXLRiboLamUm)
}

// EndoIrrad: Bestrahlungsstärke am Endothel bei UV-Beginn. EndoIrradMax: höchster Wert über die Bestrahlung
// (bei zurückgehender Quellung am Ende). EndoDose: Dosis am Endothel über die ganze Bestrahlung, mit dem
// Dickenverlauf gerechnet.
func (b Beam) EndoIrrad() float64 { return b.Irrad(b.StromaUm) }

func (b Beam) EndoIrradMax() float64 {
	_, _, mw := b.EndoCourse(60)
	m := 0.0
	for _, v := range mw {
		m = math.Max(m, v)
	}
	return m
}

func (b Beam) EndoDose() float64 {
	n := 240
	_, _, mw := b.EndoCourse(n)
	s := 0.0
	for i := 0; i < n; i++ {
		s += (mw[i] + mw[i+1]) / 2
	}
	return s / float64(n) * b.Minutes * 60 / 1000
}

// EndoPDT: photodynamische Dosis am Endothel (J/cm²): UV-Dosis, zu jedem Zeitpunkt gewichtet mit dem Riboflavin am
// Endothel (EndoRibo). In einer gesättigten 400-µm-Hornhaut gleich der UV-Dosis.
func (b Beam) EndoPDT() float64 {
	n := 120
	_, um, mw := b.EndoCourse(n)
	s := 0.0
	for i := 0; i <= n; i++ {
		_, r := b.at(b.Minutes * float64(i) / float64(n))
		w := 1.0
		if i == 0 || i == n {
			w = 0.5
		}
		s += w * mw[i] * EndoRibo(um[i], r)
	}
	return s / float64(n) * b.Minutes * 60 / 1000
}

// EndoLossPct: Anteil der Endothelzellen, der an dieser Stelle abstirbt (%).
func (b Beam) EndoLossPct() float64             { return EndoLoss(b.EndoPDT()) }
func (b Beam) EndoLossPctX(tol float64) float64 { return EndoLossX(b.EndoPDT(), tol) }

// MinutesForLoss: längste Bestrahlungsdauer, bei der an dieser Stelle höchstens loss Prozent der Zellen sterben.
func (b Beam) MinutesForLoss(loss, tol float64) float64 {
	return b.minutesFor(func(c Beam) float64 { return c.EndoPDT() }, EndoDoseFor(loss, tol))
}

// EndoRisk: Dosis am Endothel ÷ Schwelle (≥ 1 = Schaden möglich). Die Dosis ist das belastbarere Maß: Wollensaks
// Schwellen 0,35 mW/cm² und 0,65 J/cm² sind dieselbe Messung bei 30 min Bestrahlung. EndoRiskIrrad vergleicht
// zusätzlich die Bestrahlungsstärke; bei sehr kurzen Protokollen ist dieser Vergleich nicht abgesichert.
func (b Beam) EndoRisk() float64      { return b.EndoPDT() / CXLEndoJcm2 }
func (b Beam) EndoRiskIrrad() float64 { return b.EndoIrradMax() / CXLEndoMWcm2 }

// DepthFor: Tiefe (µm), in der die Ausbeute den Wert y erreicht (Demarkationslinie); 0, wenn schon an der
// Vorderfläche weniger erreicht wird.
func (b Beam) DepthFor(y float64) float64 {
	if y <= 0 || b.Yield(0) < y {
		return 0
	}
	lo, hi := 0.0, 2000.0
	for i := 0; i < 60; i++ {
		m := (lo + hi) / 2
		if b.Yield(m) >= y {
			lo = m
		} else {
			hi = m
		}
	}
	return lo
}

// MaxMinutes: längste Bestrahlungsdauer, bei der an dieser Stelle weniger als 1 % der Endothelzellen absterben (min).
func (b Beam) MaxMinutes() float64 { return b.MinutesForLoss(1, 1) }

// SafeStromaUm: dünnstes Stroma, bei dem dieses Protokoll in voller Länge höchstens loss Prozent Zelltod macht (µm).
// Das ist die individuelle Fassung der pauschalen 400-µm-Regel: sie hängt an Protokoll, Quellung und Toleranz.
func SafeStromaUm(c CXL, pr Protocol, loss, tol float64) float64 {
	lo, hi := 120.0, 900.0
	if newPlanCore(c, pr, hi).B.EndoLossPctX(tol) > loss {
		return hi
	}
	for i := 0; i < 60; i++ {
		m := (lo + hi) / 2
		if newPlanCore(c, pr, m).B.EndoLossPctX(tol) <= loss {
			hi = m
		} else {
			lo = m
		}
	}
	return hi
}

// sub400Tab: Bestrahlungsdauer (min) bei 3 mW/cm² je dünnstem Stroma (µm) nach Hafezi et al. 2021, Tab. 2.
// Die Tabelle stammt aus einem kinetischen Modell mit Sauerstoff- und Riboflavinverbrauch (Kling & Hafezi 2017)
// und wird hier übernommen, nicht nachgerechnet: die reine Lambert-Beer-Optik des Zwillings sagt bei langer
// Bestrahlung größere Tiefen voraus (Handbuch, Kapitel Grenzen). Zwischenwerte werden linear eingeschaltet.
var sub400Tab = [][2]float64{{210, 1.33}, {220, 1.67}, {230, 2}, {240, 2.5}, {250, 3}, {260, 3.5}, {270, 4}, {280, 5},
	{290, 6}, {300, 7}, {310, 9}, {320, 10}, {330, 12}, {340, 14}, {350, 16}, {360, 18}, {370, 20}, {380, 23}, {390, 26}, {400, 29}}

// Sub400Minutes: empfohlene Bestrahlungsdauer bei 3 mW/cm² nach dem sub400-Nomogramm; 0 außerhalb der Tabelle.
func Sub400Minutes(stromaUm float64) float64 {
	if stromaUm < sub400Tab[0][0] || stromaUm > sub400Tab[len(sub400Tab)-1][0] {
		return 0
	}
	for i := 1; i < len(sub400Tab); i++ {
		if stromaUm <= sub400Tab[i][0] {
			a, b := sub400Tab[i-1], sub400Tab[i]
			return a[1] + (b[1]-a[1])*(stromaUm-a[0])/(b[0]-a[0])
		}
	}
	return 0
}

// MarginMinutes: längste Bestrahlungsdauer, bei der der unvernetzte Saum über dem Endothel mindestens marginUm
// beträgt – nach der Optik des Zwillings, nicht nach dem Nomogramm.
func (b Beam) MarginMinutes(yc, marginUm float64) float64 {
	return b.minutesFor(func(c Beam) float64 {
		d, _ := c.at(c.Minutes)
		return c.DepthFor(yc) - (d - marginUm)
	}, 0)
}

// minutesFor: Bestrahlungsdauer, bei der f(b) den Wert y erreicht (f muss mit der Dauer wachsen).
func (b Beam) minutesFor(f func(Beam) float64, y float64) float64 {
	c := b
	c.Minutes = 120
	if f(c) <= y {
		return 120
	}
	lo, hi := 0.0, 120.0
	for i := 0; i < 50; i++ {
		c.Minutes = (lo + hi) / 2
		if f(c) <= y {
			lo = c.Minutes
		} else {
			hi = c.Minutes
		}
	}
	return lo
}

// SwellRibo: Riboflavingehalt nach dem Quellen von d0 auf d1 µm. Quillt die Hornhaut mit riboflavinhaltiger Lösung
// (hypoosmolares Riboflavin), bleibt der Gehalt erhalten (ribo = true); mit sterilem Wasser verdünnt er sich
// umgekehrt proportional zur Dicke. Am Endothel kommt dann gleich viel UV an wie ohne Quellung, es trifft aber auf
// entsprechend weniger Riboflavin (Modellannahme: nichts geht verloren, nichts kommt hinzu).
func SwellRibo(d0, d1 float64, ribo bool) float64 {
	if ribo || d1 <= d0 {
		return 1
	}
	return d0 / d1
}

// Plan: was bei einer Hornhaut dieser Dicke mit diesem Protokoll geschieht – Quellung, Optik, Tiefe und Wirksamkeit.
type Plan struct {
	Pr          Protocol
	StromaUm    float64 // dünnstes Stroma nach dem Abrasio, vor Entquellung und Quellung (ohne Epithel)
	FloorUm     float64 // dünnstes Stroma nach der Entquellung unter Riboflavin, ohne Quellung (= StromaUm ohne Angabe)
	UVStartUm   float64 // dünnstes Stroma bei UV-Beginn
	Swollen     bool
	B           Beam
	DepthUm     float64 // vernetzte Tiefe bei UV-Beginn
	FinalUm     float64 // vernetzte Tiefe nach dem Entquellen
	KFactor     float64 // Faktor auf die Wirksamkeit gegenüber dem Protokoll
	MarginUm    float64 // unvernetzter Saum über dem Endothel am Ende der Bestrahlung
	EndUm       float64 // Stromadicke am Ende der Bestrahlung (Quellung teilweise zurückgegangen)
	SafeMin     float64 // Bestrahlungsdauer, die nach der Optik des Zwillings 70 µm Saum einhält
	Sub400Min   float64 // Bestrahlungsdauer nach dem sub400-Nomogramm (Hafezi 2021; 0 = außerhalb der Tabelle)
	LossMax     float64 // hinnehmbarer Zelltod an der dünnsten Stelle (%)
	Tol         float64 // Faktor auf die Schadensschwelle
	EndoMin     float64 // Höchstdauer, die diesen Zelltod einhält (min)
	EndoDepthUm float64 // vernetzte Tiefe nach dem Entquellen bei dieser Dauer (µm)
	SafeUm      float64 // dünnstes Stroma, bei dem das volle Protokoll den Zelltod einhält (µm)
	SafeUmLo    float64 // dasselbe bei doppelter Schadensschwelle (toleranteres Gewebe)
	SafeUmHi    float64 // dasselbe bei halber Schadensschwelle
	YieldCrit   float64 // Ausbeute an der Demarkationslinie
}

// yieldCrit: Ausbeute, die das Protokoll an seiner eigenen Demarkationstiefe in einer 400 µm dicken Hornhaut erreicht.
// Damit ist die Tiefenrechnung an die bisherigen Protokollwerte angeschlossen und folgt bei abweichender
// Bestrahlung der Optik.
func yieldCrit(pr Protocol) float64 {
	return Beam{IrradMW: pr.IrradMW, Minutes: pr.UVMin, StromaUm: 400, Ribo: 1}.Yield(pr.DepthUm)
}

// NewPlan rechnet Quellung, UV-Optik, Wirksamkeit und die individuellen Grenzen für ein dünnstes Stroma von stromaUm.
func NewPlan(c CXL, pr Protocol, stromaUm float64) Plan {
	p := newPlanCore(c, pr, stromaUm)
	loss, tol := math.Max(c.EndoLossMaxPct, 0.01), math.Max(c.EndoToleranceX, 0.01)
	p.LossMax, p.Tol = loss, tol
	p.EndoMin = p.B.MinutesForLoss(loss, tol)
	p.SafeUm = SafeStromaUm(c, pr, loss, tol)
	p.SafeUmLo, p.SafeUmHi = SafeStromaUm(c, pr, loss, 2*tol), SafeStromaUm(c, pr, loss, tol/2)
	eb := p.B
	eb.Minutes = p.EndoMin
	p.EndoDepthUm = eb.DepthFor(p.YieldCrit) * stromaUm / math.Max(p.UVStartUm, 1)
	return p
}

// newPlanCore rechnet alles außer den individuellen Grenzen (die sonst im Kreis riefen).
func newPlanCore(c CXL, pr Protocol, stromaUm float64) Plan {
	// Gerechnet wird mit der gemessenen Stromadicke; der Dickenfaktor der Riboflavinlösung (pr.SwellT2) ist eine
	// ex-vivo-Obergrenze und geht nur als Hinweis ein, nicht in die Geometrie.
	// Ausnahme: eine ausdrücklich angegebene Entquellung (SoakUm) senkt die Dicke bis zum UV-Beginn.
	floor := math.Max(stromaUm-c.SoakUm, 50)
	p := Plan{Pr: pr, StromaUm: stromaUm, FloorUm: floor, UVStartUm: floor}
	if c.SwellToUm > p.UVStartUm {
		p.UVStartUm, p.Swollen = c.SwellToUm, true
	}
	irr, min := pr.IrradMW, pr.UVMin
	if c.IrradMWcm2 > 0 {
		irr = c.IrradMWcm2
	}
	if c.Minutes > 0 {
		min = c.Minutes
	}
	p.B = Beam{IrradMW: irr, Minutes: min, StromaUm: p.UVStartUm, Ribo: SwellRibo(floor, p.UVStartUm, c.SwellRibo), RiboSwell: c.SwellRibo}
	if p.Swollen {
		p.B.FloorUm, p.B.HalfMin = floor, c.SwellHalfMin
	}
	p.YieldCrit = yieldCrit(pr)
	p.EndUm, _ = p.B.at(p.B.Minutes)
	p.SafeMin = p.B.MarginMinutes(p.YieldCrit, CXLMarginUm)
	p.Sub400Min = Sub400Minutes(p.UVStartUm)
	p.DepthUm = p.B.DepthFor(p.YieldCrit)
	if c.DepthUm > 0 {
		p.DepthUm = c.DepthUm
	}
	p.MarginUm = math.Max(p.EndUm-p.DepthUm, 0)
	// Nach dem Entquellen schrumpft die vernetzte Schicht mit dem Gewebe
	p.FinalUm = p.DepthUm * stromaUm / math.Max(p.UVStartUm, 1)
	// Wirksamkeit: die Bestrahlungsdauer ist der begrenzende Faktor (Sauerstoff, Kling 2017); mehr als die
	// Bestrahlungsstärke des Protokolls bringt nichts, weniger Zeit entsprechend weniger.
	p.KFactor = math.Min(1, min/math.Max(pr.UVMin, 1e-9)) * math.Min(1, irr/math.Max(pr.IrradMW, 1e-9))
	if p.Swollen {
		p.KFactor *= CXLSwellEff // Quellung vor der Behandlung: −6 % Langzeitmodul (Kling 2015)
	}
	return p
}
