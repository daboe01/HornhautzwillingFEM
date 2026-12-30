#!/usr/bin/env python3
# Copyright © 2026 Prof. Dr. Daniel Böhringer, Klinik für Augenheilkunde, Universitätsklinikum Freiburg.
# Alle Rechte vorbehalten. Nur für Forschung sowie Aus- und Weiterbildung, kein Medizinprodukt.
"""Schreibt docs/eingaben.tex: alle Zahlenfelder und Auswahllisten der Oberfläche mit Standardwert und Bereich.

Quelle sind web/FormSpec.j und die Standardwerte des laufenden Servers, damit das Handbuch zum Programm passt.
Aufruf im Verzeichnis docs:  python3 eingaben.py [http://127.0.0.1:8081]
"""
import json, re, sys, urllib.request

BASE = sys.argv[1] if len(sys.argv) > 1 else "http://127.0.0.1:8081"
std = json.load(urllib.request.urlopen(f"{BASE}/api/defaults"))["config"]
ERSATZ = {"\\": r"\textbackslash{}", "%": r"\%", "&": r"\&", "_": r"\_", "#": r"\#", "−": "$-$", "≥": r"$\geq$", "≤": r"$\leq$",
          "Δ": r"$\Delta$", "α": r"$\alpha$", "σ": r"$\sigma$", "τ": r"$\tau$", "Ø": "Ø", "→": r"$\rightarrow$", "×": r"$\times$"}


def tex(t):
    return "".join(ERSATZ.get(z, z) for z in t)


def zahl(v):
    if isinstance(v, bool):
        return "an" if v else "aus"
    if isinstance(v, (int, float)):
        return tex(f"{v:g}".replace(".", ",").replace("-", "−"))
    return tex(str(v))


def wert(pfad):
    d = std
    for p in pfad.split("."):
        d = d.get(p) if isinstance(d, dict) else None
    return d


zeilen, reiter = [], None
for z in open("../web/FormSpec.j", encoding="utf-8"):
    z = z.strip()
    m = re.match(r'tabs\.push\(\["([^"]+)"', z)
    if m:
        zeilen.append(r"\multicolumn{3}{l}{\rule{0pt}{4ex}\large\bfseries Reiter %s} \\" % tex(m[1]))
        reiter = m[1]
        continue
    m = re.match(r'// Reiter (Crosslinking|Organkultur): ', z)
    if m:
        zeilen.append(r"\multicolumn{3}{l}{\rule{0pt}{4ex}\large\bfseries Ergebnis-Reiter %s} \\" % m[1])
        continue
    m = re.match(r'\["(sec|sub)",\s*"([^"]+)"', z)
    if m:
        stil = r"\bfseries" if m[1] == "sec" else r"\itshape"
        zeilen.append(r"\addlinespace \multicolumn{3}{l}{%s %s} \\*" % (stil, tex(m[2])))
        continue
    m = re.match(r'\["(num|chk|pop)",\s*"([^"]+)",\s*"([^"]+)"(.*)', z)
    if not m:
        continue
    art, name, pfad, rest = m.groups()
    v = wert(pfad)
    bereich = ""
    if art == "num":
        b = re.search(r"\[\s*([-\d.]+),\s*([-\d.]+)\s*\]", rest)
        if b:
            bereich = f"{zahl(float(b[1]))} bis {zahl(float(b[2]))}"
    elif art == "pop":
        w = dict(re.findall(r'\["([^"]*)",\s*"([^"]+)"\]', rest))
        if v in w:
            v = w[v]
        v = {"dresden": "Dresden", "lasik": "LASIK"}.get(v, v)
        bereich = "Auswahl"
    else:
        bereich = "an/aus"
    zeilen.append(f"{tex(name)} & {zahl(v) if v is not None else '--'} & {bereich} \\\\")

# Einstellungen der Ergebnis-Reiter stehen in FormSpec.j zuerst: ans Ende; Abschnitte ohne Felder weglassen
k = next(i for i, z in enumerate(zeilen) if "Reiter Auge" in z)
c = next(i for i, z in enumerate(zeilen) if "Reiter Crosslinking" in z)
zeilen = zeilen[k:] + zeilen[c:k] + [r"\multicolumn{3}{l}{\rule{0pt}{4ex}\large\bfseries Ergebnis-Reiter Druckreihe und Verlauf} \\"] + zeilen[:c]
zeilen = [z for i, z in enumerate(zeilen) if not (r"{\bfseries" in z and (i + 1 == len(zeilen) or r"{\bfseries" in zeilen[i + 1] or "4ex" in zeilen[i + 1]))]

with open("eingaben.tex", "w", encoding="utf-8") as f:
    f.write("% Erzeugt von eingaben.py aus web/FormSpec.j und /api/defaults – nicht von Hand ändern.\n")
    f.write("{\\small\n\\begin{longtable}{L{8.3cm}L{3.6cm}L{2.7cm}}\n\\toprule\nEingabe & Standard & Bereich \\\\\n\\midrule\n\\endhead\n")
    f.write("\n".join(zeilen))
    f.write("\n\\bottomrule\n\\end{longtable}\n}\n")
print(len(zeilen), "Zeilen")
