// Copyright © 2026 Prof. Dr. Daniel Böhringer, Klinik für Augenheilkunde, Universitätsklinikum Freiburg.
// Alle Rechte vorbehalten. Nur für Forschung sowie Aus- und Weiterbildung, kein Medizinprodukt.

package sim

import (
	"bytes"
	"crypto/sha256"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

var schutzNeu = flag.Bool("schutz-neu", false, "Prüfsummen der geschützten Tests neu schreiben")

const schutzDatei = "../testdata/geschuetzte_tests.txt"

// Bewacht die Validierung selbst: Kein Test gegen Literaturwerte darf unbemerkt verschwinden oder gelockert werden. Die Datei
// enthält je Test eine Prüfsumme des Quelltexts (ohne Kommentare). Absichtliche Änderungen mit
//
//	go test ./sim -run TestGeschuetzteTests -schutz-neu
//
// übernehmen; sie erscheinen dann im Commit.
func TestGeschuetzteTests(t *testing.T) {
	ist := map[string]string{}
	files, err := filepath.Glob("../*/*_test.go")
	if err != nil || len(files) == 0 {
		t.Fatal("keine Testdateien gefunden", err)
	}
	for _, f := range files {
		fs := token.NewFileSet()
		a, err := parser.ParseFile(fs, f, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		pkg := filepath.Base(filepath.Dir(f))
		for _, d := range a.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Recv != nil || !strings.HasPrefix(fn.Name.Name, "Test") {
				continue
			}
			// Kalibrierung und Nahtstudie laufen nur auf Anforderung und prüfen nichts
			if n := fn.Name.Name; strings.HasPrefix(n, "TestKalibrierung") || n == "TestNahtstudie" || n == "TestGeschuetzteTests" {
				continue
			}
			var b bytes.Buffer
			if err := printer.Fprint(&b, token.NewFileSet(), fn); err != nil {
				t.Fatal(err)
			}
			// Leerraum zählt nicht, nur der Inhalt
			ist[pkg+"/"+fn.Name.Name] = fmt.Sprintf("%x", sha256.Sum256([]byte(strings.Join(strings.Fields(b.String()), " "))))[:16]
		}
	}
	if *schutzNeu {
		var z []string
		for n, h := range ist {
			z = append(z, n+" "+h)
		}
		sort.Strings(z)
		kopf := "# Geschützte Validierungstests mit Prüfsumme; geschrieben von TestGeschuetzteTests (sim/schutz_test.go) mit -schutz-neu.\n"
		if err := os.WriteFile(schutzDatei, []byte(kopf+strings.Join(z, "\n")+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		t.Logf("%d Tests geschrieben", len(z))
		return
	}
	b, err := os.ReadFile(schutzDatei)
	if err != nil {
		t.Fatal(err)
	}
	soll := map[string]string{}
	for _, l := range strings.Split(string(b), "\n") {
		if p := strings.Fields(l); len(p) == 2 && p[0] != "#" {
			soll[p[0]] = p[1]
		}
	}
	if len(soll) == 0 {
		t.Fatal("Liste der geschützten Tests ist leer")
	}
	for n, h := range soll {
		switch g, ok := ist[n]; {
		case !ok:
			t.Errorf("%s: geschützter Test fehlt", n)
		case g != h:
			t.Errorf("%s: geschützter Test wurde geändert", n)
		}
	}
	for n := range ist {
		if _, ok := soll[n]; !ok {
			t.Errorf("%s: neuer Test steht noch nicht unter Schutz", n)
		}
	}
	if t.Failed() {
		t.Log("Absichtlich? Dann: go test ./sim -run TestGeschuetzteTests -schutz-neu")
	}
}
