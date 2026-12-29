// Copyright © 2026 Prof. Dr. Daniel Böhringer, Klinik für Augenheilkunde, Universitätsklinikum Freiburg.
// Alle Rechte vorbehalten. Nur für Forschung sowie Aus- und Weiterbildung, kein Medizinprodukt.

package penta

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"strings"
	"time"
)

// Die Seite (OD/OS) steht als Text im Feld der Dicken- und der Rückflächenkarte. Dafür wird Tesseract benutzt, wenn es
// installiert ist (macOS: brew install tesseract). Fehlt es, bleibt die Seite leer; geraten wird sie nie. An Tesseract
// geht nur der kleine Ausschnitt mit den zwei Buchstaben, über die Standardeingabe und ohne Datei auf der Platte.

var tesseract = func() string {
	if p, err := exec.LookPath("tesseract"); err == nil {
		return p
	}
	for _, p := range []string{"/opt/homebrew/bin/tesseract", "/usr/local/bin/tesseract"} {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}()

// SideReadable: kann die Seite auf diesem Rechner überhaupt gelesen werden?
func SideReadable() bool { return tesseract != "" }

func readSide(im *rgbImage, L *layout) string {
	if tesseract == "" {
		return ""
	}
	n := map[string]int{}
	for _, k := range []mapKind{thick, back} {
		// Kasten in Bezugsmaßen relativ zur Kartenmitte (Dicke: 1144,2; 1224,3)
		x0, y0, w, h := L.c[k][0]+(1335-1144.2)*L.s, L.c[k][1]+(945-1224.3)*L.s, 90*L.s, 50*L.s
		for _, W := range []int{200, 260, 320} {
			H := int(float64(W) * h / w)
			g := image.NewGray(image.Rect(0, 0, W+60, H+60))
			for i := range g.Pix {
				g.Pix[i] = 255
			}
			for j := 0; j < H; j++ {
				for i := 0; i < W; i++ {
					g.SetGray(i+30, j+30, color.Gray{Y: uint8(lum(im.at(x0+(float64(i)+.5)/float64(W)*w, y0+(float64(j)+.5)/float64(H)*h)))})
				}
			}
			var b, out bytes.Buffer
			if png.Encode(&b, g) != nil {
				continue
			}
			ctx, stop := context.WithTimeout(context.Background(), 20*time.Second)
			c := exec.CommandContext(ctx, tesseract, "stdin", "stdout", "--psm", "7")
			c.Stdin, c.Stdout = &b, &out
			err := c.Run()
			stop()
			if err != nil {
				continue
			}
			n[side(out.String())]++
		}
	}
	// mindestens zwei Lesungen und keine Gegenstimme
	switch r, l := n["R"], n["L"]; {
	case r >= 2 && l == 0:
		return "R"
	case l >= 2 && r == 0:
		return "L"
	}
	return ""
}

func side(t string) string {
	var s strings.Builder
	for _, r := range strings.ToUpper(t) {
		if strings.ContainsRune("ODS05", r) {
			s.WriteRune(r)
		}
	}
	if s.Len() < 2 {
		return ""
	}
	return map[string]string{"OD": "R", "0D": "R", "OS": "L", "0S": "L", "O5": "L", "05": "L"}[s.String()[:2]]
}
