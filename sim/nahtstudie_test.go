// Copyright © 2026 Prof. Dr. Daniel Böhringer, Klinik für Augenheilkunde, Universitätsklinikum Freiburg.
// Alle Rechte vorbehalten. Nur für Forschung sowie Aus- und Weiterbildung, kein Medizinprodukt.

package sim

import (
	"fmt"
	"math"
	"os"
	"sync"
	"testing"

	"hornhautzwilling/cornea"
)

// Nahtstudie: Wirkung des Nahtmusters (Stichlänge, Stichtiefe, Nahtart) je Transplantatdurchmesser und
// Empfindlichkeit gegen kleine Asymmetrien (Monte-Carlo). Nur mit HHZ_NAHTSTUDIE=<Ausgabedatei.csv>.
func TestNahtstudie(t *testing.T) {
	out := os.Getenv("HHZ_NAHTSTUDIE")
	if out == "" {
		t.Skip("nur mit HHZ_NAHTSTUDIE=datei.csv")
	}
	jv := func(T *Topo) (float64, float64) {
		ax := T.Axis * math.Pi / 180
		return T.Cyl * math.Cos(2*ax), T.Cyl * math.Sin(2*ax)
	}
	type job struct {
		d          float64
		kind       string
		lenMm, dep float64
		asym       string
		seed       int
	}
	var jobs []job
	asyms := []string{"keine", "Lage", "Länge", "Tiefe", "Spannung", "alle"}
	for _, d := range []float64{6.5, 7.5, 8.5} {
		for _, L := range []float64{0.5, 1.0, 1.5} {
			for _, dep := range []float64{50, 70, 90} {
				jobs = append(jobs, job{d, "double", L, dep, "keine", 0})
				for s := 1; s <= 10; s++ {
					jobs = append(jobs, job{d, "double", L, dep, "alle", s})
				}
			}
		}
		for _, kind := range []string{"double", "running", "interrupted"} {
			jobs = append(jobs, job{d, kind, 1.0, 70, "keine", 0})
			for _, a := range asyms[1:5] {
				if a == "Spannung" && kind != "interrupted" {
					continue
				}
				for s := 1; s <= 10; s++ {
					jobs = append(jobs, job{d, kind, 1.0, 70, a, s})
				}
			}
		}
	}
	base := map[float64]*cornea.Model{}
	for _, d := range []float64{6.5, 7.5, 8.5} {
		c := cornea.Default()
		c.Graft.Enable, c.Graft.HostKC, c.Graft.DiamMm = true, false, d
		c.Eye.CylD = 0
		c.Numerics.Meridians = 48
		m, err := cornea.Build(c)
		if err != nil {
			t.Fatal(err)
		}
		base[d] = m
	}
	type res struct {
		j                     job
		dK, j0, j1, irr, apex float64
		err                   string
	}
	rs := make([]res, len(jobs))
	ch := make(chan int)
	var wg sync.WaitGroup
	for w := 0; w < 2; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range ch {
				j := jobs[i]
				m := base[j.d]
				A := Topography(m, m.X)
				mp := m.Clone()
				su := &mp.Cfg.Graft.Suture
				su.Kind, su.DonorMm, su.HostMm, su.DepthPct = j.kind, j.lenMm, j.lenMm, j.dep
				if j.kind == "interrupted" {
					su.Bites = 16
				}
				su.Seed = float64(j.seed)
				switch j.asym {
				case "Lage":
					su.SDPosDeg = 2
				case "Länge":
					su.SDLenMm = 0.1
				case "Tiefe":
					su.SDDepthPct = 10
				case "Spannung":
					su.SDTension = 20
				case "alle":
					su.SDPosDeg, su.SDLenMm, su.SDDepthPct = 2, 0.1, 10
				}
				r := res{j: j}
				if err := mp.ApplyInterventions(); err != nil {
					r.err = err.Error()
				} else {
					B := Topography(mp, mp.X)
					r.dK = (B.Ks + B.Kf - A.Ks - A.Kf) / 2
					r.j0, r.j1 = jv(B)
					r.irr = IrregRMS(B, 1.5)
					r.apex = (B.ApexZ - A.ApexZ) * 1000
				}
				rs[i] = r
			}
		}()
	}
	for i := range jobs {
		ch <- i
	}
	close(ch)
	wg.Wait()
	f, err := os.Create(out)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	fmt.Fprintln(f, "diam_mm,kind,bite_mm,depth_pct,asym,seed,dSimK,J0,J45,irr3,apex_um,error")
	for _, r := range rs {
		fmt.Fprintf(f, "%.1f,%s,%.1f,%.0f,%s,%d,%.4f,%.4f,%.4f,%.4f,%.2f,%q\n", r.j.d, r.j.kind, r.j.lenMm, r.j.dep, r.j.asym, r.j.seed, r.dK, r.j0, r.j1, r.irr, r.apex, r.err)
	}
}
