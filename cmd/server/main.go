// Biomechanischer Hornhautzwilling – Server: liefert die Cappuccino-Oberfläche aus und stellt die Simulations-API bereit.
//
// Copyright © 2026 Prof. Dr. Daniel Böhringer, Klinik für Augenheilkunde, Universitätsklinikum Freiburg.
// Alle Rechte vorbehalten. Nur für Forschung sowie Aus- und Weiterbildung, kein Medizinprodukt.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	"hornhautzwilling/cornea"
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
	log.Printf("Oberfläche: %s", url)
	if *open {
		go func() { time.Sleep(400 * time.Millisecond); openBrowser(url) }()
	}
	log.Fatal(http.ListenAndServe(*addr, mux))
}
