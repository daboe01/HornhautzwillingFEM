// Stapellauf: liest viele Pentacam-Ausdrucke und rechnet zu jedem Auge die Zwillingskonfiguration und die individuelle
// Crosslinking-Grenze. Läuft vollständig auf dem eigenen Rechner.
//
// Copyright © 2026 Prof. Dr. Daniel Böhringer, Klinik für Augenheilkunde, Universitätsklinikum Freiburg.
// Alle Rechte vorbehalten. Nur für Forschung sowie Aus- und Weiterbildung, kein Medizinprodukt.
package main

import (
	"bufio"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/csv"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"image/png"
	"io"
	"log"
	"math"
	mrand "math/rand"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"hornhautzwilling/cornea"
	"hornhautzwilling/penta"
	"hornhautzwilling/pentacam"
	"hornhautzwilling/sim"
)

const minCell = 5 // kleinere Fallzahlen erscheinen nicht in der Zusammenfassung

type quellen map[string]string

func (q quellen) String() string { return "" }
func (q quellen) Set(s string) error {
	n, u, ok := strings.Cut(s, "=")
	if !ok || !strings.HasPrefix(u, "http") {
		return errors.New("erwartet NAME=http://…/")
	}
	q[n] = u
	return nil
}

type datei struct {
	quelle, name string
	tage         float64
}

type auftrag struct {
	id, seite string
	dateien   []datei
}

// zeile: Ergebnis eines Auges in der Reihenfolge der Spalten
type zeile map[string]string

var spalten = []string{"id", "status", "auge", "abstand_tage", "duennste_um", "duennste_quelle", "duennste_x_mm", "duennste_y_mm", "scheitel_um",
	"stroma_abrasio_um", "stroma_uv_um", "zelltod_pct", "grenze_ausdruck_um", "max_min", "protokoll_min", "tiefe_um",
	"regel_vor_riboflavin", "regel_bei_uv", "individuell", "geometrie", "k_mittel_dpt", "zylinder_dpt", "steile_achse_grad", "q", "kmax_dpt",
	"konus_modell", "konus_x_mm", "konus_y_mm", "konus_um", "rest_vorn_um", "rest_dicke_um", "pruefsumme", "hinweise"}

var client = &http.Client{Timeout: 2 * time.Minute, Transport: &http.Transport{Proxy: nil}} // Patientendaten nie über einen Proxy

var errArchiv = errors.New("Archiv nicht erreichbar")

func main() {
	log.SetFlags(0)
	o := pentacam.DefaultOptions()
	q := quellen{}
	ordner := flag.String("ordner", "", "Ordner mit Ausdrucken (PNG, JPEG, PDF), auch mit Unterordnern")
	liste := flag.String("liste", "", "statt des Ordners: CSV mit den Spalten id, datei (Pfad oder Adresse), wahlweise quelle, abstand_tage, auge")
	seiten := flag.String("seiten", "", "CSV mit den Spalten id und auge (R/L), wenn die Liste keine Seite enthält")
	flag.Var(q, "quelle", "Grundadresse zur Spalte quelle, z. B. Archiv=http://rechner/pfad/ (mehrfach möglich)")
	aus := flag.String("aus", "", "Ausgabeordner (nicht in einem Git-Repository)")
	n := flag.Int("max", 0, "nur so viele Augen (Probelauf)")
	j := flag.Int("j", max(1, runtime.NumCPU()-1), "gleichzeitige Rechnungen")
	fem := flag.Bool("fem", false, "zu jedem Auge auch die FEM-Simulation des Crosslinkings rechnen (langsam)")
	demo := flag.Int("demo", 0, "so viele künstliche Ausdrucke in den Ausgabeordner zeichnen und beenden")
	tiefe := flag.Float64("tiefe", 200, "Mindesttiefe der Vernetzung (µm), damit eine verkürzte Bestrahlung zählt")
	flag.Float64Var(&o.EpiUm, "epithel", o.EpiUm, "Epitheldicke (µm)")
	flag.Float64Var(&o.SoakUm, "entquellung", o.SoakUm, "Dickenabnahme vom Abrasio bis zum UV-Beginn (µm)")
	flag.Float64Var(&o.RuleUm, "regel", o.RuleUm, "pauschale Regel (µm Stroma)")
	flag.Float64Var(&o.LossMaxPct, "zelltod", o.LossMaxPct, "hinnehmbarer Zelltod an der dünnsten Stelle (%)")
	flag.Float64Var(&o.ToleranceX, "toleranz", o.ToleranceX, "Faktor auf die Schadensschwelle")
	flag.StringVar(&o.Protocol, "protokoll", o.Protocol, "Crosslinking-Protokoll")
	flag.Parse()
	log.Print("Hornhautzwilling, Pentacam-Stapellauf – © 2026 Prof. Dr. Daniel Böhringer, Klinik für Augenheilkunde, Universitätsklinikum Freiburg.\nNur für Forschung sowie Aus- und Weiterbildung – kein Medizinprodukt, nicht zur Berechnung von Behandlungen.\n")
	if err := o.Check(); err != nil {
		log.Fatal("Einstellung ", err)
	}
	if *aus == "" || (*demo == 0 && (*ordner == "") == (*liste == "")) || flag.NArg() > 0 {
		log.Fatal("Aufruf: pentacam -ordner AUSDRUCKE -aus ERGEBNIS   oder   pentacam -liste LISTE.csv -aus ERGEBNIS   (Hilfe: -h)")
	}
	if err := prüfeZiel(*aus); err != nil {
		log.Fatal(err)
	}
	if err := os.MkdirAll(*aus, 0o700); err != nil {
		log.Fatal("Ausgabeordner lässt sich nicht anlegen")
	}
	if *demo > 0 {
		zeichne(*aus, *demo)
		return
	}
	set, _ := json.Marshal(map[string]interface{}{"optionen": o, "liste": *liste != "", "fem": *fem})
	sp := filepath.Join(*aus, "einstellungen.json")
	if alt, err := os.ReadFile(sp); err == nil && string(alt) != string(set) {
		log.Fatal("Im Ausgabeordner liegt ein Lauf mit anderen Einstellungen. Bitte einen neuen Ordner angeben.")
	}
	schreib(sp, string(set))

	var A []auftrag
	var err error
	if *ordner != "" {
		A, err = ausOrdner(*ordner, *aus)
	} else {
		A, err = ausListe(*liste, *seiten, q)
	}
	if err != nil {
		log.Fatal(err)
	}
	fp := filepath.Join(*aus, "augen_LOKAL.csv")
	fertig, err := lies(fp)
	if err != nil && !os.IsNotExist(err) {
		log.Fatal("augen_LOKAL.csv im Ausgabeordner ist beschädigt")
	}
	var alt []zeile
	da := map[string]bool{}
	for _, z := range fertig {
		if z["status"] != errArchiv.Error() { // Archivfehler werden wiederholt
			alt = append(alt, z)
			da[strings.SplitN(z["id"], "/", 2)[0]] = true
		}
	}
	if err := schreibAlle(fp, alt); err != nil {
		log.Fatal("Ausgabe nicht beschreibbar")
	}
	var offen []auftrag
	for _, a := range A {
		if !da[a.id] {
			offen = append(offen, a)
		}
	}
	mrand.Shuffle(len(offen), func(i, k int) { offen[i], offen[k] = offen[k], offen[i] })
	if *n > 0 && len(offen) > *n {
		offen = offen[:*n]
	}
	log.Printf("%s Aufträge, davon offen %s; %d gleichzeitig", maske(len(A)), maske(len(offen)), *j)
	if !penta.SideReadable() {
		log.Print("Tesseract fehlt: Die Seite (OD/OS) wird nicht gelesen (macOS: brew install tesseract).")
	}
	ohneListe := *ordner != ""
	lauf(offen, alt, ohneListe, *aus, fp, q, o, *j, *fem)
	Z, err := lies(fp)
	if err != nil {
		log.Fatal("Ergebnis nicht lesbar")
	}
	t := zusammenfassung(Z, o, *tiefe, ohneListe)
	schreib(filepath.Join(*aus, "zusammenfassung.txt"), t)
	prüfseite(*aus)
	fmt.Print("\n" + t)
	log.Printf("\nBitte zuerst pruefen_LOKAL.html ansehen: Original und Rückrechnung müssen gleich aussehen.\nWeitergeben: nur zusammenfassung.txt. Alles mit _LOKAL bleibt im Haus.")
}

// prüfeZiel: Ergebnisse gehören in kein Git-Repository.
func prüfeZiel(p string) error {
	a, err := filepath.Abs(p)
	if err != nil {
		return err
	}
	if r, err := filepath.EvalSymlinks(a); err == nil {
		a = r
	}
	for d := a; ; d = filepath.Dir(d) {
		if _, err := os.Stat(filepath.Join(d, ".git")); err == nil {
			return errors.New("Der Ausgabeordner liegt in einem Git-Repository. Bitte einen Ordner außerhalb wählen, damit keine Patientendaten veröffentlicht werden.")
		}
		if d == filepath.Dir(d) {
			return nil
		}
	}
}

// ausOrdner: jede Datei ein Auftrag mit Zufallsnummer; die Zuordnung bleibt für einen Neustart erhalten.
func ausOrdner(ordner, aus string) ([]auftrag, error) {
	zp := filepath.Join(aus, "zuordnung_LOKAL.csv")
	nr, used := map[string]string{}, map[string]bool{}
	if Z, err := lies(zp); err == nil {
		for _, z := range Z {
			nr[z["datei"]], used[z["id"]] = z["id"], true
		}
	}
	var A []auftrag
	err := filepath.WalkDir(ordner, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || strings.HasPrefix(d.Name(), ".") {
			return nil
		}
		switch strings.ToLower(filepath.Ext(p)) {
		case ".png", ".jpg", ".jpeg", ".pdf":
		default:
			return nil
		}
		p, _ = filepath.Abs(p)
		if nr[p] == "" {
			for nr[p] == "" || used[nr[p]] {
				b := make([]byte, 5)
				rand.Read(b)
				nr[p] = fmt.Sprintf("A%x", b)
			}
			used[nr[p]] = true
		}
		A = append(A, auftrag{id: nr[p], dateien: []datei{{name: p}}})
		return nil
	})
	if err != nil || len(A) == 0 {
		return nil, errors.New("Im Ordner liegen keine PNG-, JPEG- oder PDF-Dateien.")
	}
	var P []string
	for p := range nr {
		P = append(P, p)
	}
	sort.Slice(P, func(i, k int) bool { return nr[P[i]] < nr[P[k]] })
	return A, schreibCSV(zp, []string{"id", "datei"}, len(P), func(i int) []string { return []string{nr[P[i]], P[i]} })
}

// ausListe: mehrere Dateien je id sind Kandidaten für dasselbe Auge, die mit dem kleinsten Abstand zum Stichtag zuerst.
func ausListe(p, seiten string, q quellen) ([]auftrag, error) {
	Z, err := lies(p)
	if err != nil || len(Z) == 0 || Z[0]["id"] == "" || Z[0]["datei"] == "" {
		return nil, errors.New("Die Liste ist leer oder hat nicht die Spalten id und datei.")
	}
	s := map[string]string{}
	if seiten != "" {
		S, err := lies(seiten)
		if err != nil {
			return nil, errors.New("Die Seitenliste ist nicht lesbar.")
		}
		for _, z := range S {
			s[z["id"]] = z["auge"]
		}
	}
	var A []auftrag
	idx := map[string]int{}
	for i, z := range Z {
		if z["id"] == "" || z["datei"] == "" {
			continue
		}
		if strings.Contains(z["id"], "/") {
			return nil, fmt.Errorf("Zeile %d der Liste: die id darf keinen Schrägstrich enthalten", i+2)
		}
		if z["quelle"] != "" && q[z["quelle"]] == "" {
			return nil, fmt.Errorf("Zur Quelle in Zeile %d der Liste fehlt die Adresse (-quelle NAME=http://…/).", i+2)
		}
		k, ok := idx[z["id"]]
		if !ok {
			k = len(A)
			idx[z["id"]] = k
			a := strings.ToUpper(strings.TrimSpace(z["auge"]))
			if a == "" {
				a = strings.ToUpper(strings.TrimSpace(s[z["id"]]))
			}
			if a != "" && a != "R" && a != "L" {
				return nil, fmt.Errorf("Zeile %d der Liste: auge muss R oder L sein", i+2)
			}
			if a != "" && !penta.SideReadable() {
				return nil, errors.New("Für die Prüfung der Seite wird Tesseract gebraucht (macOS: brew install tesseract).")
			}
			A = append(A, auftrag{id: z["id"], seite: a})
		}
		t, _ := strconv.ParseFloat(strings.Replace(z["abstand_tage"], ",", ".", 1), 64)
		A[k].dateien = append(A[k].dateien, datei{z["quelle"], z["datei"], t})
	}
	for _, a := range A {
		sort.SliceStable(a.dateien, func(i, k int) bool { return math.Abs(a.dateien[i].tage) < math.Abs(a.dateien[k].tage) })
	}
	return A, nil
}

// hole lädt eine Datei in den Arbeitsspeicher. Fehlermeldungen nennen nie Pfad oder Adresse.
func hole(d datei, q quellen) ([]byte, error) {
	u := d.name
	if d.quelle != "" {
		t := strings.Split(d.name, "/")
		for i := range t {
			t[i] = url.PathEscape(t[i])
		}
		u = q[d.quelle] + strings.Join(t, "/")
	}
	const lim = 80 << 20
	if !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
		f, err := os.Open(u)
		if err != nil {
			return nil, errors.New("Datei nicht lesbar")
		}
		defer f.Close()
		return io.ReadAll(io.LimitReader(f, lim))
	}
	for v := 1; ; v++ {
		r, err := client.Get(u)
		if err == nil {
			b, e := io.ReadAll(io.LimitReader(r.Body, lim))
			r.Body.Close()
			switch {
			case r.StatusCode == http.StatusNotFound:
				return nil, errors.New("Datei nicht im Archiv")
			case r.StatusCode == http.StatusOK && e == nil:
				return b, nil
			}
		}
		if v == 3 {
			return nil, errArchiv
		}
		time.Sleep(time.Duration(v) * time.Second)
	}
}

// werte ein Auge aus; der Ordnerlauf liefert je Seite der Datei eine Zeile, der Listenlauf genau eine.
func werte(a auftrag, q quellen, o pentacam.Options, doppelt func(string) bool) ([]*pentacam.Befund, []zeile) {
	grund, archiv := "keine Datei", false
	for i, d := range a.dateien {
		if i >= 20 {
			break
		}
		b, err := hole(d, q)
		if err != nil {
			archiv = archiv || err == errArchiv
			grund = err.Error()
			continue
		}
		sum := ""
		if doppelt != nil {
			if sum = fmt.Sprintf("%x", sha256.Sum256(b))[:20]; doppelt(sum) {
				return nil, []zeile{{"id": a.id, "status": "doppelte Datei"}}
			}
		}
		B, err := pentacam.AnalyzeFile(b, o)
		if err != nil {
			if grund = err.Error(); errors.Is(err, penta.ErrLayout) {
				grund = "anderer Ausdruck"
			}
			continue
		}
		var gut []*pentacam.Befund
		var Z []zeile
		for _, f := range B {
			switch {
			case !f.OK:
				grund = f.Reason
			case a.seite != "" && f.Eye == "":
				grund = "Seite nicht lesbar"
			case a.seite != "" && f.Eye != a.seite:
				grund = "nur Partnerauge"
			default:
				z := fülle(f)
				if z["id"] = a.id; len(gut) > 0 {
					z["id"] += fmt.Sprintf("/%d", len(gut)+1)
				}
				if len(a.dateien) > 1 || d.tage != 0 {
					z["abstand_tage"] = zahl(d.tage, 0)
				}
				z["pruefsumme"] = sum
				gut, Z = append(gut, f), append(Z, z)
			}
			if a.seite != "" && len(gut) == 1 {
				break
			}
		}
		if len(gut) > 0 {
			return gut, Z
		}
	}
	if archiv {
		grund = errArchiv.Error()
	}
	return nil, []zeile{{"id": a.id, "status": grund}}
}

func zahl(v float64, d int) string {
	return strings.Replace(strconv.FormatFloat(v, 'f', d, 64), ".", ",", 1)
}

func ja(b bool) string {
	if b {
		return "1"
	}
	return "0"
}

func fülle(f *pentacam.Befund) zeile {
	c := f.CXL
	z := zeile{"status": "ok", "auge": f.Eye, "duennste_um": zahl(f.ThinnestUm, 0), "duennste_quelle": f.ThinnestSrc, "duennste_x_mm": zahl(f.ThinX, 2), "duennste_y_mm": zahl(f.ThinY, 2),
		"scheitel_um": zahl(f.ApexUm, 0), "stroma_abrasio_um": zahl(c.StromaUm, 0), "stroma_uv_um": zahl(c.StromaUVUm, 0), "zelltod_pct": zahl(c.LossPct, 3), "grenze_ausdruck_um": zahl(c.LimitPrintUm, 0),
		"max_min": zahl(c.MaxMin, 1), "protokoll_min": zahl(c.FullMin, 1), "tiefe_um": zahl(c.DepthUm, 0), "regel_vor_riboflavin": ja(c.RuleBefore), "regel_bei_uv": ja(c.RuleAtUV), "individuell": ja(c.Individual),
		"geometrie": ja(f.Geometry), "hinweise": strings.Join(append([]string{}, f.Warnings...), " | ")}
	if !f.Geometry && f.Reason != "" {
		z["hinweise"] = strings.TrimPrefix(z["hinweise"]+" | "+f.Reason, " | ")
	}
	if f.Geometry {
		e, k := f.Config.Eye, f.Config.Keratoconus
		z["k_mittel_dpt"], z["zylinder_dpt"], z["steile_achse_grad"], z["q"], z["kmax_dpt"] = zahl(e.KMeanD, 2), zahl(e.CylD, 2), zahl(e.CylAxisDeg, 0), zahl(e.Q, 2), zahl(f.Fit.KmaxD, 1)
		z["konus_modell"], z["rest_vorn_um"], z["rest_dicke_um"] = ja(f.Fit.Cone), zahl(f.Fit.RestUm, 1), zahl(f.Fit.RestDicke, 1)
		if f.Fit.Cone {
			z["konus_x_mm"], z["konus_y_mm"], z["konus_um"] = zahl(k.XMm, 2), zahl(k.YMm, 2), zahl(f.Fit.ConeUm, 1)
		}
	}
	return z
}

func lauf(A []auftrag, alt []zeile, ordner bool, aus, fp string, q quellen, o pentacam.Options, j int, fem bool) {
	f, err := os.OpenFile(fp, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		log.Fatal("Ausgabe nicht beschreibbar")
	}
	defer f.Close()
	kf, err := os.OpenFile(filepath.Join(aus, "konfigurationen_LOKAL.jsonl"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		log.Fatal("Ausgabe nicht beschreibbar")
	}
	defer kf.Close()
	var mu sync.Mutex
	seen := map[string]bool{}
	for _, z := range alt {
		seen[z["pruefsumme"]] = true
	}
	doppelt := func(h string) bool { // nur im Ordnerlauf: dieselbe Datei unter zwei Namen
		mu.Lock()
		defer mu.Unlock()
		d := seen[h]
		seen[h] = true
		return d
	}
	bilder, _ := filepath.Glob(filepath.Join(aus, "pruefbilder_LOKAL", "*_dicke.png"))
	nb, folge, done, t0 := len(bilder), 0, 0, time.Now()
	ch := make(chan auftrag)
	var wg sync.WaitGroup
	for i := 0; i < max(1, j); i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for a := range ch {
				d := doppelt
				if !ordner {
					d = nil
				}
				B, Z := werte(a, q, o, d)
				var F [][]string
				if fem {
					for i, b := range B {
						F = append(F, rechne(Z[i], b)...)
					}
				}
				mu.Lock()
				if Z[0]["status"] == errArchiv.Error() {
					if folge++; folge >= 5 {
						log.Fatal("Archiv nicht erreichbar. Bitte im Kliniknetz neu starten; Fertiges bleibt erhalten.")
					}
				} else {
					folge = 0
				}
				for i, b := range B {
					if b.Config != nil {
						c, _ := json.Marshal(map[string]interface{}{"id": Z[i]["id"], "config": b.Config})
						fmt.Fprintf(kf, "%s\n", c)
					}
					if nb < 40 {
						nb++
						prüfbild(aus, Z[i]["id"], b)
					}
				}
				if len(F) > 0 {
					femZeilen(aus, F)
				}
				w := csv.NewWriter(f)
				w.Comma = ';'
				for _, z := range Z {
					w.Write(reihe(z))
				}
				w.Flush()
				if w.Error() != nil {
					log.Fatal("Schreiben fehlgeschlagen (Platte voll?). Fertiges bleibt erhalten.")
				}
				if done++; done%10 == 0 || done == len(A) {
					log.Printf("  %d/%d, noch etwa %.0f min", done, len(A), time.Since(t0).Minutes()/float64(done)*float64(len(A)-done))
				}
				mu.Unlock()
			}
		}()
	}
	for _, a := range A {
		ch <- a
	}
	close(ch)
	wg.Wait()
}

// rechne: FEM-Simulation mit eingeschaltetem Crosslinking; Kennzahlen im Langformat.
func rechne(z zeile, b *pentacam.Befund) (F [][]string) {
	if b.Config == nil {
		return nil
	}
	c := *b.Config
	c.CXL.Enable = true
	c.CXL.CenterOnCone = c.Keratoconus.Enable
	c.Measure.GAT, c.Measure.Corvis, c.Measure.NI = false, false, false
	r, err := sim.Simulate(c)
	if err != nil {
		return [][]string{{z["id"], "Fehler", "Simulation nicht gelungen"}}
	}
	for _, m := range r.Metrics {
		F = append(F, []string{z["id"], m.Name, m.Value})
	}
	return
}

func femZeilen(aus string, F [][]string) {
	p := filepath.Join(aus, "fem_LOKAL.csv")
	_, err := os.Stat(p)
	f, e := os.OpenFile(p, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if e != nil {
		log.Fatal("Ausgabe nicht beschreibbar")
	}
	defer f.Close()
	w := csv.NewWriter(f)
	w.Comma = ';'
	if err != nil {
		w.Write([]string{"id", "kennzahl", "wert"})
	}
	w.WriteAll(F)
}

func reihe(z zeile) []string {
	r := make([]string, len(spalten))
	for i, s := range spalten {
		r[i] = z[s]
	}
	return r
}

func schreibAlle(p string, Z []zeile) error {
	return schreibCSV(p, spalten, len(Z), func(i int) []string { return reihe(Z[i]) })
}

func schreibCSV(p string, kopf []string, n int, f func(int) []string) error {
	t := p + ".neu"
	h, err := os.OpenFile(t, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	w := csv.NewWriter(h)
	w.Comma = ';'
	w.Write(kopf)
	for i := 0; i < n; i++ {
		w.Write(f(i))
	}
	w.Flush()
	if err := errors.Join(w.Error(), h.Close()); err != nil {
		return err
	}
	return os.Rename(t, p)
}

func schreib(p, t string) {
	if err := os.WriteFile(p, []byte(t), 0o600); err != nil {
		log.Fatal("Ausgabe nicht beschreibbar")
	}
}

// lies: CSV mit Kopfzeile, Trennzeichen Komma oder Semikolon
func lies(p string) ([]zeile, error) {
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b := bufio.NewReader(f)
	if v, _ := b.Peek(3); string(v) == "\ufeff" {
		b.Discard(3)
	}
	k, _ := b.Peek(b.Size())
	kopf, _, _ := strings.Cut(string(k), "\n")
	r := csv.NewReader(b)
	if r.FieldsPerRecord = -1; strings.Count(kopf, ";") > strings.Count(kopf, ",") {
		r.Comma = ';'
	}
	R, err := r.ReadAll()
	if err != nil || len(R) == 0 {
		return nil, errors.New("CSV nicht lesbar")
	}
	var Z []zeile
	for _, x := range R[1:] {
		z := zeile{}
		for i, v := range x {
			if i < len(R[0]) {
				z[strings.ToLower(strings.TrimSpace(R[0][i]))] = strings.TrimSpace(v)
			}
		}
		Z = append(Z, z)
	}
	return Z, nil
}

func maske(n int) string {
	if n > 0 && n < minCell {
		return "<5"
	}
	return strconv.Itoa(n)
}

// gruppe maskiert eine Aufteilung: Ist genau eine Zelle klein, wird auch die nächstkleinere verdeckt, sonst wäre sie errechenbar.
func gruppe(v []int) []string {
	o := make([]string, len(v))
	k, best := 0, -1
	for i, n := range v {
		if o[i] = maske(n); n > 0 && n < minCell {
			k++
		} else if n > 0 && (best < 0 || n < v[best]) {
			best = i
		}
	}
	if k == 1 && best >= 0 {
		o[best] = "verdeckt"
	}
	return o
}

func zusammenfassung(Z []zeile, o pentacam.Options, tiefe float64, ordner bool) string {
	var s strings.Builder
	p := func(f string, a ...interface{}) { fmt.Fprintf(&s, f+"\n", a...) }
	num := func(z zeile, k string) float64 {
		v, err := strconv.ParseFloat(strings.Replace(z[k], ",", ".", 1), 64)
		if err != nil {
			return math.NaN()
		}
		return v
	}
	st := map[string]int{}
	var G []zeile
	for _, z := range Z {
		g := z["status"]
		if i := strings.IndexAny(g, "0123456789("); i > 0 { // Zahlen aus der Begründung weglassen, damit gleiche Gründe zusammenfallen
			g = strings.TrimSpace(g[:i])
		}
		if st[g]++; z["status"] == "ok" {
			G = append(G, z)
		}
	}
	p("Pentacam-Stapellauf des Hornhautzwillings, %s", time.Now().Format("02.01.2006"))
	p("Nur Forschung, kein Medizinprodukt. Fallzahlen 1 bis 4 als <5.\n")
	p("Annahmen: Epithel %.0f µm, Entquellung bis UV-Beginn %.0f µm, Protokoll %s, hinnehmbarer Zelltod %.1f %%, Toleranzfaktor %.1f, Regel %.0f µm\n", o.EpiUm, o.SoakUm, o.Protocol, o.LossMaxPct, o.ToleranceX, o.RuleUm)
	var K []string
	for k := range st {
		K = append(K, k)
	}
	sort.Slice(K, func(i, j int) bool { return st[K[i]] > st[K[j]] || st[K[i]] == st[K[j]] && K[i] < K[j] })
	p("Lesen")
	for _, k := range K {
		p("  %8s  %s", maske(st[k]), k)
	}
	if len(G) < minCell {
		p("\nZu wenige lesbare Augen für eine Auswertung.")
		return s.String()
	}
	quart := func(k string, d int) string {
		var v []float64
		for _, z := range G {
			if x := num(z, k); !math.IsNaN(x) {
				v = append(v, x)
			}
		}
		if len(v) < minCell {
			return "zu wenige Werte"
		}
		sort.Float64s(v)
		q := func(f float64) string { return zahl(v[int(math.Round(f*float64(len(v)-1)))], d) }
		return fmt.Sprintf("Median %s (Quartile %s bis %s), n = %d", q(.5), q(.25), q(.75), len(v))
	}
	p("\nAugen")
	p("  dünnste Stelle mit Epithel (µm)        %s", quart("duennste_um", 0))
	p("  Kmax der angepassten Fläche (dpt)      %s", quart("kmax_dpt", 1))
	p("  Zelltod beim vollen Protokoll (%%)      %s", quart("zelltod_pct", 2))
	p("  individuelle Grenze im Ausdruck (µm)   %s", G[0]["grenze_ausdruck_um"])
	for _, w := range [][2]string{{"regel_vor_riboflavin", "Regel gemessen nach Abrasio, vor Riboflavin"}, {"regel_bei_uv", "Regel gemessen bei UV-Beginn"}} {
		c := []int{0, 0, 0, 0, 0}
		for _, z := range G {
			r, i := z[w[0]] == "1", z["individuell"] == "1"
			switch {
			case r && i:
				c[0]++
			case r:
				c[1]++
			case i:
				c[2]++
			case num(z, "tiefe_um") >= tiefe:
				c[3]++
			default:
				c[4]++
			}
		}
		g := gruppe(c)
		p("\n%s", w[1])
		p("  %8s  behandelbar nach Regel und individuell", g[0])
		p("  %8s  nur nach Regel (individuell über dem hinnehmbaren Zelltod)", g[1])
		p("  %8s  zusätzlich: Regel nicht erfüllt, volles Protokoll individuell vertretbar", g[2])
		p("  %8s  zusätzlich nur mit verkürzter Bestrahlung (vernetzte Tiefe noch mindestens %.0f µm)", g[3], tiefe)
		p("  %8s  auch dann nicht", g[4])
	}
	p("\nZur Deutung")
	p("  Gezählt werden Ausdrucke, nicht Patienten: %s", map[bool]string{true: "beide Augen und mehrere Termine einer Person zählen einzeln.", false: "je id ein Auge; beide Augen einer Person zählen einzeln."}[ordner])
	p("  Eine Aussage über zusätzliche Patienten setzt eine Kohorte mit Indikation zum Crosslinking voraus.")
	p("  „Vertretbar“ ist eine Modellrechnung; die Schadenskurve ist an 14 veröffentlichten Augen geeicht.")
	p("  Die Wirksamkeit bei verkürzter Bestrahlung ist nicht belegt; gerechnet ist nur die vernetzte Tiefe.")
	return s.String()
}

func prüfbild(aus, id string, b *pentacam.Befund) {
	d := filepath.Join(aus, "pruefbilder_LOKAL")
	os.MkdirAll(d, 0o700)
	for n, u := range map[string]string{"dicke": b.Maps.Thick.Preview, "vorn": b.Maps.Front.Preview} {
		if _, t, ok := strings.Cut(u, "base64,"); ok {
			if v, err := base64.StdEncoding.DecodeString(t); err == nil {
				os.WriteFile(filepath.Join(d, strings.ReplaceAll(filepath.Base(id), "/", "_")+"_"+n+".png"), v, 0o600)
			}
		}
	}
}

func prüfseite(aus string) {
	B, _ := filepath.Glob(filepath.Join(aus, "pruefbilder_LOKAL", "*_dicke.png"))
	var s strings.Builder
	s.WriteString(`<!doctype html><html lang="de"><meta charset="utf-8"><title>Karten prüfen</title><style>body{font:16px/1.5 system-ui,sans-serif;margin:20px}div{margin:0 0 18px}img{margin-right:24px}</style><h1>Karten prüfen</h1><p>Je Zeile: Dicke im Original und zurückgerechnet, Vorderfläche im Original und zurückgerechnet. Die Paare müssen bis auf die aufgedruckten Zahlen gleich aussehen.</p>`)
	for _, b := range B {
		n := url.PathEscape(strings.TrimSuffix(filepath.Base(b), "_dicke.png"))
		fmt.Fprintf(&s, "<div><img src=\"pruefbilder_LOKAL/%s_dicke.png\" alt=\"Dicke\"><img src=\"pruefbilder_LOKAL/%s_vorn.png\" alt=\"Vorderfläche\"></div>", n, n)
	}
	s.WriteString("</html>")
	schreib(filepath.Join(aus, "pruefen_LOKAL.html"), s.String())
}

// zeichne: künstliche Ausdrucke für einen Probelauf ohne Patientendaten
func zeichne(aus string, n int) {
	r := mrand.New(mrand.NewSource(1))
	for i := 0; i < n; i++ {
		c := cornea.Default()
		c.Eye.KMeanD, c.Eye.CylD, c.Eye.CylAxisDeg, c.Eye.CCTUm = 43+2*r.Float64(), 2*r.Float64(), 180*r.Float64(), 500+60*r.Float64()
		if k := &c.Keratoconus; i%4 > 0 {
			k.Enable, k.KmaxD, k.ThinnestUm, k.XMm, k.YMm = true, 48+10*r.Float64(), 390+100*r.Float64(), 1.2*r.Float64()-.6, -1.2*r.Float64()
		}
		f, err := os.Create(filepath.Join(aus, fmt.Sprintf("kuenstlich_%03d.png", i+1)))
		if err != nil {
			log.Fatal("Ausgabe nicht beschreibbar")
		}
		png.Encode(f, pentacam.Demo(c, 1))
		f.Close()
	}
	log.Printf("%d künstliche Ausdrucke gezeichnet.", n)
}
