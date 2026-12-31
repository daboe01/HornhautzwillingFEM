# Biomechanischer Hornhautzwilling – Finite-Elemente-Modell der Hornhaut („digitaler Zwilling“)

<img width="1379" height="829" alt="Bildschirmfoto 2026-12-21 um 15 55 47" src="https://github.com/user-attachments/assets/dd0611d3-38a5-4b6a-9557-662c0e4eca0d" />
<img width="1444" height="886" alt="Bildschirmfoto 2026-12-21 um 17 01 28" src="https://github.com/user-attachments/assets/d9db925e-6beb-43e1-8d8e-e9747f9b36e3" />

**Klinik für Augenheilkunde, Universitätsklinikum Freiburg**  
Autor und Rechteinhaber: **Prof. Dr. Daniel Böhringer** · © 2026 Prof. Dr. Daniel Böhringer. Alle Rechte vorbehalten.

> [!WARNING]
> **Nur für Forschung sowie Aus- und Weiterbildung.** Der Hornhautzwilling ist kein Medizinprodukt und nicht für
> Diagnose, Therapieentscheidungen oder die Berechnung von Behandlungen bestimmt – insbesondere **nicht zur Planung von
> Crosslinking, LASIK/PRK/SMILE, Relaxationsschnitten oder Nähten und nicht zur Festlegung eines Zieldrucks**.
> Ergebnisse sind Modellrechnungen mit teils empirischen, nur an wenigen Literaturdaten kalibrierten Annahmen.

Ein nichtlineares Schalenmodell der Hornhaut (Kollagenfasern nach Holzapfel-Gasser-Ogden, Biegung, Augeninnendruck,
spannungsfreie Referenz per Vorspannungsrechnung) mit virtuellen Messungen. Begleiter des
[Digitalen Augenzwillings](https://github.com/daboe01/EyeTwin) – gleiche Architektur und Bedienung.

- **Backend:** Go ohne externe Abhängigkeiten, eigener FEM-Kern (Newton-Verfahren mit Bandmatrix, implizite Dynamik)
- **Frontend:** Cappuccino-SPA (Objective-J, Frameworks liegen bei)
- **Handbuch:** [`docs/Hornhautzwilling-Handbuch.pdf`](docs/Hornhautzwilling-Handbuch.pdf)

## Highlights

- **Endothelfoto beurteilen:** Foto laden, Zellmitten anklicken, und das Programm vergleicht die Zellform mit Mosaiken des
  Zellmodells in bekanntem Zustand: fließend, eingerastet (in Ruhe), ausgeglichen (beides möglich) oder in Bewegung (frisch gestört).
  Klickfehler, vergessene und doppelte Zellen sind eingerechnet. Mit
  Maßstab dazu Dichte und Reserve. Das Foto bleibt im Browser. Auch über `POST /api/endothel`
  (`{"points": [[x, y], …], "umPerPx": 0.5, "clickPx": 1.2}`, Maßstab und Klickfehler wahlweise).
- **Aufgeräumte Oberfläche:** Crosslinking und Organkultur haben Einstellungen und Ergebnis jetzt zusammen in ihrem Reiter;
  ein Punkt vor dem Namen zeigt, was eingeschaltet ist.
- **Pentacam-Ausdrucke einlesen:** „4 Maps Refractive“ als PNG, JPEG oder PDF. Farben und aufgedruckte Zahlen werden in µm
  zurückgerechnet und gegeneinander geprüft, das Auge des Zwillings wird an Vorderfläche und Dicke angepasst, dazu die
  individuelle Crosslinking-Grenze. In der Oberfläche, über `POST /api/pentacam` und als Stapellauf für ganze Kohorten
  (siehe [Pentacam](#pentacam-api-und-stapellauf)).
- **Crosslinking reproduziert:** k1-Faktor 16,3 (Dresden) nach Frigelli et al., Ann Biomed Eng 2026, Tiefen- und
  Radialabfall, ELZA-PACE; Protokolle (Riboflavin-Dextran, beschleunigt 6–30 mW/cm²) nach der ΔE_HZ aus
  Lohmüller et al., Sci Rep 2025 skaliert. Gleitende Lagerung am Limbus wie im FEM von Frigelli et al.
- **Standard- gegen individualisiertes CXL** (Frigelli et al., IOVS 2025): beim exzentrischen Konus flacht Standard-CXL
  um ΔKmaxZonalMean3 −0,79 dpt ab, ELZA-PACE um −1,55 dpt (Paper-FEM −0,56 / −1,51 dpt); stärker bei höherem IOP.
  Neue Kennzahl **Krümmungsänderung außerhalb des Konus** (6-mm-Zone). Zwei Vorlagen zum Vergleichen.
- **Hydratation während CXL** (Frigelli et al., Sci Rep 2024; Lohmüller 2025): geschätzte Stromadicke unter der
  Riboflavinlösung mit Warnung, wenn Dextran sie unter 400 µm drückt; Hinweis auf die erst nach ≈ 10 min einsetzende
  Verdichtung bei sehr kurzen Protokollen.
- **Prüfstand Transplantatpassung:** Netz und Steifigkeit ändern die Zylinder aus Fehlpassung um höchstens 15 %; gegen eine
  randomisierte Studie zur Übergröße ist der Zwilling etwa 2- bis 3-mal zu empfindlich. Ungleiche Fadenspannung erzeugt
  je nach Spannung 1 bis 6 dpt Zylinder (Handbuch, Kapitel Grenzen).
- **Transplantatlage nach PKP:** Versatz einzelner Kardinalnähte („horizontale Torsion“): 0,1 mm erzeugen etwa
  1,7 dpt schrägen Zylinder, unabhängig vom Durchmesser; eine gleichmäßige Verdrehung des ganzen Transplantats
  erzeugt keinen Zylinder. Kleine Transplantate werden dabei nicht astigmatischer, aber deutlich unregelmäßiger
  (neue Kennzahl „Irreguläre Brechkraft“), wie bei Seitz 2003.
- **Passung und Naht bei PKP:** wirksame Über-/Untergröße, ovale Empfängeröffnung, Schnittwinkel und verkippter Trepan;
  die Transplantatnaht als einzelne Stiche (Kreuzstich nach Hoffmann, einfach fortlaufend, Einzelknüpfnähte) mit
  Abstand vom Wundrand, Stichtiefe, Spannung und zufälligen Asymmetrien. Eine ovale Öffnung wirkt bei kleinen
  Transplantaten mehr als doppelt so stark; die Nahtstudie (`HHZ_NAHTSTUDIE=datei.csv go test -run Nahtstudie ./sim`)
  zeigt, wie Stichlänge und -tiefe je Durchmesser wirken.
- **Femto-PKP mit Stufenprofil:** Tophat, Mushroom und Zickzack mit ihren Fehlern: Ovalität beim Andocken an eine
  torische Hornhaut (3 dpt → 0,06 mm, 0,7 dpt), ungleiche Stufen (nur Abflachung) und von Hand nachgeschnittene
  Sektoren – zwei Uhrzeiten mit 0,1 mm Spalt ergeben 5,5 dpt (8,0 mm) bis 7,6 dpt (6,5 mm) unregelmäßigen Zylinder.
- **Augendruck und Hornhautdicke:** Goldmann-Applanation als Kontaktrechnung (Tränenfilm, Druck-Volumen-Kopplung):
  450 µm → 13,8, 520 µm → 15,0, 650 µm → 17,2 mmHg bei wahren 15 mmHg (0,17 mmHg/10 µm; gegen intrakameral gemessenen
  Druck fanden Feltgen et al. 2001 0,04, KI −0,16 … +0,24). Corvis-IOPnct steigt um 2,4 mmHg/100 µm (klinisch 3,06),
  das modellinterne bIOP korrigiert Dicke und Alter.
- **Viskoelastischer Luftstoß:** Membran und Biegung relaxieren mit einem Prony-Glied (innere Variable nach
  Holzapfel–Gasser; Anteil 30 %, τ = 10 ms nach Kling et al., PLoS One 2014). A1 kommt später, die Hornhaut federt
  verzögert zurück (Kennzahl Restdeformation); Anteil und Relaxationszeit sind einstellbar.
- **Corvis ST vor/nach CXL:** dynamische Luftstoßrechnung mit A1/A2, höchster Konkavität, Peak Distance,
  DA-Verhältnis, integriertem inversem Radius, SP-A1. Nach CXL: A1 später, Deformationsamplitude kleiner,
  Radius größer.
- **Hornhautödem und Goldmann:** gequollenes Stroma (Kollagen und Matrix verdünnt) und optional Epithelödem;
  unter der Platte gibt das Gewebe in der Dicke nach. Goldmann misst trotz dickerer Hornhaut zu wenig, der Fehler
  wächst mit dem Druck (abgestimmt an Neuburger et al. 2013 und Kontadakis et al. 2020); Vorlage mit Goldmann-Druckreihe.
- **Descemet-Falten:** Quillt das Stroma, wird die Hinterfläche kleiner und die Descemet-Membran gestaucht; über der
  kritischen Stauchung (dünner Film auf nachgiebiger Unterlage, Membrandaten nach Danielsen 2004) bilden sich Falten.
  Karte, Faltenabstand und Vorlage für die Organkultur (≈ 1190 µm ohne Augendruck).
- **Organkultur in der Hornhautbank:** Quellen im Medium I und Entquellen in Dextran aus dem Wassertransport durch Endothel,
  Stroma und Epithel, mit oder ohne Endothelpumpe; Fläche in Descemet-Falten (an eigene Endothelbilder angepasst) und die Änderung der
  gezählten Zelldichte allein durch die Formänderung (Vergleich mit Wolf et al. 2009). Eigener Reiter und zwei Vorlagen.
- **Endothel auf Zellebene:** Zellmosaik aus Voronoi-Gebieten, deren Mittelpunkte zum Schwerpunkt wandern; Zelltod an
  Descemet-Falten, wirklicher gegen auf flachen Stellen gezählten Verlust und Wundschluss (angepasst an Messungen in Organkultur).
- **Keratektasie:** LASIK/PRK/SMILE mit PTA und Reststroma; im Verlauf bleibt PTA 29 % stabil, PTA 42 % dünnt aus.
- **Relaxationsschnitte und aufsteilende Kompressionsnähte** ändern den Astigmatismus in der erwarteten Richtung.
- **Keratokonus und Rezidiv am Transplantatrand:** Progression durch dehnungsgesteuerte Schwächung, durch CXL
  gestoppt. Liegt nach PKP ein Restkonus im Wirtsrand, steilt sich der Rand über die Jahre auf.
- **Druckreihen:** wahrer IOP in Stufen (z. B. 10–40 mmHg), Auge je Druck neu angesetzt oder gleiche Geometrie
  unter steigendem Druck; Tonometer gegen wahren Druck, Corvis-Kennwerte, Apexhub, Sim-K und die Wirkung eines
  Eingriffs (nachher − vorher) über dem Druck, z. B. ob Relaxationsschnitte druckabhängig wirken. Einstellungen und
  Start im eigenen Reiter „Druckreihe“, mit Hinweis, wenn die Reihe nach Änderungen veraltet ist. Export als CSV.
- **Nanoindentation unter retrokornealem Druck** wie im Freiburger Aufbau (Lohmüller 2025), vor und nach CXL:
  Rampe und 90-s-Haltephase werden viskoelastisch nachgerechnet (lokaler und Membrananteil mit je einem
  Relaxationsglied), das Kriechen C_IT folgt daraus über dem Druck und nach CXL.

## Start

```
./start-macos-linux.sh        # oder start-windows.bat
```

Ist Go installiert, wird gebaut und `http://127.0.0.1:8081/` im Browser geöffnet. Tests: `go test -timeout 30m ./...`
(mit `-short` ohne die langen Läufe). Neukalibrierung der empirischen Konstanten:
`HHZ_KALIBRIERUNG=1 go test -run Kalibrierung -v ./sim`.

### Dünne Hornhäute beim Crosslinking

Der Zwilling rechnet an jeder Stelle die photodynamische Dosis am Endothel (UV mal Riboflavin dort) und daraus den
Zelltod (Kurve an der Serie von Kymionis 2012 angepasst). Der neue Reiter **Crosslinking** zeigt Karten von Zelltod und Zelldichte
und rechnet das ganze Endothel auf Zellebene (rund 290 000 Zellen), bis das Mosaik ruht: Teilweiser Zelltod bleibt
örtlich; eine Lücke wird durch Vergrößerung der Nachbarzellen gedeckt, nicht durch Nachschub, und die Dichte bleibt
dort weit unter der normalen. Beides folgt aus den Regeln der einzelnen Zelle. Wie weit sich eine Zelle ausbreiten
kann, ist als „noch deckbare Dichte" einstellbar (Standard 350 Zellen/mm²); der Zusammenhang zum Zellradius
(620/√Dichte) ist im Modell gemessen. Die zulässige
Bestrahlungsdauer lässt sich wahlweise nach der Zellreserve in und außerhalb der Pupille beurteilen. Quellen mit hypoosmolarem Riboflavin
senkt den Zelltod bei 320 µm dünnstem Stroma von 5 auf unter 0,1 %, die vernetzte Schicht schrumpft beim Entquellen
aber von 300 auf 229 µm. Das sub400-Nomogramm (Hafezi 2021) steht als Vergleichswert daneben.

Statt der pauschalen 400-µm-Regel rechnet der Zwilling die Grenze für den Einzelfall: Bis zu welcher Stromadicke hält
dieses Protokoll den hinnehmbaren Zelltod ein, wie lange darf hier höchstens bestrahlt werden, und wie viel vernetzte
Tiefe kostet das? Für Dresden und 1 % Zelltod sind es 342 µm. Das Band aus der Unsicherheit der Schadensschwelle
reicht von 254 bis 439 µm – die pauschalen 400 µm liegen darin.

### Schutz der validierten Eigenschaften

[![Prüfung](https://github.com/daboe01/HornhautzwillingFEM/actions/workflows/pruefung.yml/badge.svg)](https://github.com/daboe01/HornhautzwillingFEM/actions/workflows/pruefung.yml)

Bei jedem Push prüft GitHub drei Dinge (`.github/workflows/pruefung.yml`):

1. **Validierung:** alle Tests gegen Literatur- und Messwerte.
2. **Referenz:** alle Vorlagen der Oberfläche, jede Kennzahl gegen `testdata/referenz.json` (0,5 % oder eine Einheit der letzten
   Stelle). Lokal: `node tests/referenz.mjs`; absichtliche Änderung übernehmen: `node tests/referenz.mjs --neu`.
3. **Schutz der Tests:** kein Validierungstest darf unbemerkt fehlen oder geändert sein (`testdata/geschuetzte_tests.txt`). Absichtliche
   Änderung übernehmen: `go test ./sim -run TestGeschuetzteTests -schutz-neu`.

Übernommene Änderungen stehen damit im Commit und bleiben nachvollziehbar.

## Aufbau

```
cmd/server/   HTTP-Server, /api/defaults, /api/simulate, /api/series, /api/schematic
cornea/       Konfiguration, Geometrie, Material (Schichten), Erkrankungen, Eingriffe, Vorspannung
fem/          Schalenelemente, Biegung, Newton-Verfahren mit Bandmatrix, Newmark-Dynamik
sim/          Topographie, Goldmann, Corvis ST, Nanoindentation, Verlauf, Karten und Diagramme
web/          Cappuccino-Oberfläche (FormSpec.j, Presets.j, AppController.j)
docs/         Handbuch (XeLaTeX); eingaben.py und abbildungen/erzeugen.py erneuern Tabelle und Ergebnisbilder aus dem laufenden Programm
```

## Pentacam: API und Stapellauf

Gelesen wird der Ausdruck „4 Maps Refractive“ („4 Farbdarstellungen Refraktiv“) als ganzes, gerades Bild. Passen Farben und
aufgedruckte Zahlen nicht zusammen, wird die Karte mit Begründung verworfen. Kopfzeile und Patientenfeld werden nicht gelesen.
Die Texterkennung ist eingebaut (Ziffern, OD/OS). Nur für PDF wird `pdftoppm` gebraucht (macOS: `brew install poppler`).

**Ein Ausdruck** (bei laufendem Zwilling):

```sh
curl --data-binary @ausdruck.jpg "http://127.0.0.1:8081/api/pentacam?karten=0"
```

Die Antwort enthält je Seite der Datei einen Befund: dünnste Stelle, `cxl` (vorhergesagter Zelltod, Grenze, längste
Bestrahlung) und `config` für `/api/simulate`. Angaben in der Adresse, alle wahlweise: `epithel` (µm, 50), `entquellung` (µm
bis UV-Beginn, 55), `regel` (µm, 400), `zelltod` (%, 1), `toleranz` (1), `protokoll` (dresden), `bfs` (mm, falls nicht lesbar).
`karten=0` lässt Karten und Prüfbilder weg.

**Viele Ausdrucke** (ohne Server):

```sh
go run ./cmd/pentacam -demo 20 -aus ~/pentacam_demo                         # künstliche Ausdrucke zum Ausprobieren
go run ./cmd/pentacam -ordner ~/pentacam_demo -aus ~/pentacam_ergebnis
go run ./cmd/pentacam -liste liste.csv -seiten seiten.csv -quelle Archiv=http://RECHNER/PFAD/ -aus ~/pentacam_ergebnis
```

Die Liste hat die Spalten `id, datei` und wahlweise `quelle, abstand_tage, auge`. Mehrere Dateien je `id` sind Kandidaten für
dasselbe Auge; benutzt wird die zeitlich nächste, die lesbar ist und die richtige Seite zeigt. Ein abgebrochener Lauf wird
mit demselben Aufruf fortgesetzt. `-max 20` macht einen Probelauf, `-fem` rechnet zu jedem Auge auch die Simulation.

| Ausgabe | Inhalt |
|---|---|
| `zusammenfassung.txt` | nur Summen, Fallzahlen 1 bis 4 als <5; einzige Datei zum Weitergeben |
| `augen_LOKAL.csv` | eine Zeile je Auge |
| `konfigurationen_LOKAL.jsonl` | Zwillingskonfiguration je Auge |
| `pruefen_LOKAL.html` | Original und Rückrechnung nebeneinander, vor jeder Auswertung ansehen |
| `zuordnung_LOKAL.csv` | Zufallsnummer und Dateiname (nur mit `-ordner`) |

> [!IMPORTANT]
> Ausdrucke und alle Dateien mit `_LOKAL` gehören nicht in ein Repository. Der Stapellauf verweigert einen Ausgabeordner, der
> in einem Git-Repository liegt.

## Quellen

- Frigelli M, Lohmüller R, et al. Ann Biomed Eng 2026;54:2786–2800. https://doi.org/10.1007/s10439-026-04236-0
- Lohmüller R, Schlunck G, Bressler B, Böhringer D, Reinhard T, Lang SJ. Sci Rep 2025;15:36509. https://doi.org/10.1038/s41598-025-24522-6
- Li Y, et al. Front Bioeng Biotechnol 2022;10:863240 (Corvis-Normwerte). https://doi.org/10.3389/fbioe.2022.863240
- Santhiago MR, et al. Am J Ophthalmol 2014;158:87–95 (PTA). https://doi.org/10.1016/j.ajo.2014.04.002
- Weitere Quellen im Handbuch.

---
© 2026 Prof. Dr. Daniel Böhringer, Klinik für Augenheilkunde, Universitätsklinikum Freiburg. Alle Rechte vorbehalten.
