#!/usr/bin/env python3
# Copyright © 2026 Prof. Dr. Daniel Böhringer, Klinik für Augenheilkunde, Universitätsklinikum Freiburg.
# Alle Rechte vorbehalten. Nur für Forschung sowie Aus- und Weiterbildung, kein Medizinprodukt.
"""Rechnet die Ergebnisbilder des Handbuchs mit dem laufenden Server neu.

Aufruf im Verzeichnis docs/abbildungen:  python3 erzeugen.py [http://127.0.0.1:8081] [Name ...]
Braucht rsvg-convert. Die Kennzahlen jedes Falls landen in <Arbeitsverzeichnis>/werte.txt.
"""
import copy, json, os, re, subprocess, sys, urllib.request

ARGS = sys.argv[1:]
BASE = ARGS.pop(0) if ARGS and ARGS[0].startswith("http") else "http://127.0.0.1:8081"
WORK = os.environ.get("HHZ_WERTE", "/tmp/hhz-abbildungen")
os.makedirs(WORK, exist_ok=True)


def post(path, cfg):
    r = urllib.request.Request(f"{BASE}/api/{path}", json.dumps(cfg).encode(), {"Content-Type": "application/json"})
    with urllib.request.urlopen(r, timeout=900) as f:
        return json.load(f)


def setze(c, **kw):
    """keratoconus__stage=2 setzt c["keratoconus"]["stage"]."""
    for k, v in kw.items():
        d = c
        *p, z = k.split("__")
        for q in p:
            d = d[q]
        if z not in d and k != "graft__femto__profile":
            raise KeyError(k)
        d[z] = v


OHNE = dict(measure__gat=False, measure__corvis=False, measure__ni=False)
PKP = dict(graft__enable=True, graft__hostKc=False, graft__diamMm=8.0, eye__cylD=0, **OHNE)
# Name: (Ziel je Ergebnisfeld, „#k“ = nur die k-te Karte (ab 0, drei je Zeile), „#x,y,b,h“ = Ausschnitt, Einstellungen, Art)
FAELLE = {
    "kc": ({"mapsSvg": "kc_topographie", "corvisSvg": "kc_corvis", "tonometrySvg": "kc_tonometrie",
            "niSvg": "kc_nanoindentation", "progressSvg": "kc_verlauf"},
           dict(keratoconus__enable=True, keratoconus__stage=2, progression__enable=True), "simulate"),
    "cxl": ({"mapsSvg": "topographie_cxl", "corvisSvg": "corvis_cxl"},
            dict(keratoconus__enable=True, keratoconus__stage=2.5, keratoconus__alpha=2.36, eye__ageY=36, eye__kMeanD=45,
                 eye__cylD=1.5, cxl__enable=True, cxl__protocol="elza"), "simulate"),
    "torsion": ({"mapsSvg": "pkp_torsion#2"}, dict(PKP, graft__card3Deg=1.43, graft__card4Deg=1.43), "simulate"),
    "oval": ({"mapsSvg": "pkp_oval#2"}, dict(PKP, graft__hostOvalMm=0.2), "simulate"),
    "sektor": ({"mapsSvg": "pkp_sektor#2"},
               dict(PKP, graft__femto__profile="tophat", graft__femto__manualDeg=60, graft__femto__manualGapMm=0.1), "simulate"),
    "rezidiv": ({"mapsSvg": "pkp_rezidiv"},
                dict(graft__enable=True, keratoconus__stage=3, keratoconus__xMm=0, keratoconus__yMm=-3.6,
                     keratoconus__widthMm=1.2, progression__enable=True, progression__years=10, **OHNE), "simulate"),
    "falten": ({"mapsSvg": "oedem_falten#5,328,330,296"},
               dict(eye__ageY=75, edema__enable=True, edema__stromaUm=650, edema__organCulture=True, **OHNE), "simulate"),
    "organkultur": ({"cultureSvg": "organkultur"},
                    dict(eye__ageY=70, culture__enable=True, culture__startIIUm=1194, culture__foldsAbsorb=False, **OHNE), "simulate"),
    "endothel": ({"cultureSvg": "endothel#0,894,720,828"},
                 dict(eye__ageY=70, culture__enable=True, culture__pumpKPa=4.9, culture__cells=True, culture__woundMm=1,
                      culture__cellsPerMm2=1500, **OHNE), "simulate"),
    "lasik": ({"schematicSvg": "schnitt_lasik"}, dict(refractive__enable=True, refractive__corrD=-6, **OHNE), "simulate"),
    "schnitte": ({"svg": "druckreihe_schnitte"},
                 dict(eye__cylD=2.5, incisions__enable=True, series__fromMmHg=10, series__toMmHg=40, series__mode="load",
                      **OHNE), "series"),
    "oedemreihe": ({"svg": "druckreihe_oedem#0,296,1130,330"},
                   dict(eye__ageY=70, edema__enable=True, edema__stromaUm=150, measure__corvis=False, measure__ni=False,
                        series__fromMmHg=10, series__toMmHg=40, series__mode="rebuild"), "series"),
}


def main():
    std = json.load(urllib.request.urlopen(f"{BASE}/api/defaults"))["config"]
    for name in ARGS or FAELLE:
        ziele, werte, art = FAELLE[name]
        c = copy.deepcopy(std)
        setze(c, **werte)
        r = post(art, c)
        json.dump(r, open(f"{WORK}/{name}.json", "w"))
        for feld, ziel in ziele.items():
            svg = r.get(feld)
            if not svg:
                print(f"{name}: {feld} fehlt, vorhanden: {sorted(r)}")
                continue
            ziel, _, karte = ziel.partition("#")
            if "," in karte:
                x, y, w, h = karte.split(",")
                svg = re.sub(r'width="\d+" height="\d+" viewBox="[^"]*"', f'width="{w}" height="{h}" viewBox="{x} {y} {w} {h}"', svg, count=1)
                svg = re.sub(r'<rect width="100%" height="100%"', '<rect width="2000" height="2000"', svg, count=1)
            elif karte:
                k = int(karte)
                svg = re.sub(r'width="\d+" height="\d+" viewBox="[^"]*"',
                             f'width="330" height="296" viewBox="{5 + k % 3 * 330} {8 + k // 3 * 320} 330 296"', svg, count=1)
                svg = re.sub(r'<rect width="100%" height="100%"', '<rect width="2000" height="2000"', svg, count=1)
            open(f"{WORK}/{ziel}.svg", "w").write(svg)
            subprocess.run(["rsvg-convert", "-f", "pdf", "-o", f"{ziel}.pdf", f"{WORK}/{ziel}.svg"], check=True)
        with open(f"{WORK}/{name}.txt", "w") as f:
            for m in r.get("metrics", []):
                f.write(f"{m['name']}: {m['value']}\n")
            for z in (r.get("warnings") or []) + (r.get("notes") or []):
                f.write(f"  - {z}\n")
        print(name, "fertig", flush=True)


if __name__ == "__main__":
    main()
