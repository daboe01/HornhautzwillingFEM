// Copyright © 2026 Prof. Dr. Daniel Böhringer, Klinik für Augenheilkunde, Universitätsklinikum Freiburg.
// Alle Rechte vorbehalten. Nur für Forschung sowie Aus- und Weiterbildung, kein Medizinprodukt.

// Paket cornea: Konfiguration, Geometrie, Material und Eingriffe des Hornhautzwillings.
package cornea

import "math"

// Config ist der vollständige Konfigurationsbaum (JSON, camelCase).
type Config struct {
	Eye         Eye         `json:"eye"`
	Keratoconus Keratoconus `json:"keratoconus"`
	Graft       Graft       `json:"graft"`
	Edema       Edema       `json:"edema"`
	Culture     Culture     `json:"culture"`
	CXL         CXL         `json:"cxl"`
	Refractive  Refractive  `json:"refractive"`
	Incisions   Incisions   `json:"incisions"`
	Sutures     Sutures     `json:"sutures"`
	Measure     Measure     `json:"measure"`
	Progression Progression `json:"progression"`
	Numerics    Numerics    `json:"numerics"`
	Series      Series      `json:"series"`
}

// Eye: gesunde Grundform, Augeninnendruck, Alter, Steifigkeit.
type Eye struct {
	KMeanD     float64 `json:"kMeanD"`     // mittlere Keratometrie (dpt, n = 1,3375)
	CylD       float64 `json:"cylD"`       // Hornhautastigmatismus (dpt)
	CylAxisDeg float64 `json:"cylAxisDeg"` // steiler Meridian (°, TABO)
	Q          float64 `json:"q"`          // Asphärizität
	CCTUm      float64 `json:"cctUm"`      // zentrale Dicke inkl. Epithel (µm)
	PeriphUm   float64 `json:"periphUm"`   // Dickenzunahme bis zum Limbus (µm)
	EpiUm      float64 `json:"epiUm"`      // Epitheldicke (µm, nicht tragend)
	LimbusMm   float64 `json:"limbusMm"`   // Hornhautdurchmesser (mm)
	IOPMmHg    float64 `json:"iopMmHg"`    // wahrer Augeninnendruck (mmHg)
	AgeY       float64 `json:"ageY"`       // Alter (Jahre)
	Stiffness  float64 `json:"stiffness"`  // individueller Steifigkeitsfaktor (1 = Mittel)
}

// Keratoconus: Stadium nach Amsler-Krumeich koppelt Kmax, dünnste Stelle und Schwächung.
type Keratoconus struct {
	Enable     bool    `json:"enable"`
	Stage      float64 `json:"stage"`      // 1–4 (stetig)
	KmaxD      float64 `json:"kmaxD"`      // 0 = aus dem Stadium
	ThinnestUm float64 `json:"thinnestUm"` // 0 = aus dem Stadium
	Alpha      float64 `json:"alpha"`      // Dehnungsverhältnis Konus/Rest (OCE, Frigelli 2026); 0 = aus dem Stadium
	XMm        float64 `json:"xMm"`        // Konuslage (mm, + = temporal rechts im Bild)
	YMm        float64 `json:"yMm"`        // Konuslage (mm, + = oben)
	WidthMm    float64 `json:"widthMm"`    // Konusbreite (σ, mm)

	// abgeleitet (nicht im JSON)
	kmax, thinnest, alpha float64
}

// Edema: Hornhautödem (Endothelinsuffizienz, postoperativ, Fuchs). Das Stroma quillt um StromaUm; Kollagen und
// Matrix bleiben erhalten (Verdünnung), die Biegesteifigkeit bleibt etwa gleich (EdemaBendExp = 0, BendThickExp),
// optional Epithelödem.
type Edema struct {
	Enable     bool    `json:"enable"`
	StromaUm   float64 `json:"stromaUm"`     // zentrale Zunahme der Stromadicke (µm)
	Epithelial bool    `json:"epithelial"`   // Epithelödem (Mikrozysten, weiches Epithel)
	OrganCult  bool    `json:"organCulture"` // ohne Augendruck wie in der Organkultur (nur Descemet-Falten)

	swell float64 // Quellfaktor des Stromas (abgeleitet)
}

// Culture: Organkultur der Spenderhornhaut in der Hornhautbank. Quellung im Kulturmedium (Medium I) und Entquellung im
// Dextran-Medium (Medium II) als Wassertransport durch Endothel, Stroma und Epithel (sim/culture.go). Ausgangsdicke ist
// die zentrale Dicke des Auges. Verändert das übrige Auge nicht.
type Culture struct {
	Enable     bool    `json:"enable"`
	DaysI      float64 `json:"daysI"`        // Tage im Medium I
	HoursII    float64 `json:"hoursII"`      // Stunden im Medium II
	StartIIUm  float64 `json:"startIIUm"`    // Dicke beim Umsetzen in Medium II (µm); 0 = aus Medium I gerechnet
	PumpKPa    float64 `json:"pumpKPa"`      // Wirkung der Endothelpumpe als Druck (kPa); 0 = ausgefallen
	ColloidI   float64 `json:"colloidIKPa"`  // kolloidosmotischer Druck von Medium I (kPa); 0 = ohne Dextran
	ColloidII  float64 `json:"colloidIIKPa"` // kolloidosmotischer Druck von Medium II (kPa)
	LayerMm    float64 `json:"layerMm"`      // ruhende Flüssigkeitsschicht, in der austretendes Wasser das Dextran verdünnt (mm)
	EndoLeak   float64 `json:"endoLeakPct"`  // Wasserdurchlässigkeit des Endothels (% des Literaturwerts)
	CellsPerMm float64 `json:"cellsPerMm2"`  // wirkliche Endothelzelldichte bei Ausgangsdicke (Zellen/mm²)

	FoldsAbsorb bool    `json:"foldsAbsorb"` // Falten nehmen die überschüssige Fläche auf: ebene Stellen werden nicht gestaucht
	Cells       bool    `json:"cells"`       // Endothel auf Zellebene rechnen (sim/endothel.go)
	DeathPct    float64 `json:"deathPct"`    // Zelltod auf flachen Stellen (% je Tag)
	FoldFactor  float64 `json:"foldFactor"`  // Zelltod an der Falte als Vielfaches davon
	FoldBandUm  float64 `json:"foldBandUm"`  // Breite des Streifens an der Falte (µm)
	FoldSpaceUm float64 `json:"foldSpaceUm"` // Abstand der Falten (µm)
	Flow        bool    `json:"flow"`        // Mosaik fließt dauerhaft (sonst verklemmt)
	WoundMm     float64 `json:"woundMm"`     // Breite einer streifenförmigen Verletzung (mm); 0 = keine
}

// Base liefert die Konfiguration ohne Ödem (Ausgangsdicke), für den Bezugszustand der Descemet-Membran.
func (c Config) Base() Config {
	b := c
	if s := c.Edema.swell; s > 0 {
		b.Eye.CCTUm -= c.Edema.StromaUm
		b.Eye.PeriphUm /= s
	}
	b.Edema = Edema{}
	b.Culture = Culture{}
	return b
}

// Swell liefert den Quellfaktor des Stromas (1 = kein Ödem).
func (e Edema) Swell() float64 {
	if e.swell > 0 {
		return e.swell
	}
	return 1
}

// Graft: perforierende Keratoplastik.
type Graft struct {
	Enable     bool    `json:"enable"`
	DiamMm     float64 `json:"diamMm"`
	DonorAgeY  float64 `json:"donorAgeY"`
	DonorCCTUm float64 `json:"donorCctUm"`
	ScarFactor float64 `json:"scarFactor"` // Steifigkeit der Wundnarbe relativ (0–1)
	HostKC     bool    `json:"hostKc"`     // Restkeratokonus im Wirtsrand (Konuseinstellungen)
	// Transplantatlage: Versatz der Kardinalnähte am Wirt (° gegen die Soll-Lage; Naht 1 liegt definitionsgemäß richtig)
	Card1AxisDeg float64 `json:"card1AxisDeg"` // Lage der 1. Kardinalnaht (°, 90 = 12 Uhr); Naht 2 gegenüber, 3 und 4 dazwischen
	Card2Deg     float64 `json:"card2Deg"`     // Naht 2 (Soll +180°)
	Card3Deg     float64 `json:"card3Deg"`     // Naht 3 (Soll +90°)
	Card4Deg     float64 `json:"card4Deg"`     // Naht 4 (Soll +270°)
	TwistDeg     float64 `json:"twistDeg"`     // gleichmäßige Verdrehung (Drehmoment der fortlaufenden Naht)
	// Passung Spender/Empfänger
	OversizeMm    float64 `json:"oversizeMm"`    // Spender- minus Empfängerdurchmesser (mm)
	HostOvalMm    float64 `json:"hostOvalMm"`    // Empfängeröffnung oval: langer minus kurzer Durchmesser (mm)
	HostOvalAxDeg float64 `json:"hostOvalAxDeg"` // Achse des langen Durchmessers (°)
	DonorCutDeg   float64 `json:"donorCutDeg"`   // Schnittwinkel Spender (° gegen die Senkrechte, + = hinten weiter)
	HostCutDeg    float64 `json:"hostCutDeg"`    // Schnittwinkel Empfänger (dto.)
	HostTiltDeg   float64 `json:"hostTiltDeg"`   // Verkippung des Trepans beim Empfänger (°)
	HostTiltAxDeg float64 `json:"hostTiltAxDeg"` // Richtung, in die der Trepan kippt (°)
	// Spender beim Schneiden noch gequollen (unvollständig entquollen): Quellung in der Fläche (%), die nach dem
	// Entquellen als Untergröße bleibt; zusätzlich ein Sektor stärker gequollen (z. B. Falten, Endothelschaden)
	DonorSwellPct       float64  `json:"donorSwellPct"`       // gleichmäßige Flächenquellung beim Schnitt (%, linear)
	DonorSwellSecPct    float64  `json:"donorSwellSecPct"`    // zusätzliche Quellung im Sektor (%)
	DonorSwellSecDeg    float64  `json:"donorSwellSecDeg"`    // Breite des Sektors (°)
	DonorSwellSecPosDeg float64  `json:"donorSwellSecPosDeg"` // Mitte des Sektors (°)
	Suture              PKSuture `json:"suture"`
	Femto               PKFemto  `json:"femto"`
}

// PKFemto: Trepanation mit dem Femtosekundenlaser (Stufenprofil) und ihre typischen Fehler.
// Das Profil selbst (Tophat, Mushroom, Zickzack) ist bei gleichem Schnitt von Spender und Empfänger passgenau;
// Astigmatismus entsteht aus den Abweichungen (Modellannahmen im Handbuch).
type PKFemto struct {
	Profile      string  `json:"profile"`      // "" (kein Femto), tophat, mushroom, zigzag
	PostMm       float64 `json:"postMm"`       // hinterer Durchmesser des Profils (mm); vorn gilt der Transplantatdurchmesser
	Applanation  string  `json:"applanation"`  // flat (plane Kontaktfläche) oder curved (gekrümmtes Interface)
	DockCylD     float64 `json:"dockCylD"`     // Hornhautastigmatismus des Empfängers beim Andocken (dpt)
	DockAxDeg    float64 `json:"dockAxDeg"`    // steile Achse beim Andocken (°)
	DistortPct   float64 `json:"distortPct"`   // Verzerrung durch die Applanation (%: 100 = senkrechte Projektion, 0 = bogenlängentreu)
	StepErrMm    float64 `json:"stepErrMm"`    // hintere Stufe beim Empfänger weiter als beim Spender (mm im Durchmesser)
	ManualDeg    float64 `json:"manualDeg"`    // Sektor, der von Hand nachgeschnitten wurde (°, 30° = 1 Uhrzeit)
	ManualPosDeg float64 `json:"manualPosDeg"` // Mitte des Sektors (°)
	ManualGapMm  float64 `json:"manualGapMm"`  // Öffnung im Sektor weiter als vorgesehen (mm radial)
	ManualCutDeg float64 `json:"manualCutDeg"` // Schnittwinkel im Sektor gegen das Profil (°)
	// Stufentiefe: die Stufe des Spenders liegt in anderer Tiefe als die des Empfängers (z. B. gequollener Spender
	// beim Schnitt), das Transplantat sitzt am Rand vorn höher (+) oder tiefer (−) als der Wirt
	SeatMm     float64 `json:"seatMm"`     // Höhenversatz des Transplantatrands (mm, + = vorstehend)
	SeatDeg    float64 `json:"seatDeg"`    // Sektor des Versatzes (°, 0 oder 360 = rundum)
	SeatPosDeg float64 `json:"seatPosDeg"` // Mitte des Sektors (°)
}

// Active: ist eine Femto-Trepanation eingestellt?
func (f PKFemto) Active() bool { return f.Profile != "" }

// Errors: hat die Femto-Trepanation Fehler, die Fehlpassung erzeugen?
func (f PKFemto) Errors() bool {
	return f.Active() && ((f.DockCylD != 0 && f.DistortPct != 0) || f.StepErrMm != 0 || f.SeatMm != 0 || (f.ManualDeg > 0 && (f.ManualGapMm != 0 || f.ManualCutDeg != 0)))
}

// ArcRadius: Bogenlänge vom Apex bis zum Punkt, der beim Andocken im Abstand r von der Achse liegt
// (senkrechte Projektion auf eine Kugel mit Radius R, mm).
func ArcRadius(r, R float64) float64 {
	if r >= R {
		return R * math.Pi / 2
	}
	return R * math.Asin(r/R)
}

// FemtoOval: Ovalität der Empfängeröffnung durch das Andocken an einer torischen Hornhaut (mm, lang − kurz;
// langer Durchmesser im steilen Meridian). Plane Applanation: Ein in der Ebene runder Schnitt liegt nach dem
// Lösen im steileren Meridian auf einem längeren Bogen. Gekrümmtes Interface: ein Viertel davon (Modellannahme).
func (g Graft) FemtoOval() float64 {
	f := g.Femto
	if !f.Active() || f.DockCylD == 0 || f.DistortPct == 0 {
		return 0
	}
	r := g.DiamMm / 2
	kf, ks := 43.0-f.DockCylD/2, 43.0+f.DockCylD/2
	Rf, Rs := 337.5/kf, 337.5/ks
	d := 2 * (ArcRadius(r, Rs) - ArcRadius(r, Rf))
	if f.Applanation == "curved" {
		d *= 0.25 // Modellannahme: das gekrümmte Interface verformt die Hornhaut nur zu einem Viertel
	}
	return d * f.DistortPct / 100
}

// OvalEff: wirksame Ovalität der Empfängeröffnung (mm) und ihre lange Achse (°): eingestellte Ovalität und
// Ovalität aus dem Andocken, im doppelten Winkel addiert.
func (g Graft) OvalEff() (float64, float64) {
	d2r := math.Pi / 180
	x := g.HostOvalMm*math.Cos(2*g.HostOvalAxDeg*d2r) + g.FemtoOval()*math.Cos(2*g.Femto.DockAxDeg*d2r)
	y := g.HostOvalMm*math.Sin(2*g.HostOvalAxDeg*d2r) + g.FemtoOval()*math.Sin(2*g.Femto.DockAxDeg*d2r)
	return math.Hypot(x, y), math.Atan2(y, x) / 2 / d2r
}

// FemtoManual: Gewicht im von Hand nachgeschnittenen Sektor bei θ (0…1, cos²-Flanken über 10°).
func (g Graft) FemtoManual(th float64) float64 {
	f := g.Femto
	if !f.Active() || f.ManualDeg <= 0 {
		return 0
	}
	return sectorWeight(th, f.ManualPosDeg, f.ManualDeg)
}

// FemtoSeat: Gewicht des Höhenversatzes bei θ (1 rundum, sonst Sektor mit cos²-Flanken).
func (g Graft) FemtoSeat(th float64) float64 {
	f := g.Femto
	if !f.Active() || f.SeatMm == 0 {
		return 0
	}
	if f.SeatDeg <= 0 || f.SeatDeg >= 360 {
		return 1
	}
	return sectorWeight(th, f.SeatPosDeg, f.SeatDeg)
}

// DonorSwellSec: Gewicht der zusätzlichen Spenderquellung bei θ (0…1).
func (g Graft) DonorSwellSec(th float64) float64 {
	if g.DonorSwellSecPct == 0 || g.DonorSwellSecDeg <= 0 {
		return 0
	}
	if g.DonorSwellSecDeg >= 360 {
		return 1
	}
	return sectorWeight(th, g.DonorSwellSecPosDeg, g.DonorSwellSecDeg)
}

// sectorWeight: 1 im Sektor (Mitte pos, Breite width in °), cos²-Flanken über 10°, sonst 0.
func sectorWeight(th, pos, width float64) float64 {
	d2r := math.Pi / 180
	u := math.Remainder(th-pos*d2r, 2*math.Pi)
	h, e := width/2*d2r, 10*d2r
	switch a := math.Abs(u); {
	case a <= h-e/2:
		return 1
	case a >= h+e/2:
		return 0
	default:
		c := math.Cos(math.Pi / 2 * (a - (h - e/2)) / e)
		return c * c
	}
}

// PKSuture: Naht des Transplantats als einzelne Stiche mit fester Fadenspannung.
type PKSuture struct {
	Kind       string  `json:"kind"`         // "" (ohne), running, double (Hoffmann), interrupted
	Bites      float64 `json:"bites"`        // Stiche je Faden
	DonorMm    float64 `json:"donorMm"`      // Einstich im Spender: Abstand vom Wundrand (mm)
	HostMm     float64 `json:"hostMm"`       // Ausstich im Wirt: Abstand vom Wundrand (mm)
	DepthPct   float64 `json:"depthPct"`     // Stichtiefe (% der Dicke von vorn)
	TensionG   float64 `json:"tensionG"`     // Fadenspannung (g)
	ObliqueDeg float64 `json:"obliqueDeg"`   // Schrägung jedes Stichs (°, Kreuzstich)
	Thread2Pct float64 `json:"thread2Pct"`   // Spannung des 2. Fadens (Kreuzstich) relativ zum 1. (%, 0 = gleich)
	SDPosDeg   float64 `json:"sdPosDeg"`     // Streuung: Stichposition (°)
	SDLenMm    float64 `json:"sdLenMm"`      // Streuung: Abstand vom Wundrand (mm, je Seite)
	SDDepthPct float64 `json:"sdDepthPct"`   // Streuung: Stichtiefe (%-Punkte)
	SDTension  float64 `json:"sdTensionPct"` // Streuung: Spannung (%, nur Einzelknüpfnähte)
	Seed       float64 `json:"seed"`         // Zufallszahl (0 = jedes Mal neu)
}

// Torsion: ist eine Fehllage der Kardinalnähte eingestellt?
func (g Graft) Torsion() bool {
	return g.Enable && (g.Card2Deg != 0 || g.Card3Deg != 0 || g.Card4Deg != 0 || g.TwistDeg != 0)
}

// Misfit: ist eine Fehllage oder Fehlpassung des Transplantats eingestellt?
func (g Graft) Misfit() bool {
	return g.Torsion() || (g.Enable && (g.Suture.Kind != "" || g.OversizeMm != 0 || g.DonorSwellPct != 0 || g.DonorSwellSecPct != 0 || g.HostOvalMm != 0 || g.DonorCutDeg != g.HostCutDeg || g.HostTiltDeg != 0 || g.Femto.Errors()))
}

// CXL: Crosslinking-Protokoll.
type CXL struct {
	Enable           bool    `json:"enable"`
	Protocol         string  `json:"protocol"`
	ZoneMm           float64 `json:"zoneMm"`
	CenterOnCone     bool    `json:"centerOnCone"`
	XMm              float64 `json:"xMm"`
	YMm              float64 `json:"yMm"`
	DepthUm          float64 `json:"depthUm"`          // 0 = Demarkationstiefe des Protokolls
	SoakUm           float64 `json:"soakUm"`           // Dickenabnahme des dünnsten Stromas vom Abrasio bis zum UV-Beginn (µm; 0 = Dicke gilt bei UV-Beginn)
	SwellToUm        float64 `json:"swellToUm"`        // Stroma vor der Bestrahlung auf diese Dicke quellen (0 = nicht)
	SwellRibo        bool    `json:"swellRibo"`        // mit hypoosmolarem Riboflavin statt mit sterilem Wasser gequollen
	SwellHalfMin     float64 `json:"swellHalfMin"`     // Halbwertszeit des Quellungsrückgangs während der Bestrahlung (min; 0 = hält an)
	EndoLossMaxPct   float64 `json:"endoLossMaxPct"`   // hinnehmbarer Zelltod an der dünnsten Stelle (%)
	EndoToleranceX   float64 `json:"endoToleranceX"`   // Faktor auf die Schadensschwelle (1 = an Kymionis 2012 angepasst)
	EndoCoverMin     float64 `json:"endoCoverMin"`     // kleinste Dichte, die eine geschlossene Zellschicht noch decken kann (Zellen/mm²)
	EndoCellsPerMm   float64 `json:"endoCellsPerMm"`   // Endothelzelldichte vor der Behandlung (Zellen/mm²)
	EndoByReserve    bool    `json:"endoByReserve"`    // Höchstdauer nach der Reserve beurteilen statt nach dem Zelltod an der dünnsten Stelle
	EndoReservePupil float64 `json:"endoReservePupil"` // Dichte, die in der Pupille erhalten bleiben soll (Zellen/mm²)
	EndoReserveOut   float64 `json:"endoReserveOut"`   // Dichte, die außerhalb der Pupille erhalten bleiben soll (Zellen/mm²)
	PupilMm          float64 `json:"pupilMm"`          // Pupillendurchmesser (mm)
	PupilXMm         float64 `json:"pupilXMm"`         // Lage der Pupillenmitte (mm)
	PupilYMm         float64 `json:"pupilYMm"`
	IrradMWcm2       float64 `json:"irradMWcm2"` // Bestrahlungsstärke (0 = Protokoll)
	Minutes          float64 `json:"minutes"`    // Bestrahlungsdauer (0 = Protokoll)
}

// Refractive: LASIK, PRK oder SMILE (myope Korrektur).
type Refractive struct {
	Enable bool    `json:"enable"`
	Kind   string  `json:"kind"`   // lasik, prk, smile
	CorrD  float64 `json:"corrD"`  // korrigierte Refraktion (dpt, negativ = Myopie)
	OZMm   float64 `json:"ozMm"`   // optische Zone
	FlapUm float64 `json:"flapUm"` // Flapdicke LASIK
	FlapMm float64 `json:"flapMm"` // Flapdurchmesser
	CapUm  float64 `json:"capUm"`  // Kappendicke SMILE
}

// Incisions: bogenförmige Relaxationsschnitte (AK/LRI, auch im Transplantat).
type Incisions struct {
	Enable   bool    `json:"enable"`
	RadiusMm float64 `json:"radiusMm"`
	DepthPct float64 `json:"depthPct"`
	ArcDeg   float64 `json:"arcDeg"`
	AxisDeg  float64 `json:"axisDeg"` // Meridian der Schnittmitte (steiler Meridian)
	Paired   bool    `json:"paired"`
}

// Sutures: aufsteilende Kompressionsnähte (radiale Einzelknüpfnähte).
type Sutures struct {
	Enable     bool    `json:"enable"`
	AxisDeg    float64 `json:"axisDeg"` // Meridian, der aufgesteilt werden soll
	Count      float64 `json:"count"`   // Nähte je Seite
	SpacingDeg float64 `json:"spacingDeg"`
	RInMm      float64 `json:"rInMm"`
	ROutMm     float64 `json:"rOutMm"`
	TightenUm  float64 `json:"tightenUm"` // Verkürzung beim Knüpfen
	Paired     bool    `json:"paired"`
}

// Measure: virtuelle Messungen.
type Measure struct {
	GAT       bool    `json:"gat"`
	Corvis    bool    `json:"corvis"`
	NI        bool    `json:"ni"`
	NIRcpMmHg float64 `json:"niRcpMmHg"` // 0 = IOP des Auges
	// Viskoelastizität im Luftstoß (ein Prony-Glied, Kling et al. 2014): Anteil an der Sofortsteifigkeit, Relaxationszeit
	ViscFracPct float64 `json:"viscFracPct"` // 0 = rein elastisch
	ViscTauMs   float64 `json:"viscTauMs"`
}

// Progression: Verlauf über Jahre (dehnungsgesteuerte Schwächung).
type Progression struct {
	Enable bool    `json:"enable"`
	Years  float64 `json:"years"`
}

// Series: Messreihe über den wahren Augeninnendruck.
type Series struct {
	FromMmHg float64 `json:"fromMmHg"`
	ToMmHg   float64 `json:"toMmHg"`
	StepMmHg float64 `json:"stepMmHg"`
	Mode     string  `json:"mode"` // rebuild: Auge je Druck neu ansetzen; load: Geometrie beim Ausgangsdruck, nur Druck ändern
}

// Numerics: Gitter.
type Numerics struct {
	Rings     int    `json:"rings"`
	Meridians int    `json:"meridians"`
	Boundary  string `json:"boundary"` // Limbus: slide (gleitend radial, Standard) oder fixed
}

// Default liefert ein gesundes Standardauge ohne Eingriffe.
func Default() Config {
	return Config{
		Eye: Eye{KMeanD: 43.5, CylD: 0.5, CylAxisDeg: 90, Q: -0.2, CCTUm: 545, PeriphUm: 110, EpiUm: 50,
			LimbusMm: 11.7, IOPMmHg: 15, AgeY: 35, Stiffness: 1},
		Keratoconus: Keratoconus{Stage: 2, XMm: 0.4, YMm: -1.0, WidthMm: 1.3},
		Edema:       Edema{StromaUm: 100},
		Culture:     Culture{DaysI: 19, HoursII: 72, ColloidII: 10.2, LayerMm: 5.6, EndoLeak: 100, CellsPerMm: 2300, FoldsAbsorb: true, DeathPct: 0.4, FoldFactor: 3.7, FoldBandUm: 250, FoldSpaceUm: 550},
		Graft: Graft{DiamMm: 7.5, DonorAgeY: 65, DonorCCTUm: 540, ScarFactor: 0.5, HostKC: true, Card1AxisDeg: 90,
			Suture: PKSuture{Bites: 8, DonorMm: 1.0, HostMm: 1.0, DepthPct: 80, TensionG: 0.5, ObliqueDeg: 15, Seed: 1},
			Femto:  PKFemto{PostMm: 9.0, Applanation: "flat", DistortPct: 50, ManualPosDeg: 90}},
		CXL:         CXL{Protocol: "dresden", ZoneMm: 9, CenterOnCone: true, SwellRibo: true, SwellHalfMin: CXLSwellHalf, EndoCellsPerMm: 2700, EndoCoverMin: 350, EndoLossMaxPct: 1, EndoToleranceX: 1, EndoReservePupil: 2000, EndoReserveOut: 1000, PupilMm: 4},
		Refractive:  Refractive{Kind: "lasik", CorrD: -6, OZMm: 6.5, FlapUm: 110, FlapMm: 9, CapUm: 120},
		Incisions:   Incisions{RadiusMm: 3.75, DepthPct: 85, ArcDeg: 60, AxisDeg: 90, Paired: true},
		Sutures:     Sutures{AxisDeg: 0, Count: 2, SpacingDeg: 20, RInMm: 3.0, ROutMm: 4.5, TightenUm: 20, Paired: true},
		Measure:     Measure{GAT: true, Corvis: true, NI: true, ViscFracPct: 30, ViscTauMs: 10},
		Progression: Progression{Years: 5},
		Numerics:    Numerics{Rings: 20, Meridians: 40, Boundary: "slide"},
		Series:      Series{FromMmHg: 10, ToMmHg: 30, StepMmHg: 5, Mode: "rebuild"},
	}
}

// Protocol beschreibt ein CXL-Protokoll.
type Protocol struct {
	Key, Name string
	Eta       float64 // Wirksamkeit relativ zu Dresden (ΔE_HZ, Lohmüller 2025)
	DepthUm   float64 // Demarkationstiefe (Annahme/Literatur)
	EpiOn     bool
	ELZA      bool
	IrradMW   float64 // UV-Bestrahlungsstärke (mW/cm²)
	UVMin     float64 // UV-Bestrahlungsdauer (min)
	SwellT2   float64 // Dickenfaktor während der Behandlung (ex vivo Schwein, Lohmüller 2025 Tab. 4); 0 = unbekannt
}

// Protocols: ΔE_HZ aus den LMEM-Schätzern von Lohmüller et al. 2025 (Tab. 3 und 5) relativ zu
// 3 mW/cm² mit 0,1 % Riboflavin + 1,1 % HPMC (23,8 kPa). Tiefen: 300 µm Dresden (Frigelli 2026),
// beschleunigte Protokolle flacher (Modellannahme), ELZA-PACE 400 µm im Konusfleck.
var Protocols = []Protocol{
	{"dresden", "Dresden 3 mW/cm² · 30 min · Riboflavin + HPMC", 1.0, 300, false, false, 3, 30, 519.13 / 420.25},
	{"iso", "Dresden 3 mW/cm² · Riboflavin 0,1 % ohne Zusatz", 27.64 / 23.82, 300, false, false, 3, 30, 630.08 / 480.33},
	{"dextran", "Dresden 3 mW/cm² · Riboflavin + 20 % Dextran", 35.07 / 23.82, 300, false, false, 3, 30, 338.59 / 437.36},
	{"acc6", "beschleunigt 6 mW/cm² · 15 min", 27.52 / 23.75, 280, false, false, 6, 15, 0},
	{"acc9", "beschleunigt 9 mW/cm² · 10 min", 18.74 / 23.75, 250, false, false, 9, 10, 0},
	{"acc18", "beschleunigt 18 mW/cm² · 5–6 min", 23.52 / 23.75, 200, false, false, 18, 5, 0},
	{"acc30", "beschleunigt 30 mW/cm² · 3 min", 13.77 / 23.75, 150, false, false, 30, 3, 0},
	{"epion", "epi-on (transepithelial), Annahme", 0.4, 150, true, false, 3, 30, 0},
	{"elza", "ELZA-PACE (4 mm 14–15 J/cm² epi-off, 9 mm 8,1 J/cm² epi-on)", 1.0, 300, false, true, 18, 13.9, 0},
}

// ProtocolByKey sucht ein Protokoll.
func ProtocolByKey(k string) Protocol {
	for _, p := range Protocols {
		if p.Key == k {
			return p
		}
	}
	return Protocols[0]
}
