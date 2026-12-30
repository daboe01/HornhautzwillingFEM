/*
 * Copyright © 2026 Prof. Dr. Daniel Böhringer, Klinik für Augenheilkunde, Universitätsklinikum Freiburg.
 * Alle Rechte vorbehalten. Nur für Forschung sowie Aus- und Weiterbildung, kein Medizinprodukt.
 */

/*
 * Endothelfoto.j – Foto laden, Zellmitten anklicken, Zustand gemäß Zellmodell anzeigen.
 * Das Foto bleibt im Browser; an den Server gehen nur die Koordinaten der Punkte.
 */

var AZEndoColors = { normal: "rgba(42,120,214,.28)", versetzt: "rgba(214,60,50,.42)", gross: "rgba(240,180,20,.45)", rand: "rgba(0,0,0,0)" };

function AZEndoView(host, useDensity)
{
    // vorab vereinbart: Objective-J zieht geschachtelte Funktionen nicht nach vorn
    var reset = null, stale = null, size = null, fit = null, toImg = null, spacing = null, setMode = null, startProbe = null, probeHint = null, probeClick = null, scaleFromBar = null, undo = null, draw = null, info = null, evaluate = null;
    var S = { img: null, cells: null, w: 0, h: 0, pts: [], um: 0, click: 0, mode: "zelle", z: 1, x: 0, y: 0, bar: [], probe: null, res: null, seq: 0 };
    var root = document.createElement("div");
    root.id = "az-endo";
    root.style.cssText = "position:absolute;inset:0;display:flex;flex-direction:column;background:#fff;color:#222;font:12px/1.45 Helvetica,Arial,sans-serif;user-select:none;-webkit-user-select:none;cursor:default";
    var el = function(tag, parent, css, text) { var e = document.createElement(tag); if (css) e.style.cssText = css; if (text) e.textContent = text; parent.appendChild(e); return e; };
    var bar = el("div", root, "display:flex;flex-wrap:wrap;gap:6px 8px;align-items:center;padding:8px 10px;border-bottom:1px solid #ddd;background:#f6f8fb");
    var hint = el("div", root, "padding:5px 10px;color:#4a6785;border-bottom:1px solid #eee;min-height:18px");
    var body = el("div", root, "flex:1;display:flex;min-height:0");
    var stage = el("div", body, "flex:1;position:relative;min-width:0;overflow:hidden;background:#e9ecf0");
    var side = el("div", body, "width:340px;flex:none;overflow:auto;padding:10px 14px;border-left:1px solid #ddd;user-select:text;-webkit-user-select:text");
    var cv = el("canvas", stage, "position:absolute;left:0;top:0;width:100%;height:100%;cursor:crosshair");
    var button = function(t, f, title) { var b = el("button", bar, "font:inherit;padding:3px 9px", t); b.onclick = f; if (title) b.title = title; return b; };

    button("Foto laden …", function()
    {
        AZPickFile("image/*", "url", function(d)
        {
            var i = new Image();
            i.onload = function() { reset(); S.img = i; S.w = i.naturalWidth; S.h = i.naturalHeight; fit(); setMode("zelle"); };
            i.onerror = function() { hint.textContent = "Dieses Bild kann der Browser nicht anzeigen. Bitte als PNG oder JPEG speichern."; };
            i.src = d;
        });
    });
    var ex = el("select", bar, "font:inherit");
    [["", "Beispiel …"], ["eingerastet", "Beispiel: eingerastet"], ["fliessend", "Beispiel: fließend"], ["bewegung", "Beispiel: frischer Verlust"]].forEach(function(o) { var x = el("option", ex, "", o[1]); x.value = o[0]; });
    ex.onchange = function()
    {
        var k = ex.value;
        ex.value = "";
        if (!k) return;
        hint.textContent = "Beispiel wird gerechnet …";
        fetch("api/endothel/beispiel?zustand=" + k).then(function(r) { return r.json(); }).then(function(j)
        {
            if (j.error) { hint.textContent = j.error; return; }
            reset();
            S.cells = j.cells; S.w = j.width; S.h = j.height; S.pts = j.points; S.um = j.umPerPx; S.click = j.clickPx;
            um.value = AZFmt(S.um, 3);
            fit();
            setMode("zelle");
            evaluate();
        });
    };
    var modes = {};
    var modeButton = function(k, t, title) { modes[k] = button(t, function() { setMode(k); }, title); };
    modeButton("zelle", "Zellen anklicken");
    modeButton("mass", "Maßstab setzen", "Zwei Punkte bekannten Abstands anklicken, z. B. die Enden des Maßstabsbalkens");
    modeButton("probe", "Klickfehler messen", "Zwölf Zellen ein zweites Mal anklicken");
    button("Letzten Punkt löschen", function() { undo(); }, "auch: Taste Z");
    button("Punkte speichern", function()
    {
        if (!S.pts.length) return;
        var b = new Blob(["x_px;y_px\n" + S.pts.map(function(p) { return p[0].toFixed(2) + ";" + p[1].toFixed(2); }).join("\n") + "\n"], { type: "text/csv" }), a = document.createElement("a");
        a.href = URL.createObjectURL(b); a.download = "zellmitten.csv"; document.body.appendChild(a); a.click();
        setTimeout(function() { document.body.removeChild(a); }, 100);
    }, "CSV mit x_px;y_px, Ursprung links oben");
    button("Punkte laden", function()
    {
        AZPickFile(".csv,.txt,text/csv", "text", function(t)
        {
            var P = [];
            t.split(/\r?\n/).forEach(function(l) { var v = (l.indexOf(";") >= 0 ? l.replace(/,/g, ".").split(";") : l.split(/[,\t]/)).map(function(s) { return parseFloat(s); }); if (v.length >= 2 && !isNaN(v[0]) && !isNaN(v[1])) P.push([v[0], v[1]]); });
            if (!P.length) { hint.textContent = "In der Datei stehen keine Punkte (erwartet: x_px;y_px)."; return; }
            S.pts = P; stale();
            if (!S.img)
            {
                S.cells = null;
                S.w = Math.max.apply(null, P.map(function(p) { return p[0]; })) * 1.03; S.h = Math.max.apply(null, P.map(function(p) { return p[1]; })) * 1.03;
                fit();
            }
            draw();
        });
    }, "CSV mit x_px;y_px, z. B. aus einer automatischen Erkennung");
    var go = button("Auswerten", function() { evaluate(); });
    go.style.fontWeight = "bold";

    var mrow = el("div", bar, "display:flex;gap:6px;align-items:center;margin-left:auto");
    el("span", mrow, "", "µm je Bildpunkt");
    var um = el("input", mrow, "font:inherit;width:58px;text-align:right");
    um.placeholder = "unbekannt";
    um.onchange = function() { var v = parseFloat(um.value.replace(",", ".")); S.um = v > 0 ? v : 0; um.value = S.um ? AZFmt(S.um, 3) : ""; stale(); draw(); };

    var lenRow = el("div", mrow, "display:none;gap:6px;align-items:center");
    el("span", lenRow, "", "Länge der Strecke (µm)");
    var len = el("input", lenRow, "font:inherit;width:58px;text-align:right");
    len.value = "100";
    len.oninput = function() { scaleFromBar(); };

    reset = function() { S.img = S.cells = S.res = S.probe = null; S.pts = []; S.bar = []; S.um = 0; S.click = 0; um.value = ""; S.seq++; info(); };
    stale = function() { S.res = null; S.seq++; info(); };
    size = function() { var r = stage.getBoundingClientRect(), d = window.devicePixelRatio || 1; cv.width = Math.max(1, r.width * d); cv.height = Math.max(1, r.height * d); return { w: r.width, h: r.height, d: d }; };
    fit = function() { var r = size(); S.z = S.w ? Math.min(r.w / S.w, r.h / S.h) * 0.97 : 1; S.x = (r.w - S.w * S.z) / 2; S.y = (r.h - S.h * S.z) / 2; draw(); };
    toImg = function(e) { var r = cv.getBoundingClientRect(); return [(e.clientX - r.left - S.x) / S.z, (e.clientY - r.top - S.y) / S.z]; };

    // mittlerer Abstand zur nächsten Zelle, grob aus Punktzahl und Fläche
    spacing = function()
    {
        if (S.pts.length < 2) return 0;
        var d = S.pts.slice(-40).map(function(p) { return Math.min.apply(null, S.pts.map(function(q) { return q === p ? 1e9 : Math.hypot(p[0] - q[0], p[1] - q[1]); })); }).sort(function(a, b) { return a - b; });
        return d[d.length >> 1];
    };

    setMode = function(m)
    {
        if (m === "probe" && !startProbe()) m = "zelle";
        if (m !== "probe") S.probe = null;
        if (m === "mass") S.bar = [];
        S.mode = m;
        for (var k in modes) { modes[k].style.background = k === m ? "#1b3a5c" : ""; modes[k].style.color = k === m ? "#fff" : ""; }
        lenRow.style.display = m === "mass" ? "flex" : "none";
        if (m === "zelle" && S.w) hint.textContent = "Mitte jeder Zelle anklicken, lückenlos in einer möglichst runden Fläche, am besten 100 Zellen. Rechtsklick löscht, Mausrad vergrößert, Ziehen verschiebt.";
        else if (m === "mass") hint.textContent = "Zwei Punkte bekannten Abstands anklicken und rechts die Länge eintragen.";
        else if (!S.w) hint.textContent = "Endothelfoto laden (Spiegelmikroskop oder Hornhautbank) oder ein Beispiel wählen. Das Foto bleibt in diesem Browser.";
        draw();
    };

    startProbe = function()
    {
        if (S.pts.length < 40) { hint.textContent = "Erst mindestens 40 Zellen anklicken."; return false; }
        var s = spacing(), id = S.pts.map(function(p, i) { return i; }).sort(function() { return Math.random() - 0.5; }).slice(0, 12);
        // der Suchkreis sitzt absichtlich nicht genau auf dem alten Punkt
        S.probe = { id: id, k: 0, d: [], s: s, c: id.map(function(i) { return [S.pts[i][0] + (Math.random() - 0.5) * 0.5 * s, S.pts[i][1] + (Math.random() - 0.5) * 0.5 * s]; }) };
        probeHint();
        return true;
    };
    probeHint = function() { hint.textContent = "Klickfehler: Mitte der eingekreisten Zelle noch einmal anklicken (" + (S.probe.k + 1) + " von 12)."; };
    probeClick = function(p)
    {
        var P = S.probe, q = S.pts[P.id[P.k]], d = Math.hypot(p[0] - q[0], p[1] - q[1]);
        if (d > 0.8 * P.s) { hint.textContent = "Das war eine andere Zelle. Bitte die Mitte der eingekreisten Zelle anklicken."; return; }
        P.d.push(d * d);
        if (++P.k < 12) { probeHint(); draw(); return; }
        S.click = Math.max(Math.sqrt(P.d.reduce(function(a, b) { return a + b; }, 0) / 12 / 4), 1e-3 * P.s); // Differenz zweier Klicks in zwei Achsen
        stale();
        setMode("zelle");
        hint.textContent = "Klickfehler gemessen: " + AZFmt(S.click, 2) + " Bildpunkte, etwa " + AZFmt(100 * S.click / P.s, 0) + " % des Zellabstands.";
    };
    scaleFromBar = function()
    {
        var L = parseFloat(len.value.replace(",", "."));
        if (S.bar.length < 2 || !(L > 0)) return;
        var d = Math.hypot(S.bar[0][0] - S.bar[1][0], S.bar[0][1] - S.bar[1][1]);
        if (d < 2) return;
        S.um = L / d;
        um.value = AZFmt(S.um, 3);
        stale();
        draw();
    };
    undo = function() { if (S.pts.length) { S.pts.pop(); stale(); draw(); } };

    draw = function()
    {
        var r = size(), g = cv.getContext("2d");
        g.setTransform(r.d, 0, 0, r.d, 0, 0);
        g.clearRect(0, 0, r.w, r.h);
        if (!S.w) return;
        g.translate(S.x, S.y);
        g.scale(S.z, S.z);
        var path = function(p) { g.beginPath(); p.forEach(function(v, i) { if (i) g.lineTo(v[0], v[1]); else g.moveTo(v[0], v[1]); }); g.closePath(); };
        if (S.img) g.drawImage(S.img, 0, 0);
        else
        {
            g.save();
            g.beginPath(); g.rect(0, 0, S.w, S.h); g.clip();
            g.fillStyle = "#c9ced4"; g.fillRect(0, 0, S.w, S.h);
            if (S.cells) { g.strokeStyle = "#4b5560"; g.lineWidth = 4; S.cells.forEach(function(p) { path(p); g.stroke(); }); }
            g.restore();
        }
        if (S.res && !S.probe)
        {
            g.lineWidth = 1.2 / S.z;
            S.res.cells.forEach(function(c) { if (!c.poly || c["class"] === "rand") return; path(c.poly); g.fillStyle = AZEndoColors[c["class"]]; g.fill(); g.strokeStyle = "rgba(255,255,255,.9)"; g.stroke(); });
        }
        if (S.probe)
        {
            var c = S.probe.c[S.probe.k];
            g.strokeStyle = "#e0372b"; g.lineWidth = 2.5 / S.z;
            g.beginPath(); g.arc(c[0], c[1], 1.1 * S.probe.s, 0, 7); g.stroke();
        }
        else
        {
            g.fillStyle = "#e0372b"; g.strokeStyle = "#fff"; g.lineWidth = 1 / S.z;
            S.pts.forEach(function(p) { g.beginPath(); g.arc(p[0], p[1], 3 / S.z, 0, 7); g.fill(); g.stroke(); });
        }
        if (S.mode === "mass" && S.bar.length)
        {
            g.strokeStyle = g.fillStyle = "#0a8f3c"; g.lineWidth = 2.5 / S.z;
            g.beginPath(); S.bar.forEach(function(p, i) { if (i) g.lineTo(p[0], p[1]); else g.moveTo(p[0], p[1]); }); g.stroke();
            S.bar.forEach(function(p) { g.beginPath(); g.arc(p[0], p[1], 4 / S.z, 0, 7); g.fill(); });
        }
    };

    info = function(err)
    {
        side.textContent = "";
        el("div", side, "font-weight:bold;font-size:14px;color:#1b3a5c", "Endothel gemäß Zellmodell");
        el("div", side, "margin:4px 0 8px", S.pts.length + " Zellen angeklickt" + (S.click ? ", Klickfehler gemessen" : ""));
        if (err) { el("div", side, "color:#c0392b", err); return; }
        var r = S.res;
        if (!r)
        {
            el("div", side, "color:#666", "Beurteilt wird, ob das Mosaik fließend (ausgeglichen), eingerastet (in Ruhe) oder noch in Bewegung ist. Dafür vergleicht das Programm die Zellform mit Mosaiken des Zellmodells in bekanntem Zustand. Der Maßstab ist nur für die Dichte nötig.");
            return;
        }
        var col = { fliessend: "#1f6fc4", eingerastet: "#2b7a3f", bewegung: "#b8461c", ausgeglichen: "#1b6b78", unklar: "#7a6a00", fremd: "#666" }[r.state];
        el("div", side, "font-size:15px;font-weight:bold;line-height:1.3;color:#fff;background:" + col + ";padding:8px 10px;border-radius:5px", r.title);
        var w = r.weights.map(function(v) { return v > 0.99 ? "> 99" : (v < 0.01 ? "< 1" : AZFmt(100 * v, 0)); });
        if (r.state !== "fremd")
            el("div", side, "margin:8px 0;color:#444", "Passung unter den drei Modellzuständen: fließend " + w[0] + " %, eingerastet " + w[1] + " %, in Bewegung " + w[2] + " %");
        r.text.forEach(function(t) { el("div", side, "margin:8px 0", t); });
        var t = el("table", side, "border-collapse:collapse;margin:10px 0;width:100%;font-size:11px");
        [["", "Foto", "fließend", "ein\u00adgerastet", "in Be\u00adwegung"]].concat(r.table).forEach(function(z, i)
        {
            var tr = el("tr", t);
            z.forEach(function(c, k) { el(i ? "td" : "th", tr, "border-bottom:1px solid #ddd;padding:3px 4px;text-align:" + (k ? "right" : "left") + (k === 1 ? ";font-weight:bold" : ""), c); });
        });
        el("div", side, "color:#666", r.used + " von " + r.n + " Zellen liegen ganz im Inneren und zählen mit. Blau: ausgewertet, rot: weit neben dem Schwerpunkt, gelb: auffallend groß.");
        r.warnings.forEach(function(x) { el("div", side, "margin:6px 0;color:#9a5b00", "⚠ " + x); });
        if (r.density > 0 && useDensity)
        {
            var b = el("button", side, "font:inherit;padding:4px 10px;margin-top:8px", "Dichte für Crosslinking und Organkultur übernehmen");
            b.onclick = function() { useDensity(Math.round(r.density / 10) * 10); };
        }
        el("div", side, "color:#666;margin-top:12px;border-top:1px solid #ddd;padding-top:8px", "Forschung und Lehre, kein Befund. Ein einzelnes Foto zeigt keine Bewegung; die Aussage ist ein Vergleich der Zellform mit dem Modell. Ein Abgleich mit dem wirklichen Zustand echter Hornhäute fehlt.");
    };

    evaluate = function()
    {
        var id = ++S.seq;
        S.res = null;
        side.textContent = "Rechnet … (kurz nach dem Programmstart bis zu einer Minute)";
        fetch("api/endothel", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ points: S.pts, umPerPx: S.um, clickPx: S.click }) })
            .then(function(r) { return r.json(); })
            .then(function(j) { if (id !== S.seq) return; if (j.error) { info(j.error); return; } S.res = j; info(); draw(); }, function(e) { if (id === S.seq) info("Server nicht erreichbar: " + e); });
    };

    var drag = null;
    cv.addEventListener("mousedown", function(e) { if (S.w && e.button === 0) drag = { x: e.clientX, y: e.clientY, ox: S.x, oy: S.y, on: false }; });
    cv.addEventListener("mousemove", function(e)
    {
        if (!drag) return;
        if (!(e.buttons & 1)) { drag = null; return; }
        if (!drag.on && Math.hypot(e.clientX - drag.x, e.clientY - drag.y) < 5) return;
        drag.on = true;
        S.x = drag.ox + e.clientX - drag.x; S.y = drag.oy + e.clientY - drag.y;
        draw();
    });
    cv.addEventListener("mouseup", function(e)
    {
        var d = drag;
        drag = null;
        if (!d || d.on) return;
        var p = toImg(e);
        if (p[0] < 0 || p[1] < 0 || p[0] > S.w || p[1] > S.h) return;
        if (S.mode === "probe") { probeClick(p); return; }
        if (S.mode === "mass") { if (S.bar.length > 1) S.bar = []; S.bar.push(p); scaleFromBar(); draw(); return; }
        S.pts.push(p);
        stale();
        draw();
    });
    cv.addEventListener("contextmenu", function(e)
    {
        e.preventDefault();
        if (S.mode !== "zelle" || !S.pts.length) return;
        var p = toImg(e), b = -1, m = 1e9;
        S.pts.forEach(function(q, i) { var d = Math.hypot(p[0] - q[0], p[1] - q[1]); if (d < m) { m = d; b = i; } });
        if (m * S.z < 14) { S.pts.splice(b, 1); stale(); draw(); }
    });
    cv.addEventListener("wheel", function(e)
    {
        e.preventDefault();
        if (!S.w) return;
        var p = toImg(e), r = cv.getBoundingClientRect();
        S.z = Math.min(40, Math.max(0.05, S.z * Math.exp(-e.deltaY * 0.0015)));
        S.x = e.clientX - r.left - p[0] * S.z; S.y = e.clientY - r.top - p[1] * S.z;
        draw();
    }, { passive: false });
    // Tastatur: Cappuccino hält den Fokus selbst, deshalb zählt, wo zuletzt geklickt wurde
    var inside = false;
    window.addEventListener("mousedown", function(e) { inside = root.contains(e.target); }, true);
    window.addEventListener("keydown", function(e)
    {
        if (!inside || !root.offsetParent || e.metaKey || e.ctrlKey || (e.target && e.target.tagName === "INPUT" && root.contains(e.target))) return;
        if (e.key === "z" || e.key === "Z") { undo(); e.stopPropagation(); e.preventDefault(); }
    }, true);
    // Cappuccino fängt Maus und Tastatur auf Dokumentebene ab
    ["mousedown", "mouseup", "mousemove", "contextmenu", "keydown", "keyup", "keypress", "wheel", "click", "dblclick"].forEach(function(n) { root.addEventListener(n, function(e) { e.stopPropagation(); }); });
    host.appendChild(root);
    if (window.ResizeObserver) new ResizeObserver(function() { if (S.w && !S.fitted && stage.clientWidth > 50) { S.fitted = true; fit(); } else draw(); }).observe(stage);
    setMode("zelle");
    info();
    return S;
}
