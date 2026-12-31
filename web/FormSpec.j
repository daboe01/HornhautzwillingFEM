/*
 * Copyright © 2026 Prof. Dr. Daniel Böhringer, Klinik für Augenheilkunde, Universitätsklinikum Freiburg.
 * Alle Rechte vorbehalten. Nur für Forschung sowie Aus- und Weiterbildung, kein Medizinprodukt.
 */

/*
 * FormSpec.j – deklarative Beschreibung der Parameterformulare (Muster wie im Digitalen Augenzwilling).
 * Abschnitte: ["sec", Titel, Schalter?, "fest" | "klapp"?] – „fest“ immer offen, „klapp“ aufklappbar ohne Schalter
 * Typen: sec (Abschnitt), sub (Trenner), num (Zahl), chk (Checkbox), pop (Auswahl), btn (Aktion), note (Hinweis), preset (Vorlagen)
 */

// Einstellungen der Druckreihe: stehen im Ergebnis-Reiter „Druckreihe“, weil die Reihe nur auf Knopfdruck rechnet.
// Links die Werte, rechts die Aktionen und der Hinweis.
function AZSeriesForm()
{
    return [[
        ["sec", "Druckreihe: Einstellungen"],
        ["num", "Wahrer IOP von (mmHg)", "series.fromMmHg", [3, 60]],
        ["num", "Wahrer IOP bis (mmHg)", "series.toMmHg", [3, 60]],
        ["num", "Schritt (mmHg)", "series.stepMmHg", [1, 20]],
        ["pop", "Art der Reihe", "series.mode", [["rebuild", "Auge je Druck neu ansetzen"], ["load", "Geometrie festhalten, nur Druck ändern"]]]
    ], [
        ["sec", "Rechnen"],
        ["btn", "Druckreihe rechnen", "runSeries:"],
        ["btn", "Druckreihe als CSV speichern", "saveSeriesCSV:"],
        ["note", "„Neu ansetzen“: Bei jedem Druck gilt die eingegebene Topographie und Dicke – verschiedene Augen gleicher Form; zeigt die Fehler der Tonometer. „Festhalten“: Die Geometrie gilt beim eingestellten IOP, danach ändert sich nur der Druck – wie ein Druckanstieg am selben Auge. Eingriffe und Messungen aus den linken Reitern zählen mit; je Stufe etwa 5–15 s."]
    ]];
}

// Einstellungen des Verlaufs: stehen im Ergebnis-Reiter „Verlauf“, der Verlauf rechnet auf Knopfdruck
// (oder bei jeder Simulation, wenn eingeschaltet).
function AZProgressForm()
{
    return [[
        ["sec", "Verlauf über Jahre: Einstellungen"],
        ["num", "Zeitraum (Jahre)", "progression.years", [1, 20]],
        ["chk", "Bei jeder Simulation mitrechnen", "progression.enable"]
    ], [
        ["sec", "Rechnen"],
        ["btn", "Jetzt rechnen", "runProgress:"],
        ["note", "Dehnungsgesteuerte Schwächung: Wo die Kollagenfasern stärker gedehnt sind als im gesunden Gegenstück (gleiche Geometrie, gesundes Material), verliert das Gewebe mit der Zeit Steifigkeit und Dicke; vernetztes Gewebe ist geschützt. Gezeigt werden der natürliche Verlauf und der Verlauf nach den Eingriffen. Modellannahme – qualitativ, nicht kalibriert auf einzelne Patienten."]
    ]];
}

// Reiter Crosslinking: Einstellungen links, Ergebnis rechts
function AZCxlForm()
{
    var protocols = [["dresden", "Dresden 3 mW/cm² · 30 min · Riboflavin + HPMC"], ["iso", "Dresden · Riboflavin 0,1 % ohne Zusatz"],
                     ["dextran", "Dresden · Riboflavin + 20 % Dextran"], ["acc6", "beschleunigt 6 mW/cm² · 15 min"],
                     ["acc9", "beschleunigt 9 mW/cm² · 10 min"], ["acc18", "beschleunigt 18 mW/cm² · 5–6 min"],
                     ["acc30", "beschleunigt 30 mW/cm² · 3 min"], ["epion", "epi-on (Annahme)"], ["elza", "ELZA-PACE (individualisiert)"]];
    return [
        ["sec", "Corneales Crosslinking (CXL)", null, "fest"],
        ["chk", "aktiv", "cxl.enable"],
        ["pop", "Protokoll", "cxl.protocol", protocols],
        ["num", "Behandlungszone Ø (mm)", "cxl.zoneMm", [4, 11]],
        ["chk", "auf den Konus zentrieren", "cxl.centerOnCone"],
        ["num", "Entquellung bis UV-Beginn (µm)", "cxl.soakUm", [-100, 150]],
        ["note", "Wirkung: k1 der Kollagenfasern × 16,3 bei Dresden (Frigelli 2026), linear bis zur Demarkationslinie abfallend, radial gaußförmig. Andere Protokolle skaliert nach ΔE_HZ (Lohmüller 2025)."],
        ["sec", "Endothel: Zellzahl und Grenze", null, "klapp"],
        ["num", "Endothelzelldichte vorher (Zellen/mm²)", "cxl.endoCellsPerMm", [500, 4000]],
        ["num", "hinnehmbarer Zelltod (%)", "cxl.endoLossMaxPct", [0.1, 20]],
        ["num", "noch deckbare Dichte (Zellen/mm²)", "cxl.endoCoverMin", [200, 2000]],
        ["num", "Schadensschwelle (Faktor)", "cxl.endoToleranceX", [0.25, 8]],
        ["note", "Der hinnehmbare Zelltod gilt an der dünnsten Stelle. Faktor 1: Schadenskurve wie bei Kymionis 2012."],
        ["sec", "Endothel: Reserve und Pupille", null, "klapp"],
        ["chk", "Höchstdauer nach Reserve und Pupille beurteilen", "cxl.endoByReserve"],
        ["num", "Pupille: mindestens (Zellen/mm²)", "cxl.endoReservePupil", [300, 3500]],
        ["num", "außerhalb: mindestens (Zellen/mm²)", "cxl.endoReserveOut", [300, 3500]],
        ["num", "Pupille Ø (mm)", "cxl.pupilMm", [2, 8]],
        ["num", "Pupillenmitte x (mm)", "cxl.pupilXMm", [-2, 2]],
        ["num", "Pupillenmitte y (mm)", "cxl.pupilYMm", [-2, 2]],
        ["sec", "Dünne Hornhaut: vorher quellen", null, "klapp"],
        ["num", "Stroma quellen auf (µm, 0 = nicht)", "cxl.swellToUm", [0, 600]],
        ["chk", "mit hypoosmolarem Riboflavin (statt sterilem Wasser)", "cxl.swellRibo"],
        ["num", "Halbwertszeit Rückgang (min)", "cxl.swellHalfMin", [0, 120]],
        ["note", "Hypoosmolares Riboflavin quillt das Stroma vor der Bestrahlung auf. Das schützt das Endothel, die vernetzte Schicht schrumpft aber beim Entquellen wieder mit. Halbwertszeit 0: Die Quellung hält an."],
        ["sec", "Bestrahlung und Lage von Hand", null, "klapp"],
        ["num", "Stärke (mW/cm², 0 = Protokoll)", "cxl.irradMWcm2", [0, 30]],
        ["num", "Dauer (min, 0 = Protokoll)", "cxl.minutes", [0, 60]],
        ["num", "Demarkation (µm, 0 = Protokoll)", "cxl.depthUm", [0, 450]],
        ["num", "Zentrum x (mm, ohne Konus)", "cxl.xMm", [-3, 3]],
        ["num", "Zentrum y (mm, ohne Konus)", "cxl.yMm", [-3, 3]]
    ];
}

// Reiter Organkultur: Einstellungen links, Ergebnis rechts
function AZCultureForm()
{
    return [
        ["sec", "Organkultur (Hornhautbank)", null, "fest"],
        ["chk", "aktiv", "culture.enable"],
        ["num", "Medium I: Dauer (Tage)", "culture.daysI", [0, 34]],
        ["num", "Medium II (Dextran): Dauer (h)", "culture.hoursII", [1, 168]],
        ["num", "Endothelpumpe (kPa, 0 = ausgefallen)", "culture.pumpKPa", [0, 12]],
        ["num", "Dicke beim Umsetzen (µm, 0 = Modell)", "culture.startIIUm", [0, 1800]],
        ["num", "Wirkliche Zelldichte (Zellen/mm²)", "culture.cellsPerMm2", [300, 4500]],
        ["chk", "Falten nehmen die überschüssige Fläche auf", "culture.foldsAbsorb"],
        ["note", "An: Die gezählte Dichte auf ebenen Stellen hängt nicht von der Dicke ab (Standard). Aus: glatte Hinterfläche, rund 3 % mehr gezählte Zellen je 100 µm Quellung."],
        ["note", "Rechnet, wie die Hornhaut in Medium I quillt und in Medium II entquillt, wie viel der Fläche in Descemet-Falten liegt (an Endothelbilder der Hornhautbank angepasst; etwa die Hälfte bleibt auch entquollen) und wie sich die gezählte Zelldichte dadurch verschiebt. Ausgangsdicke ist die zentrale Dicke im Reiter Auge; das Auge in den anderen Reitern bleibt unverändert."],
        ["sec", "Endothel auf Zellebene", null, "klapp"],
        ["chk", "Zellmosaik rechnen", "culture.cells"],
        ["num", "Zelltod auf flachen Stellen (%/Tag)", "culture.deathPct", [0, 20]],
        ["num", "Zelltod an der Falte (Vielfaches)", "culture.foldFactor", [1, 100]],
        ["num", "Breite des Faltenstreifens (µm)", "culture.foldBandUm", [20, 1000]],
        ["num", "Abstand der Falten (µm)", "culture.foldSpaceUm", [100, 3000]],
        ["chk", "Mosaik fließt dauerhaft (sonst verklemmt)", "culture.flow"],
        ["num", "Verletzung: Streifen (mm, 0 = keine)", "culture.woundMm", [0, 2]],
        ["note", "Jede Zelle ist ein Voronoi-Gebiet, ihr Mittelpunkt wandert zum Schwerpunkt. Verklemmt heißt: Kleine Verschiebungen gleichen sich nicht mehr aus, wie nach Wundschluss in Organkultur gemessen. Standard an der Falte: 3,7-facher Zelltod (Albon 2000). Die Sterberate stammt nur der Größenordnung nach aus Zellzählungen in der Hornhautbank, der Faltenabstand ist angenommen."],
        ["sec", "Medien und Durchlässigkeit", null, "klapp"],
        ["num", "Medium I: Kolloiddruck (kPa)", "culture.colloidIKPa", [0, 15]],
        ["num", "Medium II: Kolloiddruck (kPa)", "culture.colloidIIKPa", [0, 20]],
        ["num", "Ruhende Schicht (mm)", "culture.layerMm", [0, 15]],
        ["num", "Durchlässigkeit Endothel (%)", "culture.endoLeakPct", [10, 1000]],
        ["note", "Dextran-Druck und ruhende Schicht sind an Wolf 2009 angepasst, die übrigen Stoffwerte stammen aus der Literatur."]
    ];
}

function AZFormTabs()
{
    var kinds = [["lasik", "LASIK"], ["prk", "PRK"], ["smile", "SMILE"]];
    var tabs = [];

    tabs.push(["Auge", [
        ["sec", "Vorlage"],
        ["preset", "Beispielfall laden"],
        ["btn", "Pentacam-Ausdruck einlesen …", "loadPentacam:"],
        ["sec", "Grundform der Hornhaut (Ausgangszustand)"],
        ["num", "Mittlere Keratometrie K (dpt)", "eye.kMeanD", [36, 52]],
        ["num", "Hornhautastigmatismus (dpt)", "eye.cylD", [0, 8]],
        ["num", "Steiler Meridian (°, TABO)", "eye.cylAxisDeg", [0, 180]],
        ["num", "Asphärizität Q", "eye.q", [-1, 0.5]],
        ["num", "Zentrale Dicke inkl. Epithel (µm)", "eye.cctUm", [380, 700]],
        ["num", "Dickenzunahme bis Limbus (µm)", "eye.periphUm", [0, 250]],
        ["num", "Epitheldicke (µm)", "eye.epiUm", [30, 80]],
        ["num", "Hornhautdurchmesser (mm)", "eye.limbusMm", [10.5, 13]],
        ["sec", "Augendruck und Gewebe"],
        ["num", "Wahrer Augeninnendruck (mmHg)", "eye.iopMmHg", [5, 45]],
        ["num", "Alter (Jahre)", "eye.ageY", [5, 95]],
        ["num", "Steifigkeitsfaktor (1 = Mittel)", "eye.stiffness", [0.4, 2.5]],
        ["note", "Das Kollagen versteift mit dem Alter (Faktor 1 + 0,012·(Alter − 40)). Der Steifigkeitsfaktor bildet individuelle Unterschiede ab, z. B. ein in-vivo-Elastographiewert."],
        ["sec", "Virtuelle Messungen"],
        ["chk", "Goldmann-Applanationstonometrie", "measure.gat"],
        ["chk", "Corvis ST (Luftstoß, dynamisch)", "measure.corvis"],
        ["chk", "Nanoindentation unter Vorspannung", "measure.ni"],
        ["num", "Retrokornealer Druck für die Indentation (mmHg, 0 = IOP)", "measure.niRcpMmHg", [0, 45]],
        ["num", "Corvis: viskoser Anteil (%, 0 = elastisch)", "measure.viscFracPct", [0, 80]],
        ["num", "Corvis: Relaxationszeit (ms)", "measure.viscTauMs", [1, 100]],
        ["note", "Gemessen wird jeweils vor und nach den Eingriffen. Ohne Messungen rechnet die Simulation in wenigen Sekunden. Viskosität im Luftstoß: Standard 30 % und 10 ms nach Kling et al. 2014 (in-vivo-Corvis, gesunde Augen)."],
        ["sec", "Numerik"],
        ["num", "Ringe des Gitters (Anzahl)", "numerics.rings", [10, 30]],
        ["num", "Meridiane des Gitters (Anzahl)", "numerics.meridians", [24, 64]],
        ["pop", "Lagerung am Limbus", "numerics.boundary", [["slide", "gleitend (radial zur Bezugssphäre, Standard)"], ["fixed", "fest eingespannt"]]],
        ["note", "Feinere Gitter rechnen genauer, aber länger (Kalibrierung mit 20 × 40)."]
    ]]);

    tabs.push(["Erkrankungen", [
        ["sec", "Keratokonus"],
        ["chk", "aktiv", "keratoconus.enable"],
        ["num", "Stadium nach Amsler-Krumeich (1–4)", "keratoconus.stage", [1, 4]],
        ["note", "Das Stadium setzt Kmax, dünnste Stelle und die Schwächung α stetig. Gemessene Werte überschreiben es (0 = aus dem Stadium)."],
        ["sub", "Details: Befund und Konuslage"],
        ["num", "Kmax gemessen (dpt, 0 = Stadium)", "keratoconus.kmaxD", [0, 80]],
        ["num", "Dünnste Stelle gemessen (µm, 0 = Stadium)", "keratoconus.thinnestUm", [0, 600]],
        ["num", "Schwächung α (OCE-Dehnungsverhältnis, 0 = Stadium)", "keratoconus.alpha", [0, 5]],
        ["num", "Konuslage x (mm, + = rechts)", "keratoconus.xMm", [-4, 4]],
        ["num", "Konuslage y (mm, + = oben)", "keratoconus.yMm", [-4, 4]],
        ["num", "Konusbreite σ (mm)", "keratoconus.widthMm", [0.5, 3]],
        ["sec", "Perforierende Keratoplastik (PKP)"],
        ["chk", "aktiv", "graft.enable"],
        ["num", "Transplantatdurchmesser (mm)", "graft.diamMm", [6, 9]],
        ["num", "Spenderalter (Jahre)", "graft.donorAgeY", [10, 95]],
        ["num", "Dicke des Transplantats (µm)", "graft.donorCctUm", [400, 700]],
        ["num", "Steifigkeit der Narbe (relativ, 0–1)", "graft.scarFactor", [0.1, 1]],
        ["chk", "Restkeratokonus im Wirtsrand (Konuseinstellungen)", "graft.hostKc"],
        ["note", "Für ein Rezidiv am Transplantatrand den Konus in den Wirtsrand legen (z. B. y = −3,6 mm) und im Ergebnis-Reiter Verlauf „Jetzt rechnen“."],
        ["sub", "Transplantatlage (Kardinalnähte)"],
        ["num", "Lage der 1. Kardinalnaht (°, 90 = 12 Uhr)", "graft.card1AxisDeg", [0, 180]],
        ["num", "Versatz Naht 2, gegenüber (°)", "graft.card2Deg", [-10, 10]],
        ["num", "Versatz Naht 3, +90° (°)", "graft.card3Deg", [-10, 10]],
        ["num", "Versatz Naht 4, +270° (°)", "graft.card4Deg", [-10, 10]],
        ["num", "gleichmäßige Verdrehung (°)", "graft.twistDeg", [-10, 10]],
        ["note", "Versatz am Wirt gegen die Soll-Lage, positiv gegen den Uhrzeigersinn; 1° entspricht bei 7,5 mm etwa 0,065 mm. Die Wirkung erscheint als Eingriff (vor/nach)."],
        ["sub", "Passung Spender/Empfänger"],
        ["num", "Übergröße des Spenders (mm, wirksam)", "graft.oversizeMm", [-0.5, 0.5]],
        ["num", "Empfängeröffnung oval (mm, lang − kurz)", "graft.hostOvalMm", [0, 0.5]],
        ["num", "Achse des langen Durchmessers (°)", "graft.hostOvalAxDeg", [0, 180]],
        ["num", "Schnittwinkel Spender (°, + = hinten weiter)", "graft.donorCutDeg", [-20, 20]],
        ["num", "Schnittwinkel Empfänger (°, + = hinten weiter)", "graft.hostCutDeg", [-20, 20]],
        ["num", "Trepan beim Empfänger gekippt (°)", "graft.hostTiltDeg", [0, 15]],
        ["num", "Kipprichtung (°)", "graft.hostTiltAxDeg", [0, 360]],
        ["note", "Wirksame Übergröße nach den Größenänderungen durch die Trepanation (Stanzen von endothelial macht den Spender kleiner, mechanische Trepane die Öffnung größer). Unterschiedliche Schnittwinkel ergeben einen Spalt über die Dicke, der als Knick an der Wunde aufgenommen wird."],
        ["sub", "Spender beim Schnitt noch gequollen"],
        ["num", "Quellung in der Fläche (%)", "graft.donorSwellPct", [0, 5]],
        ["num", "Sektor zusätzlich gequollen (%)", "graft.donorSwellSecPct", [0, 5]],
        ["num", "Breite des Sektors (°)", "graft.donorSwellSecDeg", [0, 360]],
        ["num", "Mitte des Sektors (°)", "graft.donorSwellSecPosDeg", [0, 360]],
        ["note", "War die Spenderhornhaut beim Schnitt auch in der Fläche gequollen, ist das Transplantat nach dem Entquellen kleiner. Rundum gleich wirkt das wie Untergröße, ein stärker gequollener Sektor erzeugt Zylinder. Die Hornhaut quillt vor allem in der Dicke; Werte über 1–2 % sind eine Obergrenze (Modellannahme)."],
        ["sub", "Femto-Trepanation (Stufenprofil)"],
        ["pop", "Profil", "graft.femto.profile", [["", "kein Femto (mechanisch)"], ["tophat", "Tophat (hinten weiter)"], ["mushroom", "Mushroom (vorn weiter)"], ["zigzag", "Zickzack"]]],
        ["num", "hinterer Durchmesser (mm)", "graft.femto.postMm", [5, 11]],
        ["pop", "Kontaktfläche beim Andocken", "graft.femto.applanation", [["flat", "plan (Applanation)"], ["curved", "gekrümmt"]]],
        ["num", "Hornhautastigmatismus beim Andocken (dpt)", "graft.femto.dockCylD", [0, 12]],
        ["num", "steile Achse beim Andocken (°)", "graft.femto.dockAxDeg", [0, 180]],
        ["num", "Verzerrung durch das Andocken (%, 100 = senkrechte Projektion)", "graft.femto.distortPct", [0, 100]],
        ["num", "Stufe beim Empfänger weiter als beim Spender (mm)", "graft.femto.stepErrMm", [-0.3, 0.3]],
        ["num", "von Hand nachgeschnittener Sektor (°, 30° = 1 Uhrzeit)", "graft.femto.manualDeg", [0, 360]],
        ["num", "Mitte des Sektors (°)", "graft.femto.manualPosDeg", [0, 360]],
        ["num", "Öffnung im Sektor weiter (mm radial)", "graft.femto.manualGapMm", [0, 0.3]],
        ["num", "Schnittwinkel im Sektor gegen das Profil (°)", "graft.femto.manualCutDeg", [-30, 30]],
        ["num", "Transplantatrand höher als der Wirt (mm, − = tiefer)", "graft.femto.seatMm", [-0.2, 0.2]],
        ["num", "Sektor des Höhenversatzes (°, 0 = rundum)", "graft.femto.seatDeg", [0, 360]],
        ["num", "Mitte des Sektors (°)", "graft.femto.seatPosDeg", [0, 360]],
        ["note", "Spender und Empfänger mit demselben Profil geschnitten passen ohne Fehlpassung; der Durchmesser oben ist der vordere. Der hintere Durchmesser dient der Beschreibung und ändert die Rechnung nicht. Zylinder entsteht beim Andocken an eine torische Hornhaut (ein runder Schnitt wird nach dem Lösen oval), durch ungleiche Stufen und vor allem durch Sektoren, in denen der unvollständige Laserschnitt mit der Schere vollendet wurde."],
        ["sub", "Transplantatnaht"],
        ["pop", "Nahtart", "graft.suture.kind", [["", "ohne"], ["double", "doppelt fortlaufend (Kreuzstich nach Hoffmann)"], ["running", "einfach fortlaufend"], ["interrupted", "Einzelknüpfnähte"]]],
        ["num", "Stiche je Faden", "graft.suture.bites", [4, 24]],
        ["num", "Einstich im Spender: Abstand vom Rand (mm)", "graft.suture.donorMm", [0.3, 2]],
        ["num", "Ausstich im Wirt: Abstand vom Rand (mm)", "graft.suture.hostMm", [0.3, 2]],
        ["num", "Stichtiefe (% der Dicke)", "graft.suture.depthPct", [20, 98]],
        ["num", "Fadenspannung (g)", "graft.suture.tensionG", [0, 1.5]],
        ["num", "Schrägung je Stich (°)", "graft.suture.obliqueDeg", [0, 30]],
        ["num", "Kreuzstich: Spannung Faden 2 (% von Faden 1, 0 = gleich)", "graft.suture.thread2Pct", [0, 200]],
        ["num", "Streuung Stichlage (°)", "graft.suture.sdPosDeg", [0, 10]],
        ["num", "Streuung Abstand vom Rand (mm)", "graft.suture.sdLenMm", [0, 0.5]],
        ["num", "Streuung Stichtiefe (%-Punkte)", "graft.suture.sdDepthPct", [0, 30]],
        ["num", "Streuung Spannung (%, Einzelknüpfnähte)", "graft.suture.sdTensionPct", [0, 50]],
        ["num", "Zufallszahl (0 = jedes Mal neu)", "graft.suture.seed", [0, 9999]],
        ["note", "Jeder Stich zieht mit fester Fadenspannung; fortlaufende Fäden gleichen die Spannung aus. Stiche über der Mitte der Dicke erzeugen zusätzlich ein Moment an der Wunde. Für Nahtstudien 48 Meridiane (Reiter Auge, Numerik) wählen."],
        ["sec", "Hornhautödem"],
        ["chk", "aktiv", "edema.enable"],
        ["num", "Zunahme der Stromadicke (µm)", "edema.stromaUm", [0, 900]],
        ["chk", "Epithelödem (Mikrozysten)", "edema.epithelial"],
        ["chk", "ohne Augendruck (Organkultur) – für Descemet-Falten", "edema.organCulture"],
        ["note", "Das Stroma quillt, Kollagen und Matrix bleiben erhalten (verdünnt): die Hornhaut wird dicker, aber kaum steifer. Die Hinterfläche wird dabei kleiner, die Descemet-Membran gestaucht; über der kritischen Stauchung bilden sich Falten (Karte und Kennzahlen). Unter der Goldmann-Platte gibt das gequollene Gewebe in der Dicke nach: Goldmann misst trotz dickerer Hornhaut zu wenig, um so mehr, je höher der Druck (Modellannahme, abgestimmt an Neuburger 2013 und Kontadakis 2020). Die zentrale Dicke im Reiter Auge ist die Dicke vor dem Ödem."]
    ]]);

    tabs.push(["Eingriffe", [
        ["note", "Die Eingriffe sind kombinierbar und werden in klinischer Reihenfolge angewandt: refraktiver Eingriff, Relaxationsschnitte, Crosslinking, Nähte. Alle Kennzahlen zeigen vorher → nachher. Das Crosslinking steht im Reiter „Crosslinking“ auf der rechten Seite."],
        ["sec", "Refraktive Chirurgie (LASIK / PRK / SMILE)"],
        ["chk", "aktiv", "refractive.enable"],
        ["pop", "Verfahren", "refractive.kind", kinds],
        ["num", "Korrigierte Refraktion (dpt, myop)", "refractive.corrD", [-14, 0]],
        ["num", "Optische Zone (mm)", "refractive.ozMm", [5, 8]],
        ["sub", "Details: Flap und Kappe"],
        ["num", "Flapdicke LASIK (µm)", "refractive.flapUm", [80, 180]],
        ["num", "Flapdurchmesser (mm)", "refractive.flapMm", [7.5, 10]],
        ["num", "Kappendicke SMILE (µm)", "refractive.capUm", [100, 160]],
        ["note", "Nur zur Lehre: Abtrag mit Übergangszone, keine Planung. PTA ≥ 40 % gilt als Ektasierisiko – im Ergebnis-Reiter Verlauf prüfen."],
        ["sec", "Relaxationsschnitte (AK / LRI)"],
        ["chk", "aktiv", "incisions.enable"],
        ["num", "Radius der Schnitte (mm)", "incisions.radiusMm", [2.5, 5.5]],
        ["num", "Tiefe (% der Dicke)", "incisions.depthPct", [30, 95]],
        ["num", "Bogenlänge (°)", "incisions.arcDeg", [10, 120]],
        ["num", "Achse = steiler Meridian (°)", "incisions.axisDeg", [0, 180]],
        ["chk", "paarig (gegenüberliegend)", "incisions.paired"],
        ["sec", "Aufsteilende Kompressionsnähte"],
        ["chk", "aktiv", "sutures.enable"],
        ["num", "Meridian, der aufgesteilt wird (°)", "sutures.axisDeg", [0, 180]],
        ["num", "Nähte je Seite (Anzahl)", "sutures.count", [1, 6]],
        ["num", "Abstand der Nähte (°)", "sutures.spacingDeg", [5, 40]],
        ["num", "Einstich innen (mm)", "sutures.rInMm", [2, 5]],
        ["num", "Ausstich außen (mm)", "sutures.rOutMm", [3, 5.7]],
        ["num", "Verkürzung beim Knüpfen (µm)", "sutures.tightenUm", [0, 120]],
        ["chk", "paarig (gegenüberliegend)", "sutures.paired"]
    ]]);

    return tabs;
}
