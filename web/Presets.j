/*
 * Copyright © 2026 Prof. Dr. Daniel Böhringer, Klinik für Augenheilkunde, Universitätsklinikum Freiburg.
 * Alle Rechte vorbehalten. Nur für Forschung sowie Aus- und Weiterbildung, kein Medizinprodukt.
 */

/*
 * Presets.j – klinische Beispielfälle (verändern eine frische Standardkonfiguration).
 */

function AZPresets()
{
    function kc(c, st) { c.keratoconus.enable = true; c.keratoconus.stage = st; }
    return [
        ["Gesundes Auge (Standard)", function(c) { }],
        ["Dünne Hornhaut 470 µm (Augendruck)", function(c) { c.eye.cctUm = 470; }],
        ["Dicke Hornhaut 620 µm (Augendruck)", function(c) { c.eye.cctUm = 620; }],
        ["Keratokonus Stadium 2, unbehandelt (Verlauf 5 J.)", function(c) { kc(c, 2); c.progression.enable = true; }],
        ["Keratokonus Stadium 2 + Dresden-CXL (Verlauf 5 J.)", function(c) { kc(c, 2); c.cxl.enable = true; c.progression.enable = true; }],
        ["Keratokonus + CXL: Corvis vor/nach", function(c) { kc(c, 2.5); c.cxl.enable = true; }],
        ["Keratokonus + ELZA-PACE (wie Frigelli 2026)", function(c) { kc(c, 2.5); c.keratoconus.alpha = 2.36; c.eye.ageY = 36; c.eye.kMeanD = 45; c.eye.cylD = 1.5; c.cxl.enable = true; c.cxl.protocol = "elza"; }],
        ["Exzentrischer Konus: Standard-CXL 9 mW zentriert (IOVS 2025)", function(c) { kc(c, 2.6); c.keratoconus.alpha = 2.33; c.keratoconus.yMm = -2; c.eye.ageY = 28; c.cxl.enable = true; c.cxl.protocol = "acc9"; c.cxl.centerOnCone = false; c.measure.gat = false; c.measure.corvis = false; c.measure.ni = false; }],
        ["Exzentrischer Konus: ELZA-PACE auf dem Konus (IOVS 2025)", function(c) { kc(c, 2.6); c.keratoconus.alpha = 2.33; c.keratoconus.yMm = -2; c.eye.ageY = 28; c.cxl.enable = true; c.cxl.protocol = "elza"; c.measure.gat = false; c.measure.corvis = false; c.measure.ni = false; }],
        ["Keratokonus + beschleunigtes CXL 30 mW/cm²", function(c) { kc(c, 2.5); c.cxl.enable = true; c.cxl.protocol = "acc30"; }],
        ["Keratokonus + CXL mit Riboflavin-Dextran", function(c) { kc(c, 2.5); c.cxl.enable = true; c.cxl.protocol = "dextran"; }],
        ["LASIK −4 dpt, PTA < 40 % (Verlauf 5 J.)", function(c) { c.refractive.enable = true; c.refractive.corrD = -4; c.progression.enable = true; }],
        ["LASIK −10 dpt, PTA > 40 %: Keratektasie (Verlauf 5 J.)", function(c) { c.refractive.enable = true; c.refractive.corrD = -10; c.progression.enable = true; }],
        ["PRK −6 dpt", function(c) { c.refractive.enable = true; c.refractive.kind = "prk"; }],
        ["SMILE −6 dpt", function(c) { c.refractive.enable = true; c.refractive.kind = "smile"; }],
        ["Astigmatismus 2,5 dpt + Relaxationsschnitte", function(c) { c.eye.cylD = 2.5; c.eye.cylAxisDeg = 90; c.incisions.enable = true; }],
        ["Relaxationsschnitte: Druckreihe 10–40 mmHg (dann „Druckreihe rechnen“)", function(c) { c.eye.cylD = 2.5; c.eye.cylAxisDeg = 90; c.incisions.enable = true; c.series.fromMmHg = 10; c.series.toMmHg = 40; c.series.mode = "load"; c.measure.gat = false; c.measure.corvis = false; c.measure.ni = false; }],
        ["Astigmatismus 2,5 dpt + Kompressionsnähte (flacher Meridian)", function(c) { c.eye.cylD = 2.5; c.eye.cylAxisDeg = 90; c.sutures.enable = true; c.sutures.axisDeg = 0; }],
        ["Hornhautödem: Stroma +150 µm, Goldmann", function(c) { c.eye.ageY = 70; c.edema.enable = true; c.edema.stromaUm = 150; c.measure.corvis = false; c.measure.ni = false; }],
        ["Hornhautödem: Goldmann-Druckreihe 10–40 mmHg (dann „Druckreihe rechnen“)", function(c) { c.eye.ageY = 70; c.edema.enable = true; c.edema.stromaUm = 150; c.measure.corvis = false; c.measure.ni = false; c.series.fromMmHg = 10; c.series.toMmHg = 40; c.series.mode = "rebuild"; }],
        ["Organkultur: Hornhaut ≈ 1190 µm ohne Augendruck – Descemet-Falten", function(c) { c.eye.ageY = 75; c.edema.enable = true; c.edema.stromaUm = 650; c.edema.organCulture = true; c.measure.gat = false; c.measure.corvis = false; c.measure.ni = false; }],
        ["Hornhautbank: Quellen und Entquellen nach Wolf 2009 (Pumpe ausgefallen)", function(c) { c.eye.ageY = 70; c.culture.enable = true; c.culture.daysI = 19; c.culture.startIIUm = 1194; c.culture.foldsAbsorb = false; c.measure.gat = false; c.measure.corvis = false; c.measure.ni = false; }],
        ["Hornhautbank: dasselbe mit arbeitender Endothelpumpe (≈ 620 µm im Medium I)", function(c) { c.eye.ageY = 70; c.culture.enable = true; c.culture.daysI = 19; c.culture.pumpKPa = 4.9; c.measure.gat = false; c.measure.corvis = false; c.measure.ni = false; }],
        ["Hornhautbank: Zelltod an Falten auf Zellebene, mit 1-mm-Verletzung", function(c) { c.eye.ageY = 70; c.culture.enable = true; c.culture.daysI = 19; c.culture.pumpKPa = 4.9; c.culture.cells = true; c.culture.woundMm = 1; c.measure.gat = false; c.measure.corvis = false; c.measure.ni = false; }],
        ["Dünne Hornhaut 340 µm: Dresden-CXL ohne Quellung (Endothel)", function(c) { kc(c, 3); c.eye.cctUm = 390; c.cxl.enable = true; c.measure.corvis = false; c.measure.ni = false; }],
        ["Dünne Hornhaut 340 µm: auf 420 µm gequollen (hypoosmolares Riboflavin)", function(c) { kc(c, 3); c.eye.cctUm = 390; c.cxl.enable = true; c.cxl.swellToUm = 420; c.measure.corvis = false; c.measure.ni = false; }],
        ["Sehr dünne Hornhaut 260 µm ohne Quellung: Lücke im Endothel, Zellen wandern ein", function(c) { kc(c, 3); c.eye.cctUm = 310; c.cxl.enable = true; c.measure.corvis = false; c.measure.ni = false; }],
        ["Dünne Hornhaut 340 µm: sub400 ohne Quellung (3 mW/cm², 23 min)", function(c) { kc(c, 3); c.eye.cctUm = 390; c.cxl.enable = true; c.cxl.minutes = 23; c.measure.corvis = false; c.measure.ni = false; }],
        ["PKP mit Restkonus: Rezidiv am Transplantatrand (10 J.)", function(c) { c.graft.enable = true; c.keratoconus.stage = 3; c.keratoconus.xMm = 0; c.keratoconus.yMm = -3.6; c.keratoconus.widthMm = 1.2; c.progression.enable = true; c.progression.years = 10; }],
        ["PKP 7,5 mm: Kardinalnähte 3 und 4 um 0,1 mm verdreht (horizontale Torsion)", function(c) { c.graft.enable = true; c.graft.hostKc = false; c.graft.card3Deg = 1.5; c.graft.card4Deg = 1.5; c.measure.corvis = false; c.measure.ni = false; }],
        ["PKP 7,5 mm: ganzes Transplantat um 3° verdreht (kein Zylinder)", function(c) { c.graft.enable = true; c.graft.hostKc = false; c.graft.twistDeg = 3; c.measure.corvis = false; c.measure.ni = false; }],
        ["PKP 6,5 mm: doppelt fortlaufende Naht mit kleinen Asymmetrien", function(c) { c.graft.enable = true; c.graft.hostKc = false; c.graft.diamMm = 6.5; c.eye.cylD = 0; c.numerics.meridians = 48; c.graft.suture.kind = "double"; c.graft.suture.sdPosDeg = 2; c.graft.suture.sdLenMm = 0.1; c.graft.suture.sdDepthPct = 10; c.measure.corvis = false; c.measure.ni = false; }],
        ["PKP 7,5 mm: ovale Empfängeröffnung 0,2 mm (Motortrepan)", function(c) { c.graft.enable = true; c.graft.hostKc = false; c.eye.cylD = 0; c.graft.hostOvalMm = 0.2; c.graft.hostOvalAxDeg = 0; c.measure.corvis = false; c.measure.ni = false; }],
        ["Femto-PKP 8,0 mm Tophat: 2 Uhrzeiten mit der Schere nachgeschnitten", function(c) { c.graft.enable = true; c.graft.hostKc = false; c.graft.diamMm = 8.0; c.eye.cylD = 0; c.graft.femto.profile = "tophat"; c.graft.femto.postMm = 9.0; c.graft.femto.manualDeg = 60; c.graft.femto.manualPosDeg = 90; c.graft.femto.manualGapMm = 0.1; c.measure.corvis = false; c.measure.ni = false; }],
        ["Femto-PKP 8,0 mm Tophat: Andocken an 3 dpt Astigmatismus (plane Applanation)", function(c) { c.graft.enable = true; c.graft.hostKc = false; c.graft.diamMm = 8.0; c.eye.cylD = 0; c.graft.femto.profile = "tophat"; c.graft.femto.postMm = 9.0; c.graft.femto.applanation = "flat"; c.graft.femto.dockCylD = 3; c.graft.femto.dockAxDeg = 90; c.graft.femto.distortPct = 100; c.measure.corvis = false; c.measure.ni = false; }],
        ["PKP 7,5 mm: Spender von endothelial gestanzt, Empfänger mechanisch (Schnittwinkel −5°/+5°)", function(c) { c.graft.enable = true; c.graft.hostKc = false; c.eye.cylD = 0; c.graft.donorCutDeg = -5; c.graft.hostCutDeg = 5; c.measure.corvis = false; c.measure.ni = false; }],
        ["PKP mit Restkonus + CXL des Wirtsrands (10 J.)", function(c) { c.graft.enable = true; c.keratoconus.stage = 3; c.keratoconus.xMm = 0; c.keratoconus.yMm = -3.6; c.keratoconus.widthMm = 1.2; c.cxl.enable = true; c.cxl.zoneMm = 6; c.progression.enable = true; c.progression.years = 10; }]
    ];
}
