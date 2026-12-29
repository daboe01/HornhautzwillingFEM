// Copyright © 2026 Prof. Dr. Daniel Böhringer, Klinik für Augenheilkunde, Universitätsklinikum Freiburg.
// Alle Rechte vorbehalten. Nur für Forschung sowie Aus- und Weiterbildung, kein Medizinprodukt.

package cornea

import (
	"fmt"
	"math"

	"hornhautzwilling/fem"
)

// MMHG: 1 mmHg in MPa.
const MMHG = 1.33322e-4

// Kalibrierte Materialkonstanten (siehe Handbuch, Kapitel Kalibrierung).
var (
	Mu0      = 0.100 // MPa, Matrix (Neo-Hooke, μ = 2 C10)
	K10      = 0.70  // MPa, Kollagen k1 (vorn)
	K20      = 1000. // k2
	PostFrac = 0.38  // k1 hinten / vorn (Nambiar 2023)
	NL       = 12    // Schichten über die Dicke
	KCXLRef  = 16.3  // Steifigkeitsfaktor Dresden-CXL (Frigelli 2026, Tab. 1)
	EBendFib = 0.3   // Faseranteil an der Biegesteifigkeit (Lamellen tragen Druck kaum)
	EBendMat = 0.3   // Matrixanteil an der Biegesteifigkeit (Lamellen gleiten, schubweicher Lagenaufbau)
	EBendCXL = 1.0   // Anteil der CXL-Versteifung in der Biegesteifigkeit (1 = voll, Abflachung kaum empfindlich)
)

// Layer ist eine Schicht eines Dreiecks.
type Layer struct {
	Z, Dz  float64 // Lage relativ zur Referenzmittelfläche, Dicke (mm)
	Depth0 float64 // Tiefe ab ursprünglicher Vorderfläche (mm)
	Mu, K1 float64 // Grundwerte (MPa)
	Alive  bool
	Mult   float64 // Eingriffsfaktor auf k1 (Flap, Kappe)
	MultMu float64
	Cxl    float64 // CXL-Faktor (≥ 1)
}

// Model ist ein aufgebautes Auge.
type Model struct {
	Cfg       Config
	Mesh      *fem.Mesh
	Md        *fem.Model
	X         []fem.Vec // Gleichgewichtslage beim IOP
	Ref       []fem.Vec // spannungsfreie Referenzlage (nach dem Prestress)
	Target    []fem.Vec
	AOff      []float64 // Vorderfläche über Mittelfläche (Referenz, mm), nach Abtrag
	POff      []float64
	Lay       [][]Layer
	Dmg       []float64 // Schwächung durch Progression (1 = intakt)
	KCw       []float64 // Konusgewicht je Dreieck (0–1)
	Cone      [2]float64
	Notes     []string
	Warn      []string
	Events    []string
	Abl       []float64 // Abtrag je Dreieck (PRK, mm)
	PTA       float64
	StromaMin float64
	Plan      *Plan   // CXL: Quellung, UV-Optik, Tiefe (nil = kein CXL)
	BendF     float64 // Faktor auf die Biegekopplung (Ödem)
}

// Clone kopiert ein Modell tief (für Vergleiche vor/nach).
func (m *Model) Clone() *Model {
	c := *m
	md := *m.Md
	md.El = append([]fem.Elem(nil), m.Md.El...)
	md.HK = append([]float64(nil), m.Md.HK...)
	md.Theta0 = append([]float64(nil), m.Md.Theta0...)
	md.X = fem.Copy(m.Md.X)
	md.Springs = append([]fem.Spring(nil), m.Md.Springs...)
	md.Tendons = append([]fem.Tendon(nil), m.Md.Tendons...)
	md.Pext = nil
	md.Plate = nil
	c.Md = &md
	c.X = fem.Copy(m.X)
	c.AOff = append([]float64(nil), m.AOff...)
	c.POff = append([]float64(nil), m.POff...)
	c.Dmg = append([]float64(nil), m.Dmg...)
	if m.Abl != nil {
		c.Abl = append([]float64(nil), m.Abl...)
	}
	c.Lay = make([][]Layer, len(m.Lay))
	for i := range m.Lay {
		c.Lay[i] = append([]Layer(nil), m.Lay[i]...)
	}
	c.Notes = append([]string(nil), m.Notes...)
	c.Warn = append([]string(nil), m.Warn...)
	c.Events = append([]string(nil), m.Events...)
	return &c
}

func clamp(x, a, b float64) float64 { return math.Max(a, math.Min(b, x)) }
func smooth(a, b, x float64) float64 {
	t := clamp((x-a)/(b-a), 0, 1)
	return t * t * (3 - 2*t)
}

// AgeFactor: Kollagensteifigkeit nimmt mit dem Alter zu (Elsheikh et al. 2007, Größenordnung).
func AgeFactor(age float64) float64 { return clamp(1+0.012*(age-40), 0.7, 1.6) }

// Ödem: Biegekopplung der gequollenen Lamellen ∝ s^(−EdemaBendExp) (Modellannahme, siehe Handbuch),
// Moduln je Volumen ∝ s^(−EdemaSoftExp) (1 = reine Verdünnung).
// Biegekopplung über die Dicke: Die Lamellen sind nur teilweise schubfest verbunden; die Biegesteifigkeit wächst
// daher schwächer als mit der dritten Potenz der Dicke: D ∝ t³ · (t/BendTRef)^(−BendThickExp) (Modellannahme,
// abgestimmt an der Dickenabhängigkeit der Goldmann-Messung gegen intrakameralen Druck, Feltgen et al. 2001).
var (
	BendThickExp = 2.0
	BendTRef     = 0.545 // mm
)

var (
	EdemaBendExp = 0.0
	EdemaSoftExp = 1.0
)

// deriveDiseases koppelt die Stadienwerte und schreibt Notes.
func deriveDiseases(c *Config, notes *[]string) {
	if ed := &c.Edema; ed.Enable && ed.StromaUm > 0 && ed.swell == 0 {
		st0 := math.Max(c.Eye.CCTUm-c.Eye.EpiUm, 100)
		ed.swell = (st0 + ed.StromaUm) / st0
		c.Eye.CCTUm += ed.StromaUm
		c.Eye.PeriphUm *= ed.swell
		*notes = append(*notes, fmt.Sprintf("Hornhautödem: Stroma %.0f → %.0f µm (×%.2f), zentrale Dicke %.0f µm; Kollagen und Matrix verdünnt (Moduln ×%.2f), Lamellenkopplung der Biegung ×%.2f (Modellannahme)%s",
			st0, st0+ed.StromaUm, ed.swell, c.Eye.CCTUm, math.Pow(ed.swell, -EdemaSoftExp), math.Pow(ed.swell, -EdemaBendExp), map[bool]string{true: "; Epithelödem", false: ""}[ed.Epithelial]))
	}
	k := &c.Keratoconus
	if k.Enable || (c.Graft.Enable && c.Graft.HostKC) {
		s := clamp(k.Stage, 1, 4)
		// Amsler-Krumeich: Kmax ≤ 48 / 48–53 / 53–55 / > 55 dpt; Pachymetrie > 500 / 400–500 / 200–400
		k.kmax = 46 + 3.6*(s-1) + 0.6*(s-1)*(s-1)
		k.thinnest = 510 - 55*(s-1)
		k.alpha = 1.8 + 0.35*(s-1)
		if k.KmaxD > 0 {
			k.kmax = k.KmaxD
		}
		if k.ThinnestUm > 0 {
			k.thinnest = k.ThinnestUm
		}
		if k.Alpha > 0 {
			k.alpha = k.Alpha
		}
		*notes = append(*notes, fmt.Sprintf("Keratokonus Stadium %.1f: Kmax %.1f dpt, dünnste Stelle %.0f µm, Schwächung α = %.2f (k1 im Konuszentrum ÷ α, Frigelli 2026)%s",
			s, k.kmax, k.thinnest, k.alpha, map[bool]string{true: " – Werte teils gemessen", false: " – aus dem Stadium"}[k.KmaxD > 0 || k.ThinnestUm > 0 || k.Alpha > 0]))
	}
}

// geometry: Vorderflächenhöhe (mm, Apex ≈ 0, nach hinten negativ) und Gesamtdicke (mm) am Ort (x, y).
type geometry struct {
	c               *Config
	ampKC           float64
	coneX, coneY, w float64
	thinKC          float64
	graftR          float64
	kcOn            bool
}

func (g *geometry) sag(x, y float64) float64 {
	e := g.c.Eye
	r2 := x*x + y*y
	th := math.Atan2(y, x)
	ax := e.CylAxisDeg * math.Pi / 180
	K := e.KMeanD + 0.5*e.CylD*math.Cos(2*(th-ax))
	cv := K / 337.5
	q := 1 - (1+e.Q)*cv*cv*r2
	if q < 0.05 {
		q = 0.05
	}
	return cv * r2 / (1 + math.Sqrt(q))
}

func (g *geometry) graftMask(x, y float64) float64 {
	if g.graftR <= 0 {
		return 0
	}
	r := math.Hypot(x, y)
	return 1 - smooth(g.graftR-0.25, g.graftR+0.25, r)
}

func (g *geometry) cone(x, y float64) float64 {
	dx, dy := x-g.coneX, y-g.coneY
	return math.Exp(-(dx*dx + dy*dy) / (2 * g.w * g.w))
}

func (g *geometry) antZ(x, y float64) float64 {
	z := -g.sag(x, y)
	if g.ampKC > 0 {
		z += g.ampKC * g.cone(x, y) * (1 - g.graftMask(x, y))
	}
	return z
}

func (g *geometry) thick(x, y float64) float64 {
	e := g.c.Eye
	r := math.Hypot(x, y)
	RL := e.LimbusMm / 2
	t := e.CCTUm/1000 + e.PeriphUm/1000*(r/RL)*(r/RL)
	if g.graftR > 0 {
		gm := g.graftMask(x, y)
		td := g.c.Graft.DonorCCTUm/1000 + e.PeriphUm/1000*(r/RL)*(r/RL)
		t = gm*td + (1-gm)*t
	}
	if g.thinKC > 0 {
		t -= g.thinKC * math.Exp(-((x-g.coneX)*(x-g.coneX)+(y-g.coneY)*(y-g.coneY))/(2*1.2*1.2*g.w*g.w)) * (1 - g.graftMask(x, y))
	}
	return t
}

// tangentialKmax: geometrischer Kmax (tangential, dpt) der Vorderfläche innerhalb r < 4 mm.
func (g *geometry) tangentialKmax() float64 {
	mx := 0.0
	h := 0.05
	for r := 0.1; r < 4.0; r += 0.1 {
		for a := 0; a < 72; a++ {
			th := float64(a) * math.Pi / 36
			c, s := math.Cos(th), math.Sin(th)
			z := func(rr float64) float64 { return g.antZ(rr*c, rr*s) }
			z0, zp, zm := z(r), z(r+h), z(r-h)
			d1 := (zp - zm) / (2 * h)
			d2 := (zp - 2*z0 + zm) / (h * h)
			k := -d2 / math.Pow(1+d1*d1, 1.5) * 337.5
			if k > mx {
				mx = k
			}
		}
	}
	return mx
}

// newGeometry legt Vorderfläche und Dicke fest (Konus über die Ziel-Kmax eingestellt).
func newGeometry(cp *Config, notes *[]string) *geometry {
	c := *cp
	g := &geometry{c: cp, w: c.Keratoconus.WidthMm}
	if g.w <= 0.3 {
		g.w = 0.3
	}
	if c.Graft.Enable {
		g.graftR = c.Graft.DiamMm / 2
	}
	g.kcOn = c.Keratoconus.Enable || (c.Graft.Enable && c.Graft.HostKC)
	if g.kcOn {
		g.coneX, g.coneY = c.Keratoconus.XMm, c.Keratoconus.YMm
		// Konusamplitude so, dass der geometrische Kmax dem Ziel entspricht
		lo, hi := 0.0, 0.4
		base := g.tangentialKmax()
		if c.Keratoconus.kmax > base {
			for it := 0; it < 30; it++ {
				g.ampKC = 0.5 * (lo + hi)
				if g.tangentialKmax() < c.Keratoconus.kmax {
					lo = g.ampKC
				} else {
					hi = g.ampKC
				}
			}
		}
		t0 := g.thick(g.coneX, g.coneY)
		g.thinKC = math.Max(0, t0-c.Keratoconus.thinnest/1000)
		if notes != nil {
			*notes = append(*notes, fmt.Sprintf("Konus: Vorwölbung %.0f µm (σ %.1f mm) bei (%.1f; %.1f) mm, Ausdünnung %.0f µm", g.ampKC*1000, g.w, g.coneX, g.coneY, g.thinKC*1000))
		}
	}
	return g
}

// Profile liefert für einen Meridian (°) Vorder- und Rückfläche der Zielgeometrie (Schnittbild
// ohne Rechnung): Radius (mm, −RL…RL), Vorderfläche, Rückfläche (mm).
func Profile(cfg Config, axisDeg float64, n int) (r, ant, post []float64, notes []string) {
	c := cfg
	deriveDiseases(&c, &notes)
	g := newGeometry(&c, &notes)
	RL := c.Eye.LimbusMm / 2
	a := axisDeg * math.Pi / 180
	for k := 0; k <= n; k++ {
		rr := -RL + 2*RL*float64(k)/float64(n)
		x, y := rr*math.Cos(a), rr*math.Sin(a)
		r = append(r, rr)
		z := g.antZ(x, y)
		ant = append(ant, z)
		post = append(post, z-g.thick(x, y))
	}
	return
}

// Build baut das Auge (Geometrie, Material), sucht die spannungsfreie Referenz (Prestress)
// und löst das Gleichgewicht beim IOP. Eingriffe werden danach mit ApplyInterventions angewandt.
func Build(cfg Config) (*Model, error) {
	c := cfg
	if c.Numerics.Rings < 8 {
		c.Numerics.Rings = 8
	}
	if c.Numerics.Meridians < 16 {
		c.Numerics.Meridians = 16
	}
	c.Numerics.Meridians += c.Numerics.Meridians % 2
	m := &Model{Cfg: c}
	deriveDiseases(&m.Cfg, &m.Notes)
	c = m.Cfg
	e := c.Eye
	RL := e.LimbusMm / 2
	mesh := fem.PolarMesh(c.Numerics.Rings, c.Numerics.Meridians, RL)
	m.Mesh = mesh
	g := newGeometry(&m.Cfg, &m.Notes)
	kcOn := g.kcOn
	m.Cone = [2]float64{g.coneX, g.coneY}

	// Ziel-Mittelfläche aus Vorderfläche und Dicke
	N := mesh.N
	m.Target = make([]fem.Vec, N)
	m.AOff = make([]float64, N)
	m.POff = make([]float64, N)
	h := 1e-3
	for i := 0; i < N; i++ {
		x, y := mesh.XY[i][0], mesh.XY[i][1]
		z := g.antZ(x, y)
		zx := (g.antZ(x+h, y) - g.antZ(x-h, y)) / (2 * h)
		zy := (g.antZ(x, y+h) - g.antZ(x, y-h)) / (2 * h)
		n := fem.Vec{-zx, -zy, 1}
		n = fem.Scale(n, 1/fem.Norm(n))
		t := g.thick(x, y)
		m.Target[i] = fem.Sub(fem.Vec{x, y, z}, fem.Scale(n, t/2))
		m.AOff[i] = t / 2
		m.POff[i] = -t / 2
	}

	// Material je Dreieck
	md := fem.NewModel(mesh)
	// Lagerung am Limbus
	switch c.Numerics.Boundary {
	case "fixed":
	default:
		// gleitend: nur radial im Kugelkoordinatensystem um den Krümmungsmittelpunkt (Frigelli 2025/2026)
		md.SlideDir = make([]fem.Vec, N)
		md.SlideK = 100
		Rc := 337.5 / e.KMeanD
		for j := 0; j < mesh.NM; j++ {
			n := mesh.Node(mesh.NR, j)
			mesh.Fixed[n] = false
			d := fem.Sub(m.Target[n], fem.Vec{0, 0, -Rc})
			md.SlideDir[n] = fem.Scale(d, 1/fem.Norm(d))
		}
	}
	md.K2 = K20
	m.Md = md
	nT := len(mesh.Tris)
	m.Lay = make([][]Layer, nT)
	m.Dmg = make([]float64, nT)
	m.KCw = make([]float64, nT)
	fAge := AgeFactor(e.AgeY) * math.Max(e.Stiffness, 0.1)
	fDonor := AgeFactor(c.Graft.DonorAgeY)
	epi := e.EpiUm / 1000
	fEd := 1.0
	m.BendF = 1
	if c.Edema.swell > 0 {
		fEd = math.Pow(c.Edema.swell, -EdemaSoftExp)
		m.BendF = math.Pow(c.Edema.swell, -EdemaBendExp)
	}
	for t, tr := range mesh.Tris {
		cx := (mesh.XY[tr[0]][0] + mesh.XY[tr[1]][0] + mesh.XY[tr[2]][0]) / 3
		cy := (mesh.XY[tr[0]][1] + mesh.XY[tr[1]][1] + mesh.XY[tr[2]][1]) / 3
		r := math.Hypot(cx, cy)
		a := (m.AOff[tr[0]] + m.AOff[tr[1]] + m.AOff[tr[2]]) / 3
		p := (m.POff[tr[0]] + m.POff[tr[1]] + m.POff[tr[2]]) / 3
		tt := a - p
		stroma := tt - epi
		// Fasern: zentral orthogonal (nasal-temporal, superior-inferior), limbal zirkulär
		w := smooth(3.6, 5.4, r)
		el := &md.El[t]
		el.FibG = [3]fem.Vec{{1, 0, 0}, {0, 1, 0}, {-cy / math.Max(r, 1e-6), cx / math.Max(r, 1e-6), 0}}
		el.FibW = [3]float64{0.5 * (1 - 0.5*w), 0.5 * (1 - 0.5*w), 0.7 * w}
		// Faktoren
		f := fAge
		gm := g.graftMask(cx, cy)
		if c.Graft.Enable {
			f = gm*fDonor*math.Max(e.Stiffness, 0.1) + (1-gm)*fAge
			if math.Abs(r-g.graftR) < 0.3 {
				f *= c.Graft.ScarFactor
			}
		}
		kcf := 1.0
		if kcOn {
			cw := g.cone(cx, cy) * (1 - gm)
			// gleitender Übergang: Zentrum ÷ α, zum Rand linear zurück (Frigelli 2026)
			m.KCw[t] = cw
			kcf = 1 / (1 + (c.Keratoconus.alpha-1)*cw)
		}
		m.Dmg[t] = 1
		L := make([]Layer, NL)
		dz := tt / float64(NL)
		for l := 0; l < NL; l++ {
			z := a - (float64(l)+0.5)*dz
			d0 := a - z
			ly := Layer{Z: z, Dz: dz, Depth0: d0, Alive: true, Mult: 1, MultMu: 1, Cxl: 1}
			if d0 < epi {
				ly.Mu = 0.2 * Mu0
				ly.K1 = 0
			} else {
				ds := (d0 - epi) / math.Max(stroma, 0.05)
				ly.Mu = Mu0 * f * fEd
				ly.K1 = K10 * f * kcf * fEd * (1 - (1-PostFrac)*ds)
			}
			L[l] = ly
		}
		m.Lay[t] = L
	}
	m.UpdateMaterial()

	// Prestress: Referenz so suchen, dass die Lage beim IOP der Zielgeometrie entspricht
	md.P = e.IOPMmHg * MMHG
	X := fem.Copy(m.Target)
	var x []fem.Vec
	for it := 0; it < 8; it++ {
		md.SetRef(X)
		m.Ref = fem.Copy(X)
		m.UpdateMaterial()
		x = fem.Copy(m.Target)
		if it == 0 {
			x = fem.Copy(X)
		}
		_, res := md.Solve(x, 40, 1e-6)
		if res > 1e-3 {
			return nil, fmt.Errorf("Gleichgewicht nicht gefunden (Prestress-Schritt %d, Residuum %.2g)", it, res)
		}
		mx := 0.0
		for i := range x {
			if mesh.Fixed[i] {
				continue
			}
			d := fem.Sub(x[i], m.Target[i])
			if n := fem.Norm(d); n > mx {
				mx = n
			}
			X[i] = fem.Sub(X[i], d)
		}
		if mx < 2e-4 {
			break
		}
	}
	m.X = x
	m.StromaMin = 1e9
	for i := 0; i < N; i++ {
		if s := (m.AOff[i]-m.POff[i])*1000 - e.EpiUm; s < m.StromaMin && math.Hypot(mesh.XY[i][0], mesh.XY[i][1]) < 4 {
			m.StromaMin = s
		}
	}
	return m, nil
}

// UpdateMaterial verdichtet die Schichten zu Membran- und Biegesteifigkeit.
func (m *Model) UpdateMaterial() {
	md := m.Md
	bf := m.BendF
	if bf == 0 {
		bf = 1
	}
	for t := range md.El {
		var Mm, K1m, Es, Ez float64
		dm := m.Dmg[t]
		for _, l := range m.Lay[t] {
			if !l.Alive {
				continue
			}
			dz := l.Dz * math.Pow(dm, 0.3)
			mu := l.Mu * l.MultMu * math.Sqrt(dm)
			k1 := l.K1 * l.Mult * l.Cxl * dm
			Mm += mu * dz
			K1m += k1 * dz
			E := (EBendMat*3*mu + EBendFib*l.K1*l.Mult*(1+(l.Cxl-1)*EBendCXL)*dm) * bf
			Es += E * dz
			Ez += E * l.Z * dz
		}
		zn := 0.0
		if Es > 0 {
			zn = Ez / Es
		}
		D, tt := 0.0, 0.0
		for _, l := range m.Lay[t] {
			if !l.Alive {
				continue
			}
			dz := l.Dz * math.Pow(dm, 0.3)
			mu := l.Mu * l.MultMu * math.Sqrt(dm)
			E := (EBendMat*3*mu + EBendFib*l.K1*l.Mult*(1+(l.Cxl-1)*EBendCXL)*dm) * bf
			D += 4.0 / 3.0 * E * ((l.Z-zn)*(l.Z-zn)*dz + dz*dz*dz/12)
			tt += dz
		}
		if BendThickExp != 0 && tt > 0 {
			D *= math.Pow(tt/BendTRef, -BendThickExp)
		}
		md.El[t].Mm = Mm
		md.El[t].K1m = K1m
		md.El[t].D = D
	}
	md.UpdateBending()
}

// Resolve löst das Gleichgewicht nach Material- oder Lastenänderungen neu (warm aus m.X).
func (m *Model) Resolve() error {
	m.Md.Plate = nil
	m.Md.Pext = nil
	m.Md.Fried = false
	m.Md.P = m.Cfg.Eye.IOPMmHg * MMHG
	_, res := m.Md.Solve(m.X, 60, 1e-6)
	if res > 1e-3 {
		return fmt.Errorf("Gleichgewicht nach Eingriff nicht gefunden (Residuum %.2g)", res)
	}
	return nil
}

// ThicknessNode: aktuelle Gesamtdicke je Knoten (mm), aus Referenzdicke, Abtrag, Schwächung und Flächendehnung.
func (m *Model) ThicknessNode(x []fem.Vec) []float64 {
	_, areal := m.Md.Strains(x)
	N := m.Mesh.N
	J := make([]float64, N)
	D := make([]float64, N)
	cnt := make([]float64, N)
	for t, tr := range m.Mesh.Tris {
		for _, n := range tr {
			J[n] += areal[t]
			D[n] += math.Pow(m.Dmg[t], 0.3)
			cnt[n]++
		}
	}
	out := make([]float64, N)
	for i := 0; i < N; i++ {
		out[i] = (m.AOff[i] - m.POff[i]) * D[i] / cnt[i] / (J[i] / cnt[i])
	}
	return out
}

// Normals: Knotennormalen der aktuellen Lage.
func (m *Model) Normals(x []fem.Vec) []fem.Vec {
	n := make([]fem.Vec, m.Mesh.N)
	for _, tr := range m.Mesh.Tris {
		a := fem.Cross(fem.Sub(x[tr[1]], x[tr[0]]), fem.Sub(x[tr[2]], x[tr[0]]))
		for _, k := range tr {
			n[k] = fem.Add(n[k], a)
		}
	}
	for i := range n {
		n[i] = fem.Scale(n[i], 1/fem.Norm(n[i]))
	}
	return n
}

// Anterior: Vorderflächenpunkte der Lage x.
func (m *Model) Anterior(x []fem.Vec) []fem.Vec {
	nrm := m.Normals(x)
	_, areal := m.Md.Strains(x)
	N := m.Mesh.N
	J := make([]float64, N)
	cnt := make([]float64, N)
	for t, tr := range m.Mesh.Tris {
		for _, k := range tr {
			J[k] += areal[t]
			cnt[k]++
		}
	}
	out := make([]fem.Vec, N)
	for i := 0; i < N; i++ {
		out[i] = fem.Add(x[i], fem.Scale(nrm[i], m.AOff[i]/(J[i]/cnt[i])))
	}
	return out
}

// Posterior: Rückflächenpunkte der Lage x.
func (m *Model) Posterior(x []fem.Vec) []fem.Vec {
	nrm := m.Normals(x)
	out := make([]fem.Vec, m.Mesh.N)
	for i := range out {
		out[i] = fem.Add(x[i], fem.Scale(nrm[i], m.POff[i]))
	}
	return out
}

// StromaElemUm: Stromadicke eines Dreiecks (µm, ohne Epithel, nach Abtrag).
func (m *Model) StromaElemUm(t int) float64 {
	L := m.Lay[t]
	if len(L) == 0 {
		return m.StromaMin
	}
	last := L[len(L)-1]
	d := last.Depth0 + last.Dz/2 - m.Cfg.Eye.EpiUm/1000 // Depth0 ist die Mitte der Schicht
	if m.Abl != nil {
		d -= m.Abl[t]
	}
	return math.Max(d, 0) * 1000
}

// Centroid: Grundrissmitte eines Dreiecks.
func (m *Model) Centroid(t int) (float64, float64) {
	tr := m.Mesh.Tris[t]
	return (m.Mesh.XY[tr[0]][0] + m.Mesh.XY[tr[1]][0] + m.Mesh.XY[tr[2]][0]) / 3,
		(m.Mesh.XY[tr[0]][1] + m.Mesh.XY[tr[1]][1] + m.Mesh.XY[tr[2]][1]) / 3
}

// ElemAOff: mittlerer Vorderflächenabstand eines Dreiecks (nach Abtrag).
func (m *Model) ElemAOff(t int) float64 {
	tr := m.Mesh.Tris[t]
	return (m.AOff[tr[0]] + m.AOff[tr[1]] + m.AOff[tr[2]]) / 3
}
