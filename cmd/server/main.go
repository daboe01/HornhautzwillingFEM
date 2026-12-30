// Biomechanischer Hornhautzwilling – Server: liefert die Cappuccino-Oberfläche aus und stellt die Simulations-API bereit.
//
// Copyright © 2026 Prof. Dr. Daniel Böhringer, Klinik für Augenheilkunde, Universitätsklinikum Freiburg.
// Alle Rechte vorbehalten. Nur für Forschung sowie Aus- und Weiterbildung, kein Medizinprodukt.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"hornhautzwilling/cornea"
	"hornhautzwilling/pentacam"
	"hornhautzwilling/sim"
)

func writeJSON(w http.ResponseWriter, v interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, err error) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusUnprocessableEntity)
	json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
}

func decodeConfig(r *http.Request, into interface{}) error {
	r.Body = http.MaxBytesReader(nil, r.Body, 8<<20)
	return json.NewDecoder(r.Body).Decode(into)
}

// pentacamHandler: POST /api/pentacam mit der Bild- oder PDF-Datei als Inhalt. Angaben in der Adresse (alle wahlweise):
// bfs, epithel, entquellung, regel, zelltod, toleranz, protokoll; karten=0 lässt Karten und Prüfbilder weg.
// Die Datei bleibt im Arbeitsspeicher; protokolliert wird nur die Rechenzeit.
func pentacamHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, "nur POST", http.StatusMethodNotAllowed)
		return
	}
	o, q := pentacam.DefaultOptions(), r.URL.Query()
	for k, p := range map[string]*float64{"bfs": &o.BFSmm, "epithel": &o.EpiUm, "entquellung": &o.SoakUm, "regel": &o.RuleUm, "zelltod": &o.LossMaxPct, "toleranz": &o.ToleranceX} {
		if s := q.Get(k); s != "" {
			v, err := strconv.ParseFloat(strings.Replace(s, ",", ".", 1), 64)
			if err != nil {
				fail(w, fmt.Errorf("%s: keine Zahl", k))
				return
			}
			*p = v
		}
	}
	if s := q.Get("protokoll"); s != "" {
		o.Protocol = s
	}
	if err := o.Check(); err != nil {
		fail(w, err)
		return
	}
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 80<<20))
	if err != nil {
		fail(w, fmt.Errorf("Datei zu groß oder Übertragung abgebrochen"))
		return
	}
	t0 := time.Now()
	B, err := pentacam.AnalyzeFile(b, o)
	log.Printf("pentacam: %v", time.Since(t0).Round(time.Millisecond))
	if err != nil {
		fail(w, err)
		return
	}
	if q.Get("karten") == "0" {
		for _, x := range B {
			x.Maps = nil
		}
	}
	writeJSON(w, map[string]interface{}{"befunde": B})
}

func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	_ = cmd.Start()
}

func main() {
	addr := flag.String("addr", "127.0.0.1:8081", "Adresse des Webservers")
	webDir := flag.String("web", "", "Verzeichnis der Weboberfläche (Standard: ./web neben dem Programm)")
	open := flag.Bool("open", false, "Browser automatisch öffnen")
	flag.Parse()

	log.Printf("Biomechanischer Hornhautzwilling – © 2026 Prof. Dr. Daniel Böhringer, Klinik für Augenheilkunde, Universitätsklinikum Freiburg.")
	log.Printf("Nur für Forschung sowie Aus- und Weiterbildung – kein Medizinprodukt, nicht zur Berechnung von Behandlungen.")

	dir := *webDir
	if dir == "" {
		exe, _ := os.Executable()
		for _, cand := range []string{"web", filepath.Join(filepath.Dir(exe), "web"), filepath.Join(filepath.Dir(exe), "..", "web")} {
			if st, err := os.Stat(filepath.Join(cand, "index.html")); err == nil && !st.IsDir() {
				dir = cand
				break
			}
		}
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/api/defaults", func(w http.ResponseWriter, r *http.Request) {
		protos := [][2]string{}
		for _, p := range cornea.Protocols {
			protos = append(protos, [2]string{p.Key, p.Name})
		}
		writeJSON(w, map[string]interface{}{"config": cornea.Default(), "protocols": protos})
	})
	mux.HandleFunc("/api/simulate", func(w http.ResponseWriter, r *http.Request) {
		c := cornea.Default()
		if err := decodeConfig(r, &c); err != nil {
			fail(w, err)
			return
		}
		t0 := time.Now()
		res, err := sim.Simulate(c)
		if err != nil {
			fail(w, err)
			return
		}
		log.Printf("simulate: %v", time.Since(t0).Round(time.Millisecond))
		writeJSON(w, res)
	})
	// Messreihe über den wahren Augeninnendruck
	mux.HandleFunc("/api/series", func(w http.ResponseWriter, r *http.Request) {
		c := cornea.Default()
		if err := decodeConfig(r, &c); err != nil {
			fail(w, err)
			return
		}
		t0 := time.Now()
		res, err := sim.Series(c)
		if err != nil {
			fail(w, err)
			return
		}
		log.Printf("series: %v", time.Since(t0).Round(time.Millisecond))
		writeJSON(w, res)
	})
	// Endothelfoto: angeklickte Zellmitten → Zustand gemäß Zellmodell. Das Foto selbst bleibt im Browser.
	mux.HandleFunc("/api/endothel", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", http.MethodPost)
			http.Error(w, "nur POST", http.StatusMethodNotAllowed)
			return
		}
		var q sim.MosaicRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&q); err != nil {
			fail(w, fmt.Errorf("Punkte nicht lesbar"))
			return
		}
		res, err := sim.AnalyzeMosaic(q)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, res)
	})
	mux.HandleFunc("/api/endothel/beispiel", func(w http.ResponseWriter, r *http.Request) {
		z := r.URL.Query().Get("zustand")
		if z != "eingerastet" && z != "fliessend" && z != "bewegung" {
			fail(w, fmt.Errorf("zustand: eingerastet, fliessend oder bewegung"))
			return
		}
		c, p, um, k, b, h := sim.MosaicExample(z, time.Now().UnixNano())
		writeJSON(w, map[string]interface{}{"cells": c, "points": p, "umPerPx": um, "clickPx": k, "width": b, "height": h})
	})
	// Pentacam-Ausdruck → Auge und individuelle Crosslinking-Grenze
	mux.HandleFunc("/api/pentacam", pentacamHandler)
	// Schnittbild aus der Konfiguration ohne Rechnung (live beim Editieren)
	mux.HandleFunc("/api/schematic", func(w http.ResponseWriter, r *http.Request) {
		c := cornea.Default()
		if err := decodeConfig(r, &c); err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, map[string]interface{}{"schematicSvg": sim.SectionSVG(c, nil, nil)})
	})
	if dir != "" {
		mux.Handle("/", http.FileServer(http.Dir(dir)))
	} else {
		log.Printf("Warnung: Verzeichnis web/ nicht gefunden – nur die API ist erreichbar.")
	}
	url := fmt.Sprintf("http://%s/", *addr)
	go sim.PrepareMosaic()
	log.Printf("Oberfläche: %s", url)
	if *open {
		go func() { time.Sleep(400 * time.Millisecond); openBrowser(url) }()
	}
	log.Fatal(http.ListenAndServe(*addr, mux))
}
