# Viskoelastizität der Hornhaut – Literatur und Weg ins Modell

## Was die Literatur zeigt

### Zeitskalen

Die Hornhaut entspannt auf mehreren Zeitskalen. Für den Zwilling zählen zwei davon: Millisekunden beim Luftstoß und Sekunden bis Minuten bei Indentation, Applanation und Inflation.

**Millisekunden (Luftstoß).** Kling und Kollegen haben Corvis-Messungen mit einem axialsymmetrischen FE-Modell nachgerechnet, mit linear-viskoelastischem Stroma (Prony-Reihe mit einem Glied) und einem Feder-Dämpfer für das Auge in der Orbita [Kling 2014](https://doi.org/10.1371/journal.pone.0104904).

- **Gesundes Auge in vivo:** Relaxationszeit 10 ms, relativer Modul 0,3.
- **Vernetzte Schweinehornhaut:** 1,5 ms und 0,7.
- **Was die Viskosität bestimmt:** vor allem die Rückfederung nach dem Stoß (Hysterese in der Zeitkurve). Die maximale Eindellung hängt dagegen überwiegend vom elastischen Modul ab.
- **Orbita:** Sie trägt in vivo zusätzlich 0,11 mm zum Apexweg bei und hat ihre eigene Hysterese.

**Sekunden (Nanoindentation).** Frigelli und Kollegen haben die Indentationskurven von fünf Spenderhornhäuten mit einem Prony-Glied auf die hyperelastische Spannung angepasst, G(t) = 1 + g₁·e^(−t/τ₁) [Frigelli 2026](https://doi.org/10.1007/s10439-026-04236-0).

- **Vor CXL:** g₁ = 3,89, τ₁ = 29,3 s.
- **Nach CXL:** g₁ = 6,83, τ₁ = 10,2 s.
- **Folge:** Die hyperelastischen Parameter dieser Arbeit beschreiben damit das Gleichgewicht. Die Antwort unmittelbar nach dem Eindrücken wäre fast fünfmal steifer.
- **Grenze:** Die Autoren nennen ihr Modell selbst phänomenologisch, weil es poroelastische und viskoelastische Anteile nicht trennt.

**Sekunden bis Minuten (Inflation).** Whitford und Kollegen haben 36 Inflations- und 12 Scherversuche an Spenderhornhäuten (50–95 Jahre) mit zwei Laststeigerungen nachgerechnet [Whitford 2018](https://doi.org/10.1007/s10237-017-0942-2).

- **Ratenabhängigkeit:** Die Steifigkeit parallel zu den Lamellen verdoppelt sich ungefähr zwischen 0,5 und 5 %/min Dehnrate.
- **Prony-Reihe:** Es brauchte zwei Glieder; ihre Relaxationszeiten liegen zwischen 1,5 und 150 s.
- **Alter:** Anfangsanteil und Abklingrate der Viskosität nehmen mit dem Alter zu. Beim ältesten Kollektiv verschwindet das zweite Glied.

**Parameter bei Whitford (aus dem PDF, Abb. 3; Werte aus den Balken abgelesen, gerundet):**

| Alter | μ₁ (kPa) | γ₁ | β₁ | τ₁ (s) | β₂ | τ₂ (s) |
|---|---|---|---|---|---|---|
| 50–64 | ≈ 0,13·10⁻³ | ≈ 99 | ≈ 11·10³ | ≈ 58 | ≈ 9,8·10³ | ≈ 1,6 |
| 65–79 | ≈ 0,59·10⁻³ | ≈ 96 | ≈ 8,5·10³ | ≈ 90 | ≈ 5,6·10³ | ≈ 3,3 |
| 80–95 | ≈ 1,1·10⁻³ | ≈ 92 | ≈ 5,7·10³ | ≈ 155 | 0 | – |

Fest über alle Altersgruppen (Tab. 1): C₁₀ = 9 kPa, μ₂ = 3850 kPa, γ₂ = 7,42·10⁻⁶.

**Lesart:** Die Faktoren β liegen bei 10⁴, und die Gleichgewichtssteifigkeit μ₁ ist winzig. Die Steifigkeit in den Versuchen von 1–10 min stammt also fast ganz aus den Relaxationsgliedern. Im Gleichgewicht (t → ∞) wäre die Hornhaut um Größenordnungen weicher.

Das ist für ein Auge, das Jahre unter Druck steht, nicht plausibel. Vermutlich ist das Gleichgewicht aus Rampen von wenigen Minuten nicht bestimmbar. Für den Zwilling taugen deshalb nur die Relaxationszeiten (1,6–3,3 s und 58–155 s, steigend mit dem Alter) und die relative Ratenabhängigkeit (Steifigkeit etwa ×2 von 0,5 auf 5 %/min), nicht die absoluten Werte.

Für den Luftstoß (20–30 ms) sind beide Glieder eingefroren; die Autoren schreiben selbst, dass die Gültigkeit bei den Dehnraten der berührungslosen Tonometrie erst geprüft werden müsse.

Passend dazu war die Hysterese im Inflationsversuch bei schneller Belastung größer und nahm mit dem Alter ab [Elsheikh 2008](https://doi.org/10.1080/02713680701882519) (not read in full).

### Mechanismus und Formulierung

Whitford setzt die Viskosität nur auf die Faserspannung, nach dem Schema mit inneren Variablen von Holzapfel und Gasser. Für jede Relaxationszeit wird eine Nichtgleichgewichtsspannung Q_α mitgeführt und je Zeitschritt rekursiv fortgeschrieben, mit Faktor β_α und exp(−Δt/2τ_α). Die Matrix bleibt elastisch, weil sie zwei bis drei Größenordnungen weicher ist als die Lamellen. Das lässt sich direkt auf Faserfamilien je Schicht übertragen.

Diese quasilineare Form hat eine bekannte Grenze. An Rinderhornhaut hängt das Kriechen stark von der Haltespannung ab. Nguyen und Kollegen beschreiben das deshalb mit einer voll nichtlinearen Viskosität auf Faserebene, nicht quasilinear [Nguyen 2008](https://doi.org/10.1115/1.2947399) (not read in full).

Auch quer zu den Lamellen ist die Hornhaut viskoelastisch: Speichermodul 2–8 kPa, Verlustmodul 0,3–1,2 kPa in Torsion [Hatami-Marbini 2014](https://doi.org/10.1016/j.jbiomech.2013.11.019) (not read in full). Unter physiologischem Druck lagen Speicher- und Verlustmodul bei der oszillierenden Nanoindentation bei 86 bzw. 12,5 kPa (15 mmHg), also bei einem Verlustwinkel um 0,15; beide stiegen bis 60 mmHg etwa linear an [Kazaili 2019](https://doi.org/10.1016/j.jmbbm.2019.103375) (not read in full).

### Was schon modelliert wurde

**Luftstoßmodelle.** Kling 2014 ist das einzige gefundene FE-Modell, das viskoelastische Parameter aus Corvis-Kurven zurückrechnet. Es war linear, isotrop und axialsymmetrisch.

- Ariza-Gracia und Kollegen fanden, dass die Vorderfläche beim Luftstoß gestaucht wird, die vorderen Fasern also nicht mittragen [Ariza-Gracia 2015](https://doi.org/10.1371/journal.pone.0121486) (not read in full). Ein Luftstoß allein trenne Membran- und Biegeverhalten deshalb nicht.
- Montanino und Kollegen zeigten, wie wichtig das Kammerwasser als Fluid ist [Montanino 2019](https://doi.org/10.1016/j.jmbbm.2019.02.030) (not read in full).
- Ob die Corvis-Kurve überhaupt Viskosität messbar macht, untersuchen Abass und Kollegen [Abass 2020](https://doi.org/10.3928/1081597X-20200212-04) (not read in full; in PubMed ohne Abstract).

**Hysterese des ORA.** Ein Drei-Element-Modell zeigt, dass die Hysterese nicht monoton von der Viskosität abhängt. Niedrige Hysterese kann deshalb steife oder weiche Hornhäute bedeuten [Glass 2008](https://doi.org/10.1167/iovs.07-1321) (not read in full).

**CXL.** CXL ändert beide Anteile. In Relaxationsversuchen verschob weniger Sauerstoff oder UV-Energie die Prony-Moduln unterschiedlich [Kling 2015](https://doi.org/10.3928/1081597X-20151111-08) (not read in full). Bei Frigelli 2026 stieg g₁ nach CXL von 3,89 auf 6,83, und τ₁ sank.

### Offene Widersprüche

Bei Millisekunden-Belastung liegt der viskose Anteil in vivo bei etwa 30 % [Kling 2014](https://doi.org/10.1371/journal.pone.0104904). Die Nanoindentation ex vivo ergibt im Sekundenbereich einen fast fünffachen Sofortmodul [Frigelli 2026](https://doi.org/10.1007/s10439-026-04236-0).

Beides kann zugleich stimmen, wenn das langsame Glied bei 30 s im Luftstoß schon voll „eingefroren“ ist und das Gleichgewicht weicher liegt, als statische Kalibrierungen annehmen. Es kann aber ebenso an Ex-vivo-Hydratation und Poroelastizität bei der Indentation liegen. Kein gefundener Datensatz misst beide Zeitskalen an derselben Hornhaut.

## Weg in den Zwilling

1. **Formulierung.** Innere Variable Q_α je Element, Schicht und Faserfamilie auf die HGO-Faserspannung, nach Holzapfel–Gasser/Whitford. Die Fortschreibung ist rekursiv und braucht kein Faltungsintegral. Die bisherigen Parameter (k₁, k₂, μ) gelten als Gleichgewicht; Vorspannung und alle quasistatischen Rechnungen bleiben damit unverändert (Q = 0 im belasteten Ausgangszustand, wie bei Whitford).
2. **Zwei Glieder.**
   - schnell: τ = 10 ms, β ≈ 0,43, entspricht dem relativen Modul 0,3 nach Kling 2014; für Corvis.
   - langsam: τ = 29 s, g₁ = 3,89 nach Frigelli 2026; für Nanoindentation, Applanationsdauer und Inflation. Prüfstein: die etwa doppelte Steifigkeit bei 5 statt 0,5 %/min nach Whitford 2018. Die Relaxationszeiten dort (τ₁ 58–155 s, τ₂ 1,6–3,3 s) setzen den Rahmen; ein Altersgang wie bei Whitford (τ wächst mit dem Alter) ist möglich.
   - Beide sind Modellannahmen und einstellbar.
3. **CXL.** Im vernetzten Gewebe g₁ ×1,76 und τ₁ ×0,35 (Frigelli 2026, Tab. 1); das schnelle Glied als Annahme nach Kling 2014 (vernetzt: kürzer, höherer Anteil).
4. **Gleichgewichtsrechnung.** Im impliziten Newmark-Schritt wird die Fasertangente mit (1 + β·e^(−Δt/2τ)) skaliert; die numerische Tangente erfasst das automatisch. Q wird nach jedem konvergierten Schritt fortgeschrieben. Die heutige pauschale Knotendämpfung (DampNsMm3) wird auf die Orbita-Dämpfung reduziert.
5. **Neue Prüfungen.**
   - Corvis: A2-Zeit, Rückfederung und Restdeformation nach dem Stoß.
   - Nanoindentation: Kriechen C_IT aus dem Modell statt aus der Ersatzformel, vor und nach CXL.
   - Inflation: zwei Laststeigerungen 0,5 und 5 %/min, Steifigkeit etwa doppelt (Whitford 2018).
   - Danach Neukalibrierung von Luftstoß, IOPnct und bIOP.
