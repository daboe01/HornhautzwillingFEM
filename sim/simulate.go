// Copyright © 2026 Prof. Dr. Daniel Böhringer, Klinik für Augenheilkunde, Universitätsklinikum Freiburg.
// Alle Rechte vorbehalten. Nur für Forschung sowie Aus- und Weiterbildung, kein Medizinprodukt.

package sim

import (
	"fmt"
	"math"
	"strings"
	"sync"
	"time"

	"hornhautzwilling/cornea"
	"hornhautzwilling/fem"
)

// KV ist eine Kennzahl (Name, formatierter Wert).
type KV struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// Result ist das Ergebnis einer Simulation.
type Result struct {
	MapsSVG      string   `json:"mapsSvg"`
	SchematicSVG string   `json:"schematicSvg"`
	CorvisSVG    string   `json:"corvisSvg"`
	TonometrySVG string   `json:"tonometrySvg"`
	NISVG        string   `json:"niSvg"`
	ProgressSVG  string   `json:"progressSvg"`
	CultureSVG   string   `json:"cultureSvg"`
	CXLSVG       string   `json:"cxlSvg"`
	Metrics      []KV     `json:"metrics"`
	Notes        []string `json:"notes"`
	Warnings     []string `json:"warnings"`
	ElapsedMs    int64    `json:"elapsedMs"`
	HasPost      bool     `json:"hasPost"`
}

func f1(v float64) string { return strings.Replace(fmt.Sprintf("%.1f", v), ".", ",", 1) }
func f2(v float64) string { return strings.Replace(fmt.Sprintf("%.2f", v), ".", ",", 1) }
func f3(v float64) string { return strings.Replace(fmt.Sprintf("%.3f", v), ".", ",", 1) }
func f0(v float64) string { return fmt.Sprintf("%.0f", v) }

// pair formatiert "vorher → nachher (Δ)".
func pair(a, b float64, fm func(float64) string, post bool, unit string) string {
	if !post {
		return fm(a) + unit
	}
	d := b - a
	s := "+"
	if d < 0 {
		s = "−"
		d = -d
	}
	return fm(a) + " → " + fm(b) + unit + "  (" + s + fm(d) + ")"
}

// state bündelt die Auswertung eines Zustands.
type state struct {
	m   *cornea.Model
	T   *Topo
	gat *GATResult
	cv  *CorvisResult
	ni  []NIResult
	nic NIResult
	fib []float64
}

func measure(m *cornea.Model, cfg cornea.Config, ref []float64) *state {
	s := &state{m: m, T: Topography(m, m.X)}
	s.fib, _ = m.Md.Strains(m.X)
	if ref != nil {
		for k := range s.fib {
			if ref[k] > 0 {
				s.fib[k] /= ref[k]
			} else {
				s.fib[k] = 1
			}
		}
	}
	var wg sync.WaitGroup
	if cfg.Measure.GAT {
		wg.Add(1)
		go func() {
			defer wg.Done()
			g := GAT(m, m.X)
			s.gat = &g
		}()
	}
	if cfg.Measure.Corvis {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s.cv = Corvis(m, m.X)
		}()
	}
	if cfg.Measure.NI {
		cx, cy := 0.0, 0.0
		if cfg.Keratoconus.Enable {
			cx, cy = m.Cone[0], m.Cone[1]
		}
		rcp := cfg.Measure.NIRcpMmHg
		if rcp <= 0 {
			rcp = cfg.Eye.IOPMmHg
		}
		ps := []float64{5, 15, 25, 40}
		s.ni = make([]NIResult, len(ps))
		wg.Add(1)
		go func() {
			defer wg.Done()
			s.nic = NanoIndent(m, m.X, rcp, cx, cy)
			for k, p := range ps {
				s.ni[k] = NanoIndent(m, m.X, p, cx, cy)
			}
		}()
	}
	wg.Wait()
	return s
}

// elemToNode mittelt Elementwerte auf Knoten.
func elemToNode(m *cornea.Model, v []float64) []float64 {
	out := make([]float64, m.Mesh.N)
	cnt := make([]float64, m.Mesh.N)
	for t, tr := range m.Mesh.Tris {
		for _, n := range tr {
			out[n] += v[t]
			cnt[n]++
		}
	}
	for i := range out {
		out[i] /= cnt[i]
	}
	return out
}

// Simulate baut das Auge, wendet die Eingriffe an und führt die virtuellen Messungen aus.
func Simulate(cfg cornea.Config) (*Result, error) {
	t0 := time.Now()
	m, err := cornea.Build(cfg)
	if err != nil {
		return nil, err
	}
	c := m.Cfg
	res := &Result{Notes: append([]string(nil), m.Notes...)}
	var ref []float64
	if c.Keratoconus.Enable || c.Graft.Enable || c.Refractive.Enable || c.Incisions.Enable || c.Progression.Enable {
		ref, _ = HealthyRef(c)
	}
	var pre, post *state
	var mp *cornea.Model
	if c.HasInterventions() {
		mp = m.Clone()
		if err := mp.ApplyInterventions(); err != nil {
			return nil, err
		}
		res.HasPost = true
		res.Notes = append(res.Notes, mp.Events...)
		res.Warnings = append(res.Warnings, mp.Warn...)
	}
	var wg sync.WaitGroup
	wg.Add(1)
	go func() { defer wg.Done(); pre = measure(m, c, ref) }()
	if mp != nil {
		wg.Add(1)
		go func() { defer wg.Done(); post = measure(mp, c, ref) }()
	}
	// Verlauf parallel zu den Messungen
	var nat, with []ProgPoint
	if c.Progression.Enable {
		yrs := c.Progression.Years
		if yrs <= 0 {
			yrs = 5
		}
		mn := m.Clone()
		wg.Add(1)
		go func() { defer wg.Done(); nat = Progress(mn, ref, yrs) }()
		if mp != nil {
			mw := mp.Clone()
			wg.Add(1)
			go func() { defer wg.Done(); with = Progress(mw, ref, yrs) }()
		}
	}
	wg.Wait()
	res.Warnings = append(res.Warnings, m.Warn...)
	cur := pre
	if post != nil {
		cur = post
	}

	// Karten
	tlo, thi := 36.0, 56.0
	if pre.T.Kmax > 54 || (post != nil && post.T.Kmax > 54) {
		tlo, thi = 38, 66
	}
	sm := func(v []float64) []float64 { return smoothNodes(m, v, 2) }
	km := func(T *Topo) [][3]float64 { return [][3]float64{{T.KmaxX, T.KmaxY, 0}, {T.ThinX, T.ThinY, 1}} }
	specs := []mapSpec{{Title: "Tangentiale Krümmung – Ausgangszustand", Vals: sm(pre.T.Tan), Lo: tlo, Hi: thi, Scale: scaleTopo, Unit: "dpt", Step: 0.5, Marks: km(pre.T)}}
	if post != nil {
		d := make([]float64, len(pre.T.Tan))
		for i := range d {
			d[i] = post.T.Tan[i] - pre.T.Tan[i]
		}
		specs = append(specs,
			mapSpec{Title: "Tangentiale Krümmung – nach Eingriff", Vals: sm(post.T.Tan), Lo: tlo, Hi: thi, Scale: scaleTopo, Unit: "dpt", Step: 0.5, Marks: km(post.T)},
			mapSpec{Title: "Differenz (nachher − vorher)", Vals: sm(d), Lo: -4, Hi: 4, Scale: scaleDiv, Unit: "dpt", Step: 0.5})
	}
	phi := 700.0
	for _, v := range cur.T.Pachy {
		if v+50 > phi && !math.IsNaN(v) {
			phi = math.Ceil((v+50)/100) * 100
		}
	}
	specs = append(specs, mapSpec{Title: "Pachymetrie" + map[bool]string{true: " – nach Eingriff", false: ""}[post != nil], Vals: cur.T.Pachy, Lo: 300, Hi: phi, Scale: scalePachy, Unit: "µm", Step: 20, Marks: [][3]float64{{cur.T.ThinX, cur.T.ThinY, 1}}})
	if ref != nil {
		specs = append(specs, mapSpec{Title: "Faserdehnung ÷ gesundes Auge", Vals: elemToNode(cur.m, cur.fib), Lo: 0.6, Hi: 1.6, Scale: scaleDiv, Unit: "×"})
	}
	if c.CXL.Enable && post != nil {
		g := make([]float64, len(post.m.Mesh.Tris))
		for t := range g {
			s, n := 0.0, 0.0
			for _, l := range post.m.Lay[t] {
				s += l.Cxl
				n++
			}
			g[t] = s / n
		}
		specs = append(specs, mapSpec{Title: "CXL: mittlerer k1-Faktor (ganze Dicke)", Vals: elemToNode(post.m, g), Lo: 1, Hi: 8, Scale: scaleSeq, Unit: "×"})
		if pl := post.m.Plan; pl != nil && !pl.Pr.EpiOn {
			d := make([]float64, len(post.m.Mesh.Tris))
			hi := cornea.CXLEndoJcm2
			for t := range d {
				if b, ok := endoBeam(post.m, t); ok {
					d[t] = b.EndoDose()
					hi = math.Max(hi, d[t])
				}
			}
			specs = append(specs, mapSpec{Title: "UV-Dosis am Endothel, Schwelle " + f2(cornea.CXLEndoJcm2) + " J/cm²", Vals: elemToNode(post.m, d), Lo: 0, Hi: math.Ceil(hi*10) / 10, Scale: scaleSeq, Unit: "J/cm²"})
		}
	}
	var dm *DMResult
	if c.Edema.Enable {
		if r, err := DescemetFolds(cur.m, cur.m.X); err == nil {
			dm = r
			specs = append(specs, mapSpec{Title: "Descemet-Stauchung, Falten ab " + strings.Replace(fmt.Sprintf("%.1f %%", r.CritPct), ".", ",", 1), Vals: elemToNode(cur.m, r.Compr), Lo: 0, Hi: 15, Scale: scaleSeq, Unit: "%"})
		}
	}
	cols := 3
	if len(specs) == 4 || (len(specs) == 3 && dm != nil) {
		cols = 2
	}
	res.MapsSVG = mapsSVG(m.Mesh, specs, cols, 4.5)
	res.SchematicSVG = SectionSVG(c, pre, post)

	// Kennzahlen
	P := post != nil
	b := pre
	a := pre
	if P {
		a = post
	}
	kv := func(n, v string) { res.Metrics = append(res.Metrics, KV{n, v}) }
	kv("Zustand", map[bool]string{true: "Ausgangszustand → nach Eingriff(en)", false: "Ausgangszustand (keine Eingriffe aktiv)"}[P])
	kv("Kmax tangential (dpt)", pair(b.T.Kmax, a.T.Kmax, f2, P, ""))
	kv("KmaxZonalMean 1 mm (dpt)", pair(b.T.ZM1, a.T.ZM1, f2, P, ""))
	kv("KmaxZonalMean 3 mm (dpt)", pair(b.T.ZM3, a.T.ZM3, f2, P, ""))
	kv("KmaxZonalMean 5 mm (dpt)", pair(b.T.ZM5, a.T.ZM5, f2, P, ""))
	if P {
		if d, ar := OffConeDZ(b.T, a.T); ar > 1 {
			kv("Δ Krümmung außerhalb des Konus (dpt, 6 mm)", strings.Replace(fmt.Sprintf("%+.2f", d), ".", ",", 1))
		}
	}
	kv("Sim-K steil / flach (dpt, 3-mm-Zone)", f2(b.T.Ks)+" / "+f2(b.T.Kf)+map[bool]string{true: "  →  " + f2(a.T.Ks) + " / " + f2(a.T.Kf), false: ""}[P])
	kv("Hornhautastigmatismus (dpt × Achse °)", f2(b.T.Cyl)+" × "+f0(b.T.Axis)+map[bool]string{true: "  →  " + f2(a.T.Cyl) + " × " + f0(a.T.Axis), false: ""}[P])
	kv("Irreguläre Brechkraft (dpt, 3-mm-Zone, ohne Sphäre und Zylinder)", pair(IrregRMS(b.T, 1.5), IrregRMS(a.T, 1.5), f2, P, ""))
	kv("Zentrale Dicke (µm)", pair(b.T.CCT, a.T.CCT, f0, P, ""))
	kv("Dünnste Stelle (µm)", pair(b.T.Thinnest, a.T.Thinnest, f0, P, ""))
	if dm != nil {
		kv("Descemet: größte Stauchung / kritische Stauchung (%)", f1(dm.MaxCompr)+" / "+f1(dm.CritPct))
		if dm.FoldFrac > 0 {
			kv("Descemet-Falten (Anteil der 8-mm-Zone, Abstand)", fmt.Sprintf("%.0f %%, ≈ %.0f µm, %.0f %% radial", 100*dm.FoldFrac, dm.WaveUm, 100*dm.RadialFrac))
		} else {
			kv("Descemet-Falten", "keine")
		}
		if c.Edema.OrganCult {
			res.Notes = append(res.Notes, "Descemet: ohne Augendruck gerechnet (Organkultur); Topographie und Messungen gelten weiter beim eingestellten IOP. Die Karte zeigt nur Falten aus der Quellung; in Bildern der Hornhautbank fanden sich Falten auch bei dünneren Hornhäuten (Abschnitt Organkultur).")
		}
	}
	if pl := post.cxlPlan(); pl != nil && !pl.Pr.EpiOn {
		res.CXLSVG = cxlSVG(*pl)
	}
	if pl := post.cxlPlan(); pl != nil {
		kv("CXL: Stroma an der dünnsten Stelle bei UV-Beginn (µm)", f0(pl.UVStartUm)+map[bool]string{true: " (gequollen von " + f0(pl.FloorUm) + ")  →  am Ende der Bestrahlung " + f0(pl.EndUm), false: ""}[pl.Swollen])
		kv("CXL: vernetzte Tiefe / unvernetzter Saum über dem Endothel (µm)", f0(pl.DepthUm)+" / "+f0(pl.MarginUm)+map[bool]string{true: "  →  nach dem Entquellen " + f0(pl.FinalUm) + " µm", false: ""}[pl.Swollen])
		if !pl.Pr.EpiOn {
			kv("CXL: Bestrahlung am Endothel bei UV-Beginn / höchstens (mW/cm²)", f2(pl.B.EndoIrrad())+" / "+f2(pl.B.EndoIrradMax()))
			kv("CXL: UV-Dosis am Endothel / photodynamisch wirksam (J/cm²; im Tierversuch Schaden ab 0,65)", f2(pl.B.EndoDose())+" / "+f2(pl.B.EndoPDT()))
			kv("CXL: Bestrahlungsdauer für 70 µm Saum (min, Optik des Zwillings)", f1(pl.SafeMin)+" (eingestellt "+f1(pl.B.Minutes)+")")
			if pl.Sub400Min > 0 {
				kv("CXL: Dauer nach sub400-Nomogramm bei 3 mW/cm² (min, Hafezi 2021)", f1(pl.Sub400Min))
			}
			kv("CXL: längste Bestrahlung mit unter 1 % Zelltod an der dünnsten Stelle (min)", f1(pl.B.MaxMinutes()))
			kv(fmt.Sprintf("CXL: Protokoll in voller Länge hält %s %% Zelltod ein bis (µm Stroma)", fmtv(1)(pl.LossMax)),
				umOrLess(pl.SafeUm)+"  (bei doppelt/halb so widerstandsfähigem Endothel "+umOrLess(pl.SafeUmLo)+" / "+umOrLess(pl.SafeUmHi)+"; pauschale Regel 400)")
			kv(fmt.Sprintf("CXL: Höchstdauer an dieser Stelle für %s %% Zelltod (min / J/cm²)", fmtv(1)(pl.LossMax)),
				f1(pl.EndoMin)+" / "+f1(pl.EndoMin*pl.B.IrradMW*60/1000)+"  (eingestellt "+f1(pl.B.Minutes)+" min)")
			kv("CXL: vernetzte Tiefe bei dieser Höchstdauer (µm, nach dem Entquellen)", f0(pl.EndoDepthUm)+"  (volles Protokoll "+f0(pl.FinalUm)+")")
			res.CXLSVG = stack(res.CXLSVG, safeSVG(c.CXL, *pl))
			if c.CXL.EndoByReserve {
				rm := ReserveMinutes(post.m)
				kv(fmt.Sprintf("CXL: Höchstdauer nach Reserve (≥ %s Zellen/mm² in der Pupille, ≥ %s außerhalb) (min / J/cm²)", f0(c.CXL.EndoReservePupil), f0(c.CXL.EndoReserveOut)),
					f1(rm)+" / "+f1(rm*pl.B.IrradMW*60/1000)+"  (eingestellt "+f1(pl.B.Minutes)+" min)")
				if rm < pl.B.Minutes {
					res.Warnings = append(res.Warnings, fmt.Sprintf("Endothelreserve: Bei %.1f min Bestrahlung fällt die Zelldichte unter die Vorgabe (%.0f Zellen/mm² in der Pupille, %.0f außerhalb); eingehalten würde sie bis %.1f min.", pl.B.Minutes, c.CXL.EndoReservePupil, c.CXL.EndoReserveOut, rm))
				}
			}
			if em := RunCXLEndo(post.m); em != nil {
				res.CXLSVG = stack(res.CXLSVG, em.svg(post.m))
				res.Metrics = append(res.Metrics, em.metrics(c.CXL)...)
			}
		}
	}
	kv("Apexlage (µm, gegenüber Ausgangszustand)", map[bool]string{true: f1((a.T.ApexZ - b.T.ApexZ) * 1000), false: "0"}[P])
	if m.PTA > 0 || (P && post.m.PTA > 0) {
		kv("PTA (%)", f0(post.m.PTA*100))
	}
	kv("Wahrer Augeninnendruck (mmHg)", f1(c.Eye.IOPMmHg))
	if pre.gat != nil {
		kv("Goldmann-Applanation (mmHg)", pair(pre.gat.IOP, a.gat.IOP, f1, P, ""))
		kv("  Plattenkraft (mN) / Druckanstieg beim Messen (mmHg)", f2(a.gat.ForceMN)+" / "+f2(a.gat.IOPRise))
		if cc := GATCompliance(pre.m); cc > 0 {
			res.Notes = append(res.Notes, fmt.Sprintf("Goldmann bei Ödem: Gewebe unter der Platte gibt in der Dicke nach (Nachgiebigkeit %.1f µm/kPa, Modellannahme) – Unterschätzung wächst mit dem Druck.", cc))
		}
	}
	if pre.cv != nil {
		cvP, cvA := pre.cv, a.cv
		kv("Corvis IOPnct (mmHg)", pair(cvP.IOPnct, cvA.IOPnct, f1, P, ""))
		kv("Corvis bIOP (mmHg)", pair(cvP.BIOP, cvA.BIOP, f1, P, ""))
		kv("Corvis IOP korrigiert nach Joda 2016 (mmHg)", pair(cvP.IOPJoda, cvA.IOPJoda, f1, P, ""))
		kv("Corvis A1-Zeit (ms)", pair(cvP.A1T, cvA.A1T, f2, P, ""))
		kv("Corvis A1-Länge (mm)", pair(cvP.A1L, cvA.A1L, f2, P, ""))
		kv("Corvis A1-Geschwindigkeit (m/s)", pair(cvP.A1V, cvA.A1V, f3, P, ""))
		kv("Corvis HC-Zeit (ms)", pair(cvP.HCT, cvA.HCT, f2, P, ""))
		kv("Corvis Deformationsamplitude max (mm)", pair(cvP.DAmax, cvA.DAmax, f3, P, ""))
		kv("Corvis Augenbewegung max (mm)", pair(cvP.EyeMax, cvA.EyeMax, f3, P, ""))
		kv("Corvis Peak Distance (mm)", pair(cvP.PD, cvA.PD, f2, P, ""))
		kv("Corvis HC-Radius (mm)", pair(cvP.HCR, cvA.HCR, f2, P, ""))
		kv("Corvis A2-Zeit (ms)", pair(cvP.A2T, cvA.A2T, f2, P, ""))
		kv("Corvis A2-Geschwindigkeit (m/s)", pair(cvP.A2V, cvA.A2V, f3, P, ""))
		kv("Corvis DA-Verhältnis 2 mm", pair(cvP.DARatio2, cvA.DARatio2, f2, P, ""))
		kv("Corvis integrierter inverser Radius (1/mm·ms)", pair(cvP.IIR, cvA.IIR, f2, P, ""))
		kv("Corvis SP-A1 (mmHg/mm)", pair(cvP.SPA1, cvA.SPA1, f1, P, ""))
		lastDef := func(r *CorvisResult) float64 {
			if len(r.Def) == 0 {
				return math.NaN()
			}
			return r.Def[len(r.Def)-1]
		}
		kv("Corvis Restdeformation bei 32 ms (mm)", pair(lastDef(cvP), lastDef(cvA), f3, P, ""))
		if c.Measure.ViscFracPct > 0 {
			res.Notes = append(res.Notes, fmt.Sprintf("Corvis viskoelastisch: Anteil %.0f %% an der Sofortsteifigkeit, Relaxationszeit %.0f ms (Kling 2014); ohne Viskosität 0 %% eintragen.", c.Measure.ViscFracPct, c.Measure.ViscTauMs))
		}
		if !cvP.Ok || (P && !cvA.Ok) {
			res.Warnings = append(res.Warnings, "Corvis-Simulation nicht vollständig konvergiert – Kennwerte unsicher.")
		}
	}
	if c.Measure.NI {
		kv(fmt.Sprintf("Nanoindentation E_HZ bei %s mmHg RCP (kPa)", f0(a.nic.RCP)), pair(pre.nic.EHZ, a.nic.EHZ, f1, P, ""))
		kv("Nanoindentation Kriechen C_IT (%)", pair(pre.nic.CIT, a.nic.CIT, f2, P, ""))
		kv("  Membrankraft am Messort (N/m)", pair(pre.nic.TensionNmm*1000, a.nic.TensionNmm*1000, f2, P, ""))
	}
	if P && len(post.m.Md.Springs) > 0 {
		ts := post.m.Md.SpringTension(post.m.X)
		s := 0.0
		for _, v := range ts {
			s += v
		}
		kv("Nahtspannung im Mittel (mN)", f1(s/float64(len(ts))*1000))
	}
	if pre.cv != nil {
		res.CorvisSVG = corvisSVG(pre.cv, map[bool]*CorvisResult{true: post.cvOrNil(), false: nil}[P])
	}
	if pre.gat != nil || pre.cv != nil {
		res.TonometrySVG = tonometrySVG(c.Eye.IOPMmHg, pre, map[bool]*state{true: post, false: nil}[P])
	}
	if c.Measure.NI {
		res.NISVG = niSVG(pre, map[bool]*state{true: post, false: nil}[P])
	}

	// Organkultur
	if c.Culture.Enable {
		cu, err := RunCulture(cfg)
		if err != nil {
			return nil, err
		}
		res.CultureSVG = cultureSVG(c.Culture, cu)
		res.Metrics = append(res.Metrics, cu.metrics(c.Culture)...)
		if c.Culture.Cells {
			ce := RunCells(c.Culture)
			res.CultureSVG = stack(append([]string{res.CultureSVG}, ce.charts()...)...)
			res.Metrics = append(res.Metrics, ce.metrics(c.Culture)...)
			res.Notes = append(res.Notes, "Endothel auf Zellebene: Zellen wandern zum Schwerpunkt ihres Voronoi-Gebiets; Geschwindigkeit an Wunden in Organkultur (Bhogal 2016), Zellform nach Brookes 2018, Zelltod an Falten 3,7-fach nach Albon 2000 (Standardwert). Sterberate nur der Größenordnung nach aus Zellzählungen, Faltenabstand angenommen.")
		}
		res.Notes = append(res.Notes, cu.Notes...)
		res.Warnings = append(res.Warnings, cu.Warnings...)
	}

	// Verlauf
	if c.Progression.Enable {
		yrs := c.Progression.Years
		if yrs <= 0 {
			yrs = 5
		}
		res.ProgressSVG = progressSVG(nat, with)
		last := nat[len(nat)-1]
		kv(fmt.Sprintf("Verlauf ohne Eingriff nach %s J.: Kmax / dünnste Stelle", f0(yrs)), f2(last.Kmax)+" dpt / "+f0(last.Thinnest)+" µm")
		if with != nil {
			lw := with[len(with)-1]
			kv(fmt.Sprintf("Verlauf mit Eingriff nach %s J.: Kmax / dünnste Stelle", f0(yrs)), f2(lw.Kmax)+" dpt / "+f0(lw.Thinnest)+" µm")
		}
		res.Notes = append(res.Notes, fmt.Sprintf("Verlauf: dehnungsgesteuerte Schwächung (Toleranz %.0f %% über dem gesunden Gegenstück, Rate %.2f/Jahr, Modellannahme)", ProgTol*100, ProgRate))
	}
	res.Notes = append(res.Notes, fmt.Sprintf("Gitter %d Ringe × %d Meridiane, %d Knoten; Material μ = %.3f MPa, k1 = %.2f MPa, k2 = %.0f (kalibriert)",
		c.Numerics.Rings, c.Numerics.Meridians, m.Mesh.N, cornea.Mu0, cornea.K10, cornea.K20))
	res.ElapsedMs = time.Since(t0).Milliseconds()
	return res, nil
}

func (s *state) cvOrNil() *CorvisResult {
	if s == nil {
		return nil
	}
	return s.cv
}

var _ = fem.Vec{}
var _ = math.Pi

// smoothNodes glättet Knotenwerte (Mittel mit den Nachbarn) für die Kartendarstellung –
// die Kennzahlen werden aus den ungeglätteten Werten berechnet.
func smoothNodes(m *cornea.Model, v []float64, passes int) []float64 {
	N := m.Mesh.N
	nb := make([][]int, N)
	for _, tr := range m.Mesh.Tris {
		for a := 0; a < 3; a++ {
			for b := 0; b < 3; b++ {
				if a != b {
					nb[tr[a]] = append(nb[tr[a]], tr[b])
				}
			}
		}
	}
	cur := append([]float64(nil), v...)
	for p := 0; p < passes; p++ {
		nx := make([]float64, N)
		for i := 0; i < N; i++ {
			s := 2 * cur[i]
			w := 2.0
			for _, j := range nb[i] {
				s += cur[j]
				w++
			}
			nx[i] = s / w
		}
		cur = nx
	}
	return cur
}

// endoBeamAt: Bestrahlung am Endothel über einem Stroma der Dicke st (µm) am Ort (x, y). Die Quellung ist überall
// anteilig gleich und fällt auf die örtliche Dicke zurück; außerhalb der Behandlungszone trifft kein UV.
func endoBeamAt(m *cornea.Model, x, y, st float64) (cornea.Beam, bool) {
	pl := m.Plan
	if pl == nil {
		return cornea.Beam{}, false
	}
	x0, y0 := m.CXLCenter()
	if math.Hypot(x-x0, y-y0) > m.Cfg.CXL.ZoneMm/2 {
		return cornea.Beam{}, false
	}
	b := pl.B
	b.StromaUm, b.FloorUm = st*pl.UVStartUm/math.Max(pl.StromaUm, 1), 0
	if pl.Swollen {
		b.FloorUm = st * pl.FloorUm / math.Max(pl.StromaUm, 1)
	}
	b.Ribo = cornea.SwellRibo(st*pl.FloorUm/math.Max(pl.StromaUm, 1), b.StromaUm, m.Cfg.CXL.SwellRibo)
	return b, true
}

func endoBeam(m *cornea.Model, t int) (cornea.Beam, bool) {
	cx, cy := m.Centroid(t)
	return endoBeamAt(m, cx, cy, m.StromaElemUm(t))
}

// cxlPlan: der CXL-Plan des gerechneten Zustands.
func (s *state) cxlPlan() *cornea.Plan {
	if s == nil || s.m == nil {
		return nil
	}
	return s.m.Plan
}

// umOrLess: Stromadicke als Text; am unteren Rand des gerechneten Bereichs „unter 125“.
func umOrLess(v float64) string {
	if v < 125 {
		return "unter 125"
	}
	return f0(v)
}
