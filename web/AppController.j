/*
 * AppController.j
 * Biomechanischer Hornhautzwilling – Biomechanik der Hornhaut als digitaler Zwilling
 * Copyright © 2026 Prof. Dr. Daniel Böhringer, Klinik für Augenheilkunde, Universitätsklinikum Freiburg. Alle Rechte vorbehalten.
 * Nur für Forschung sowie Aus- und Weiterbildung, kein Medizinprodukt.
 *
 * Oberfläche: links Parameter (Reiter), rechts Ergebnisse (Topographie, Schnittbild, Corvis ST,
 * Tonometrie, Nanoindentation, Verlauf, Kennzahlen). Muster und Bedienkonzept wie der Digitale Augenzwilling (EyeTwin).
 * Backend: Go-Server (/api/...), siehe README.
 */

@import <Foundation/Foundation.j>
@import <AppKit/AppKit.j>

@import "FormSpec.j"
@import "Presets.j"
@import "Endothelfoto.j"

// --------------------------------------------------------------------------------
// JS-Hilfsfunktionen
// --------------------------------------------------------------------------------

var AZTrees = [];
var AZTreeMode = false;
var AZNoAuto = false;   // Felder ohne automatisches Neurechnen (Druckreihe)
var AZSeriesHeaderH = 206;
var AZProgressHeaderH = 190;
var AZSideFormW = 424;
var AZQuietPush = false;
var AZSchemSeq = 0, AZSchemKey = null, AZSchemTimer = null;

// "pfad" → Wahrheitswert, "pfad=wert" → Vergleich (z. B. "lens.type=iol")
function AZIsOn(cfg, spec)
{
    var k = spec.indexOf("=");
    if (k < 0) return !!AZGet(cfg, spec);
    return String(AZGet(cfg, spec.slice(0, k))) === spec.slice(k + 1);
}

function AZGet(obj, path)
{
    var p = path.split("."), o = obj;
    for (var i = 0; i < p.length; i++)
    {
        if (o === undefined || o === null)
            return undefined;
        o = o[p[i]];
    }
    return o;
}

function AZSet(obj, path, value)
{
    var p = path.split("."), o = obj;
    for (var i = 0; i < p.length - 1; i++)
    {
        if (o[p[i]] === undefined || o[p[i]] === null)
            o[p[i]] = {};
        o = o[p[i]];
    }
    o[p[p.length - 1]] = value;
}

function AZCopy(o) { return JSON.parse(JSON.stringify(o)); }

function AZFlush() { [[CPRunLoop currentRunLoop] limitDateForMode:CPDefaultRunLoopMode]; }

function AZPost(url, body, ok, fail)
{
    fetch(url, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) })
        .then(function(r) { return r.json().then(function(j) { return { status: r.status, json: j }; }); })
        .then(function(r) {
            if (r.status >= 400 || r.json.error)
                fail(r.json.error || ("HTTP " + r.status));
            else
                ok(r.json);
            AZFlush();
        }, function(e) { fail(String(e)); AZFlush(); });
}

function AZSvgURL(svg)
{
    return "data:image/svg+xml;base64," + btoa(unescape(encodeURIComponent(svg)));
}

function AZSvgSize(svg)
{
    var w = /width="([0-9.]+)"/.exec(svg), h = /height="([0-9.]+)"/.exec(svg);
    return CGSizeMake(w ? parseFloat(w[1]) : 600, h ? parseFloat(h[1]) : 400);
}

// Schrittweite für die Stepper-Knöpfe aus Einheit/Bezeichnung und Größenordnung des Werts
var AZSimTimer = null;

function AZNice(x)
{
    if (!(x > 0)) return 0.1;
    var e = Math.pow(10, Math.floor(Math.log(x) / Math.LN10)), m = x / e;
    return (m < 1.5 ? 1 : m < 3.5 ? 2 : m < 7.5 ? 5 : 10) * e;
}
function AZStepFor(label, range, v)
{
    var L = label || "", a = Math.abs(v || 0);
    if (/Brechungsindex|Brechzahl|^n /.test(L)) return 0.001;
    if (/Grad 0–4|Fantes/.test(L)) return 0.5;
    if (/Zufallssaat|Nr\.|Stadium|Anzahl/.test(L)) return 1;
    if (/Brechkraft \(dpt\)/.test(L)) return 0.5;
    if (/dpt/.test(L)) return 0.25;
    if (/°/.test(L)) return 5;
    if (/%/.test(L)) return 5;
    if (/\(mm|mm\)|mm,/.test(L) && a < 40) return 0.1;
    if (a === 0) return range ? AZNice((range[1] - range[0]) / 40) : 0.1;
    var st = AZNice(a / 15);
    if (/µm/.test(L)) st = Math.max(1, st);
    return st;
}

function AZFmt(v, d)
{
    return (v === undefined || v === null || isNaN(v)) ? "–" : Number(v).toFixed(d).replace(".", ",");
}

function AZPickFile(accept, mode, callback)
{
    var input = document.createElement("input");
    input.type = "file";
    input.accept = accept;
    input.style.display = "none";
    document.body.appendChild(input);
    input.onchange = function()
    {
        var f = input.files[0];
        if (!f) return;
        var reader = new FileReader();
        reader.onload = function(e) { callback(e.target.result, f.name, f.size); AZFlush(); document.body.removeChild(input); };
        if (mode === "text") reader.readAsText(f);
        else if (mode === "buffer") reader.readAsArrayBuffer(f);
        else reader.readAsDataURL(f);
    };
    input.click();
}

// Fenster zum Vergleich von Original und Rückrechnung; ohne lesbare Vorderfläche gibt es nichts zu übernehmen
function AZPentacamDialog(b, take)
{
    var d = document.createElement("div"), box = document.createElement("div");
    d.id = "az-pentacam";
    d.style.cssText = "position:fixed;inset:0;background:rgba(0,0,0,.4);z-index:100000;overflow:auto;font:13px/1.5 Helvetica,Arial,sans-serif";
    box.style.cssText = "background:#fff;color:#222;max-width:560px;margin:40px auto;padding:20px 24px;border-radius:8px";
    d.appendChild(box);
    var add = function(tag, text, css) { var x = document.createElement(tag); x.textContent = text || ""; if (css) x.style.cssText = css; box.appendChild(x); return x; };
    add("div", "Pentacam-Ausdruck", "font-size:17px;font-weight:bold;margin-bottom:6px");
    add("div", "Links das Original, rechts die Rückrechnung. Beide müssen bis auf die aufgedruckten Zahlen gleich aussehen.");
    [["Dicke", b.maps.thick], ["Vorderfläche", b.maps.front]].forEach(function(m)
    {
        add("div", m[0] + (m[1].ok ? "" : " – nicht verwendbar: " + m[1].reason), "font-weight:bold;margin-top:12px");
        if (m[1].preview) { var i = add("img"); i.src = m[1].preview; i.alt = m[0]; i.style.maxWidth = "100%"; }
    });
    var t = [];
    if (b.eye) t.push("Auge: " + (b.eye === "R" ? "rechts" : "links"));
    if (b.ok)
    {
        var c = b.cxl;
        t.push("Dünnste Stelle " + AZFmt(b.thinnestUm, 0) + " µm mit Epithel (" + b.thinnestSrc + "), Stroma bei UV-Beginn " + AZFmt(c.stromaUvUm, 0) + " µm");
        t.push("Vorhergesagter Zelltod dort beim vollen Dresden-Protokoll " + AZFmt(c.lossPct, 1) + " %; rechnerische Grenze im Ausdruck " + AZFmt(c.limitPrintUm, 0) + " µm");
    }
    if (b.fit)
        t.push("Kmax der angepassten Fläche " + AZFmt(b.fit.kmaxD, 1) + " dpt, Restfehler " + AZFmt(b.fit.restUm, 1) + " µm; " + (b.fit.cone ? "mit Konusform gerechnet (keine Diagnose)" : "ohne Konusform gerechnet"));
    t.concat((b.warnings || []).map(function(w) { return "⚠ " + w; })).forEach(function(x, i) { add("div", x, i ? "" : "margin-top:12px"); });
    add("div", "Nur Forschung und Lehre, nicht zur Planung einer Behandlung.", "color:#666;margin-top:10px");
    var close = function() { document.body.removeChild(d); };
    var btn = function(text, f) { var x = add("button", text, "margin:14px 10px 0 0;padding:6px 14px;font:inherit"); x.onclick = function() { close(); if (f) f(); AZFlush(); }; return x; };
    if (b.config) btn("Übernehmen und simulieren", function() { take(b); });
    btn(b.config ? "Abbrechen" : "Schließen");
    // Cappuccino fängt Maus und Tastatur auf Dokumentebene ab
    ["mousedown", "mouseup", "keydown", "keyup", "wheel"].forEach(function(n) { d.addEventListener(n, function(e) { e.stopPropagation(); }); });
    document.body.appendChild(d);
}

// beliebiges Bild (auch BMP) im Browser nach PNG umwandeln
function AZToPNG(dataURL, callback)
{
    var img = new Image();
    img.onload = function()
    {
        var c = document.createElement("canvas");
        c.width = img.naturalWidth;
        c.height = img.naturalHeight;
        c.getContext("2d").drawImage(img, 0, 0);
        callback(c.toDataURL("image/png"), c.width, c.height);
    };
    img.onerror = function() { callback(null, 0, 0); };
    img.src = dataURL;
}

// Foto über ein <img> laden (der Browser wendet die EXIF-Ausrichtung an) und als JPEG neu kodieren
function AZPrepPhoto(dataURL, maxPx, callback)
{
    var img = new Image();
    img.onload = function()
    {
        var w = img.naturalWidth, h = img.naturalHeight, f = Math.min(1, maxPx / Math.max(w, h));
        var c = document.createElement("canvas");
        c.width = Math.round(w * f);
        c.height = Math.round(h * f);
        c.getContext("2d").drawImage(img, 0, 0, c.width, c.height);
        callback(c.toDataURL("image/jpeg", 0.92), c.width, c.height);
    };
    img.onerror = function() { callback(null, 0, 0); };
    img.src = dataURL;
}

function AZDownload(name, text)
{
    var blob = new Blob([text], { type: "application/json" });
    var a = document.createElement("a");
    a.href = URL.createObjectURL(blob);
    a.download = name;
    document.body.appendChild(a);
    a.click();
    setTimeout(function() { document.body.removeChild(a); }, 100);
}

function AZStore(key, value)
{
    try { window.localStorage.setItem("hornhautzwilling." + key, JSON.stringify(value)); } catch (e) {}
}

function AZLoad(key, def)
{
    try { var v = window.localStorage.getItem("hornhautzwilling." + key); return v ? JSON.parse(v) : def; } catch (e) { return def; }
}

var AZLabelFont = nil;

// --------------------------------------------------------------------------------
// AZTableSource – einfache 2-Spalten-Tabelle
// --------------------------------------------------------------------------------

@implementation AZTableSource : CPObject
{
    CPArray rows @accessors;
}

- (id)init
{
    if (self = [super init])
        rows = [];
    return self;
}

- (int)numberOfRowsInTableView:(CPTableView)aTable
{
    return rows.length;
}

- (id)tableView:(CPTableView)aTable objectValueForTableColumn:(CPTableColumn)aColumn row:(int)aRow
{
    var r = rows[aRow];
    return [aColumn identifier] === "name" ? r[0] : r[1];
}

@end

// --------------------------------------------------------------------------------
// AZCanvasView – Zeichenfläche des Hornhaut-Editors (HTML-Canvas in einer CPView)
// --------------------------------------------------------------------------------

// Aufklapp-Dreieck wie bei CPOutlineView: zeigt nach rechts (zu) bzw. unten (offen), dreht animiert
@implementation AZDisclosure : CPView
{
    BOOL    open;
    float   angle;      // 0 = nach rechts, 90 = nach unten
    id      target;
    SEL     action;
    id      tag2;
    int     animId;
}

- (void)setTarget:(id)t action:(SEL)a sender:(id)s { target = t; action = a; tag2 = s; }

- (void)setOpen:(BOOL)o animate:(BOOL)anim
{
    if (o === open && angle === (o ? 90 : 0)) return;
    open = o;
    var to = o ? 90 : 0;
    animId++;
    if (!anim)
    {
        angle = to;
        [self setNeedsDisplay:YES];
        return;
    }
    var from = angle, t0 = Date.now(), id = animId, me = self;
    var step = function()
    {
        if (me.animId !== id) return;
        var p = Math.min(1, (Date.now() - t0) / 220), e = p < 0.5 ? 2 * p * p : 1 - Math.pow(-2 * p + 2, 2) / 2;
        me.angle = from + (to - from) * e;
        [me setNeedsDisplay:YES];
        AZFlush();
        if (p < 1) window.requestAnimationFrame(step);
    };
    window.requestAnimationFrame(step);
}

- (void)drawRect:(CGRect)r
{
    var ctx = [[CPGraphicsContext currentContext] graphicsPort], b = [self bounds],
        w = CGRectGetWidth(b), h = CGRectGetHeight(b);
    var t = Math.max(0, Math.min(1, self.angle / 90));
    // spitzes Dreieck, Schwerpunkt in der Mitte; starre Drehung um den Schwerpunkt wie bei CPOutlineView
    var R = [[0.3 * w, 0.24 * h], [0.9 * w, 0.5 * h], [0.3 * w, 0.76 * h]];
    var gx = (R[0][0] + R[1][0] + R[2][0]) / 3;
    for (var j = 0; j < 3; j++) R[j][0] += 0.5 * w - gx;
    CGContextSetFillColor(ctx, [CPColor colorWithHexString:@"1b3a5c"]);
    CGContextBeginPath(ctx);
    for (var i = 0; i < 3; i++)
    {
        // um die Mitte drehen
        var ax = R[i][0] - w / 2, ay = R[i][1] - h / 2, rr = Math.sqrt(ax * ax + ay * ay),
            p0 = Math.atan2(ay, ax), ph = p0 + t * Math.PI / 2,
            x = w / 2 + rr * Math.cos(ph), y = h / 2 + rr * Math.sin(ph);
        if (i === 0) CGContextMoveToPoint(ctx, x, y);
        else CGContextAddLineToPoint(ctx, x, y);
    }
    CGContextClosePath(ctx);
    CGContextFillPath(ctx);
}

- (void)mouseDown:(CPEvent)e
{
    if (target && action) [target performSelector:action withObject:tag2];
}

@end

// --------------------------------------------------------------------------------
// AppController
// --------------------------------------------------------------------------------

@implementation AppController : CPObject
{
    CPWindow        theWindow;
    JSObject        config;
    JSObject        defaults;
    CPArray         fields;

    CPTabView       leftTabs;
    CPTabView       rightTabs;
    CPButton        simButton;
    CPTextField     statusField;
    CPProgressIndicator spinner;
    BOOL            busy;

    JSObject        views;       // Bildansichten nach Name
    JSObject        lastResult;
    JSObject        lastSeries;
    CPString        lastSeriesKey;
    CPView          seriesHeader;
    CPTextField     seriesState;
    CPScrollView    cxlForm;
    CPScrollView    cultureForm;
    CPView          progressHeader;
    CPTextField     progressState;
    CPString        lastProgressSvg;
    CPString        lastProgressKey;
    float           zoom;

    AZTableSource   metricsSource;
    CPTableView     metricsTable;
    CPTextView      notesView;
}

- (void)applicationDidFinishLaunching:(CPNotification)aNotification
{
    fields = [];
    views = {};
    zoom = 1.0;
    AZLabelFont = [CPFont systemFontOfSize:12.0];

    theWindow = [[CPWindow alloc] initWithContentRect:CGRectMakeZero() styleMask:CPBorderlessBridgeWindowMask];
    var contentView = [theWindow contentView],
        bounds = [contentView bounds],
        W = CGRectGetWidth(bounds),
        H = CGRectGetHeight(bounds),
        leftW = 440.0,
        barH = 48.0;

    [contentView setBackgroundColor:[CPColor colorWithHexString:@"f4f4f4"]];

    [self _buildTopBar:contentView width:W height:barH];

    leftTabs = [[CPTabView alloc] initWithFrame:CGRectMake(4, barH, leftW - 8, H - barH - 4)];
    [leftTabs setAutoresizingMask:CPViewHeightSizable];
    [contentView addSubview:leftTabs];

    rightTabs = [[CPTabView alloc] initWithFrame:CGRectMake(leftW, barH, W - leftW - 4, H - barH - 4)];
    [rightTabs setDelegate:self];
    [rightTabs setAutoresizingMask:CPViewWidthSizable | CPViewHeightSizable];
    [contentView addSubview:rightTabs];

    [self _buildResultTabs];

    [theWindow orderFront:self];

    [self setStatus:@"Lade Standardmodell …"];
    var me = self;
    fetch("api/defaults").then(function(r) { return r.json(); }).then(function(j)
    {
        defaults = j.config;
        config = AZCopy(defaults);
        [me _buildForms];
        [me _pullConfigIntoForms];
        [me setStatus:@"Bereit – Parameter wählen und „Simulieren“ drücken."];
        AZFlush();
        [me simulate:nil];
    }, function(e)
    {
        [me setStatus:@"Server nicht erreichbar: " + e];
        AZFlush();
    });
}


// --------------------------------------------------------------------------------
// Kopfleiste
// --------------------------------------------------------------------------------

- (void)_buildTopBar:(CPView)contentView width:(float)W height:(float)barH
{
    var bar = [[CPView alloc] initWithFrame:CGRectMake(0, 0, W, barH)];
    [bar setAutoresizingMask:CPViewWidthSizable];
    // helle Leiste: gut lesbar mit jedem Theme (Aristo2/Aristo3), dunkle Akzentlinie unten
    [bar setBackgroundColor:[CPColor colorWithHexString:@"e8eef5"]];
    [contentView addSubview:bar];
    var accent = [[CPView alloc] initWithFrame:CGRectMake(0, barH - 3, W, 3)];
    [accent setAutoresizingMask:CPViewWidthSizable];
    [accent setBackgroundColor:[CPColor colorWithHexString:@"1b3a5c"]];
    [bar addSubview:accent];

    var title = [CPTextField labelWithTitle:@"Biomechanischer Hornhautzwilling"];
    [title setFont:[CPFont boldSystemFontOfSize:18.0]];
    [title setTextColor:[CPColor colorWithHexString:@"1b3a5c"]];
    [title sizeToFit];
    [title setFrameOrigin:CGPointMake(14, 13)];
    [bar addSubview:title];

    var sub = [CPTextField labelWithTitle:@"Hornhaut-Biomechanik (FEM)"];
    [sub setFont:[CPFont systemFontOfSize:11.0]];
    [sub setTextColor:[CPColor colorWithHexString:@"4a6785"]];
    [sub sizeToFit];
    [sub setFrameOrigin:CGPointMake(CGRectGetMaxX([title frame]) + 10, 19)];
    [bar addSubview:sub];

    var x = CGRectGetMaxX([sub frame]) + 24;
    simButton = [self _barButton:@"Simulieren" x:x action:@selector(simulate:) bar:bar width:110];
    [simButton setKeyEquivalent:CPCarriageReturnCharacter];
    x += 118;
    [self _barButton:@"Zurücksetzen" x:x action:@selector(resetDefaults:) bar:bar width:100];
    x += 108;
    [self _barButton:@"Speichern" x:x action:@selector(saveConfig:) bar:bar width:86];
    x += 94;
    [self _barButton:@"Laden" x:x action:@selector(loadConfig:) bar:bar width:70];
    x += 84;

    spinner = [[CPProgressIndicator alloc] initWithFrame:CGRectMake(x, 13, 22, 22)];
    [spinner setStyle:CPProgressIndicatorSpinningStyle];
    [spinner setDisplayedWhenStopped:NO];
    [bar addSubview:spinner];

    // Herkunft (rechts oben)
    var org = [CPTextField labelWithTitle:@"Klinik für Augenheilkunde · Universitätsklinikum Freiburg"];
    [org setFont:[CPFont boldSystemFontOfSize:11.0]];
    [org setTextColor:[CPColor colorWithHexString:@"1b3a5c"]];
    [org setAlignment:CPRightTextAlignment];
    [org setFrame:CGRectMake(W - 370, 6, 360, 16)];
    [org setAutoresizingMask:CPViewMinXMargin];
    [bar addSubview:org];
    var cr = [CPTextField labelWithTitle:@"© 2026 Prof. Dr. Daniel Böhringer · nur Forschung und Lehre"];
    [cr setFont:[CPFont systemFontOfSize:10.0]];
    [cr setTextColor:[CPColor colorWithHexString:@"4a6785"]];
    [cr setAlignment:CPRightTextAlignment];
    [cr setFrame:CGRectMake(W - 370, 22, 360, 16)];
    [cr setAutoresizingMask:CPViewMinXMargin];
    [bar addSubview:cr];

    statusField = [CPTextField labelWithTitle:@""];
    [statusField setFrame:CGRectMake(x + 30, 15, W - x - 40 - 370, 20)];
    [statusField setAutoresizingMask:CPViewWidthSizable];
    [statusField setTextColor:[CPColor colorWithHexString:@"191919"]];
    [statusField setFont:[CPFont systemFontOfSize:12.0]];
    [bar addSubview:statusField];
}

- (CPButton)_barButton:(CPString)t x:(float)x action:(SEL)a bar:(CPView)bar width:(float)w
{
    var b = [[CPButton alloc] initWithFrame:CGRectMake(x, 11, w, 24)];
    [b setTitle:t];
    [b setTarget:self];
    [b setAction:a];
    [bar addSubview:b];
    return b;
}

- (void)setStatus:(CPString)s
{
    var err = s.indexOf("Fehler") === 0;
    [statusField setStringValue:err ? s + @"  – angezeigte Ergebnisse sind veraltet!" : s];
    [statusField setTextColor:[CPColor colorWithHexString:err ? @"c0392b" : @"191919"]];
    [statusField setFont:err ? [CPFont boldSystemFontOfSize:12.0] : [CPFont systemFontOfSize:12.0]];
}

- (void)setBusy:(BOOL)b
{
    busy = b;
    if (b)
        [spinner startAnimation:self];
    else
        [spinner stopAnimation:self];
    [simButton setEnabled:!b];
}

// --------------------------------------------------------------------------------
// Parameterformulare
// --------------------------------------------------------------------------------

- (void)_buildForms
{
    var tabs = AZFormTabs();
    for (var t = 0; t < tabs.length; t++)
    {
        var item = [[CPTabViewItem alloc] initWithIdentifier:tabs[t][0]];
        [item setLabel:tabs[t][0]];
        var frame = [leftTabs bounds],
            scroll = [[CPScrollView alloc] initWithFrame:CGRectMake(0, 0, CGRectGetWidth(frame), CGRectGetHeight(frame) - 30)];
        [scroll setAutohidesScrollers:YES];
        [scroll setHasHorizontalScroller:NO];
        [scroll setAutoresizingMask:CPViewWidthSizable | CPViewHeightSizable];
        var doc = [[CPView alloc] initWithFrame:CGRectMake(0, 0, CGRectGetWidth(frame) - 18, 100)];
        // aufklappbare Abschnitte nur bei den Erkrankungen, sonst feste Überschriften
        AZTreeMode = tabs[t][0] === "Erkrankungen" || tabs[t][0] === "Eingriffe";
        var y = [self _buildRows:tabs[t][1] into:doc];
        AZTreeMode = false;
        [doc setFrameSize:CGSizeMake(CGRectGetWidth(frame) - 18, y + 20)];
        [scroll setDocumentView:doc];
        [item setView:scroll];
        [leftTabs addTabViewItem:item];
    }
    [self _buildSeriesForm];
    [self _buildProgressForm];
    [self _buildSideForm:AZCxlForm() into:cxlForm];
    [self _buildSideForm:AZCultureForm() into:cultureForm];
}

// Einstellungen links in einem Ergebnis-Reiter (Crosslinking, Organkultur)
- (void)_buildSideForm:(CPArray)rows into:(CPScrollView)scroll
{
    var doc = [[CPView alloc] initWithFrame:CGRectMake(0, 0, AZSideFormW - 18, 100)];
    var y = [self _buildRows:rows into:doc];
    [doc setFrameSize:CGSizeMake(AZSideFormW - 18, y + 20)];
    [scroll setDocumentView:doc];
}

// eingeschaltete Rechnungen sind am Reiter zu erkennen
- (void)_markTabs
{
    if (!config) return;
    for (var i = 0; i < [rightTabs numberOfTabViewItems]; i++)
    {
        var it = [rightTabs tabViewItemAtIndex:i], id = [it identifier],
            on = (id === "Crosslinking" && config.cxl.enable) || (id === "Organkultur" && config.culture.enable),
            t = (on ? "● " : "") + id;
        if ([it label] !== t) [it setLabel:t];
    }
}

- (void)_buildProgressForm
{
    var parts = AZProgressForm(), xs = [0, 420];
    AZNoAuto = true;
    for (var k = 0; k < parts.length; k++)
    {
        var doc = [[CPView alloc] initWithFrame:CGRectMake(xs[k], 0, 410, AZProgressHeaderH)];
        [self _buildRows:parts[k] into:doc];
        [progressHeader addSubview:doc];
    }
    AZNoAuto = false;
    progressState = [CPTextField labelWithTitle:@""];
    [progressState setFont:[CPFont boldSystemFontOfSize:12.0]];
    [progressState setTextColor:[CPColor colorWithHexString:@"b35900"]];
    [progressState setFrame:CGRectMake(10, 130, 400, 18)];
    [progressHeader addSubview:progressState];
    var sep = [[CPBox alloc] initWithFrame:CGRectMake(0, AZProgressHeaderH - 3, 2000, 1)];
    [sep setBoxType:CPBoxSeparator];
    [progressHeader addSubview:sep];
}

// Schlüssel für den Verlauf: ganze Konfiguration ohne Druckreihe, Verlauf als eingeschaltet gezählt
- (CPString)_progressKey
{
    var c = AZCopy(config);
    delete c.series;
    c.progression.enable = true;
    return JSON.stringify(c);
}

- (void)_buildSeriesForm
{
    var parts = AZSeriesForm(), xs = [0, 420];
    AZNoAuto = true;
    for (var k = 0; k < parts.length; k++)
    {
        var doc = [[CPView alloc] initWithFrame:CGRectMake(xs[k], 0, 410, AZSeriesHeaderH)];
        [self _buildRows:parts[k] into:doc];
        [seriesHeader addSubview:doc];
    }
    AZNoAuto = false;
    seriesState = [CPTextField labelWithTitle:@""];
    [seriesState setFont:[CPFont boldSystemFontOfSize:12.0]];
    [seriesState setTextColor:[CPColor colorWithHexString:@"b35900"]];
    [seriesState setFrame:CGRectMake(10, 172, 400, 18)];
    [seriesHeader addSubview:seriesState];
    var sep = [[CPBox alloc] initWithFrame:CGRectMake(0, AZSeriesHeaderH - 3, 2000, 1)];
    [sep setBoxType:CPBoxSeparator];
    [seriesHeader addSubview:sep];
}

// Schlüssel der Konfiguration ohne die Einstellungen der Reihe selbst
- (CPString)_modelKey
{
    var c = AZCopy(config);
    delete c.series;
    return JSON.stringify(c);
}

// Zustand der Druckreihe: veraltet, wenn sich Auge, Eingriffe, Messungen oder Bereich seit der Rechnung geändert haben
- (void)_updateSeriesState
{
    if (progressState)
    {
        if (!lastProgressSvg) [progressState setStringValue:@""];
        else
        {
            AZQuietPush = true;
            [self _pushFormsIntoConfig];
            AZQuietPush = false;
            [progressState setStringValue:[self _progressKey] === lastProgressKey ? @"" : @"⚠ Verlauf veraltet – Eingaben geändert, bitte neu rechnen."];
        }
    }
    if (!seriesState) return;
    if (!lastSeries) { [seriesState setStringValue:@""]; return; }
    AZQuietPush = true;
    [self _pushFormsIntoConfig];
    AZQuietPush = false;
    var key = JSON.stringify(AZCopy(config));
    [seriesState setStringValue:key === lastSeriesKey ? @"" : @"⚠ Druckreihe veraltet – Eingaben geändert, bitte neu rechnen."];
}

- (float)_buildRows:(CPArray)rows into:(CPView)doc
{
    var y = 8, lx = 10, cx = 238, cw = 160;
    // Baumstruktur: "sec" = aufklappbarer Abschnitt, "sub" = aufklappbarer Unterabschnitt (z. B. Details)
    var tree = { doc: doc, items: [] }, sec = -1, sub = -1;
    for (var i = 0; i < rows.length; i++)
    {
        var r = rows[i], type = r[0], n0 = [[doc subviews] count], y0 = y;
        if (type === "sub")
        {
            // Unterabschnitt (z. B. Details): feiner Trenner mit Titel, immer sichtbar
            y += 4;
            var dl = [[CPBox alloc] initWithFrame:CGRectMake(lx + 6, y + 2, 378, 1)];
            [dl setBoxType:CPBoxSeparator];
            [dl setAlphaValue:0.5];
            [doc addSubview:dl];
            var st = [CPTextField labelWithTitle:r[1]];
            [st setFont:[CPFont boldSystemFontOfSize:12.0]];
            [st setTextColor:[CPColor colorWithHexString:@"4a6785"]];
            [st setFrame:CGRectMake(lx, y + 7, 380, 18)];
            [doc addSubview:st];
            y += 30;
            var srow = { kind: "row", sec: sec, sub: -1, h: y - y0 };
            srow.views = [doc subviews].slice(n0);
            tree.items.push(srow);
            continue;
        }
        if (type === "sec")
        {
            y += 8;
            var key = "open." + r[1];
            // Schalter des Abschnitts: explizit (["sec", Titel, "pfad" oder "pfad=wert"]),
            // sonst die Checkbox „aktiv“ bzw. eine Checkbox direkt unter der Überschrift
            var enablePath = r[2] || null;
            var how = r[3] || "";
            for (var q = i + 1; !enablePath && how !== "klapp" && q < rows.length && rows[q][0] !== "sec"; q++)
                if (rows[q][0] === "chk" && (rows[q][1] === "aktiv" || q === i + 1)) { enablePath = rows[q][2]; break; }
            // aufklappbar nur Abschnitte mit Schalter in den Baum-Reitern (Erkrankungen, Linse/IOL)
            var collapsible = how === "klapp" || (how !== "fest" && AZTreeMode && !!enablePath);
            var open = collapsible ? AZLoad(key, false) : true;
            var b = null;
            if (collapsible)
            {
                var tri = [[AZDisclosure alloc] initWithFrame:CGRectMake(lx - 2, y + 4, 14, 14)];
                [doc addSubview:tri];
                b = [[CPButton alloc] initWithFrame:CGRectMake(lx + 14, y, 376, 22)];
                [b setBordered:NO];
                [b setAlignment:CPLeftTextAlignment];
                [b setFont:[CPFont boldSystemFontOfSize:13.0]];
                [b setTextColor:[CPColor colorWithHexString:@"1b3a5c"]];
                [b setTarget:self];
                [b setAction:@selector(_toggleTreeItem:)];
                [doc addSubview:b];
            }
            else
            {
                var hl = [CPTextField labelWithTitle:r[1]];
                [hl setFont:[CPFont boldSystemFontOfSize:13.0]];
                [hl setTextColor:[CPColor colorWithHexString:@"1b3a5c"]];
                [hl setFrame:CGRectMake(lx, y + 2, 380, 20)];
                [doc addSubview:hl];
            }
            var line = [[CPBox alloc] initWithFrame:CGRectMake(lx, y + 23, 390, 1)];
            [line setBoxType:CPBoxSeparator];
            [doc addSubview:line];
            y += 30;
            var it = { kind: "sec", title: r[1], open: open, key: key, button: b, enablePath: enablePath };
            if (b)
            {
                b._azTree = tree;
                b._azItem = it;
                it.tri = tri;
                [tri setTarget:self action:@selector(_toggleTreeItem:) sender:b];
                [tri setOpen:open animate:NO];
                    }
            sec = tree.items.length;
            tree.items.push(it);
            it.views = [doc subviews].slice(n0);
            it.h = y - y0;
            it.sec = sec;
            it.sub = -1;
            continue;
        }
        else if (type === "num" || type === "list")
        {
            [self _label:r[1] at:CGPointMake(lx, y + 4) into:doc];
            var f = [[CPTextField alloc] initWithFrame:CGRectMake(cx, y, type === "num" ? cw - 20 : cw, 26)];
            [f setEditable:YES];
            [f setBezeled:YES];
            [f setAlignment:CPRightTextAlignment];
            [f setDelegate:self];
            [doc addSubview:f];
            var rng = (type === "num" && r[3] && r[3].length === 2) ? r[3] : (/\(S 0–1\)/.test(r[1]) ? [0, 1] : null);
            var entry = { type: type, path: r[2], control: f, range: rng, label: r[1], noAuto: AZNoAuto };
            fields.push(entry);
            if (type === "num")
                [self _addStepperFor:entry at:CGPointMake(cx + cw - 19, y + 1) into:doc];
            y += 30;
        }
        else if (type === "chk")
        {
            var cb = [CPCheckBox checkBoxWithTitle:r[1]];
            [cb setFrameOrigin:CGPointMake(lx, y + 3)];
            [cb sizeToFit];
            cb._azPath = r[2];
            [cb setTarget:self];
            [cb setAction:@selector(_chkChanged:)];
            [doc addSubview:cb];
            fields.push({ type: type, path: r[2], control: cb });
            y += 26;
        }
        else if (type === "pop")
        {
            [self _label:r[1] at:CGPointMake(lx, y + 4) into:doc];
            var p = [[CPPopUpButton alloc] initWithFrame:CGRectMake(cx - 40, y, cw + 40, 26) pullsDown:NO];
            for (var k = 0; k < r[3].length; k++)
            {
                [p addItemWithTitle:r[3][k][1]];
                [[p lastItem] setRepresentedObject:r[3][k][0]];
            }
            p._azPath = r[2];
            [p setTarget:self];
            [p setAction:@selector(_popChanged:)];
            [doc addSubview:p];
            fields.push({ type: type, path: r[2], control: p, options: r[3] });
            y += 30;
        }
        else if (type === "file")
        {
            [self _label:r[1] at:CGPointMake(lx, y + 4) into:doc];
            var b = [[CPButton alloc] initWithFrame:CGRectMake(cx, y, 96, 24)];
            [b setTitle:@"Datei …"];
            var x = [[CPButton alloc] initWithFrame:CGRectMake(cx + 102, y, 58, 24)];
            [x setTitle:@"leeren"];
            var info = [CPTextField labelWithTitle:@""];
            [info setFrame:CGRectMake(lx + 10, y + 26, 380, 16)];
            [info setFont:[CPFont systemFontOfSize:10.0]];
            [info setTextColor:[CPColor grayColor]];
            var entry = { type: type, path: r[2], control: info, accept: r[3], mode: r[4] };
            [b setTarget:self];
            [b setAction:@selector(pickFile:)];
            [b setTag:fields.length];
            [x setTarget:self];
            [x setAction:@selector(clearFile:)];
            [x setTag:fields.length];
            fields.push(entry);
            [doc addSubview:b];
            [doc addSubview:x];
            [doc addSubview:info];
            y += 46;
        }
        else if (type === "btn")
        {
            // optional: Zahlenfeld rechts neben dem Knopf (z. B. berechnete IOL-Stärke)
            var bw = r[3] ? (cx - lx - 8) : 388;
            var bb = [[CPButton alloc] initWithFrame:CGRectMake(lx, y + 1, bw, 24)];
            [bb setTitle:r[1]];
            [bb setTarget:self];
            [bb setAction:CPSelectorFromString(r[2])];
            [doc addSubview:bb];
            if (r[3])
            {
                var bf = [[CPTextField alloc] initWithFrame:CGRectMake(cx, y, cw - 20, 26)];
                [bf setEditable:YES];
                [bf setBezeled:YES];
                [bf setAlignment:CPRightTextAlignment];
                [bf setDelegate:self];
                [doc addSubview:bf];
                var be = { type: "num", path: r[3], control: bf, range: null, label: "Brechkraft (dpt)" };
                fields.push(be);
                [self _addStepperFor:be at:CGPointMake(cx + cw - 19, y + 1) into:doc];
                var unit = [CPTextField labelWithTitle:@"dpt"];
                [unit setFont:[CPFont systemFontOfSize:11.0]];
                [unit setTextColor:[CPColor grayColor]];
                [unit setFrameOrigin:CGPointMake(cx + cw + 3, y + 6)];
                [unit sizeToFit];
                [doc addSubview:unit];
            }
            y += 32;
        }
        else if (type === "note")
        {
            var n = [CPTextField labelWithTitle:r[1]];
            [n setLineBreakMode:CPLineBreakByWordWrapping];
            [n setFont:[CPFont systemFontOfSize:11.0]];
            [n setTextColor:[CPColor grayColor]];
            var nh = Math.max(1, Math.ceil(r[1].length / 66)) * 14 + 4;
            [n setFrame:CGRectMake(lx, y, 388, nh)];
            [doc addSubview:n];
            y += nh + 4;
        }
        else if (type === "preset")
        {
            var pp = [[CPPopUpButton alloc] initWithFrame:CGRectMake(lx, y, 300, 26) pullsDown:NO];
            var presets = AZPresets();
            for (var k = 0; k < presets.length; k++)
                [pp addItemWithTitle:presets[k][0]];
            [doc addSubview:pp];
            var lb = [[CPButton alloc] initWithFrame:CGRectMake(lx + 306, y, 82, 26)];
            [lb setTitle:@"Laden"];
            [lb setTarget:self];
            [lb setAction:@selector(loadPreset:)];
            [doc addSubview:lb];
            fields.push({ type: "presetpop", control: pp });
            y += 32;
        }
        var row = { kind: "row", sec: sec, sub: sub, h: y - y0 };
        row.views = [doc subviews].slice(n0);
        tree.items.push(row);
    }
    // Ausgangslagen merken
    for (var k = 0; k < tree.items.length; k++)
    {
        var t = tree.items[k];
        t.origins = t.views.map(function(v) { var o = [v frame].origin; return { x: o.x, y: o.y }; });
    }
    var yy = 8;
    for (var k = 0; k < tree.items.length; k++)
    {
        tree.items[k].y0 = yy;
        yy += tree.items[k].h;
    }
    AZTrees.push(tree);
    return [self _layoutTree:tree];
}

// Stepper hinter Zahlenfeldern: ein Klick ändert den Wert um eine sinnvolle Schrittweite und
// rechnet kurz danach neu (Bild und Schnittbild); gedrückt halten wiederholt.
- (void)_addStepperFor:(Object)entry at:(CGPoint)p into:(CPView)doc
{
    var st = [[CPStepper alloc] initWithFrame:CGRectMake(p.x, p.y, 19, 25)];
    // Richtung aus der Änderung gegenüber dem letzten Stand (Mitte eines großen Bereichs, nie am Anschlag)
    [st setMinValue:0];
    [st setMaxValue:2000000];
    [st setIncrement:1];
    [st setValueWraps:NO];
    [st setAutorepeat:YES];
    [st setDoubleValue:1000000];
    st._azLast = 1000000;
    st._azEntry = entry;
    [st setTarget:self];
    [st setAction:@selector(_stepped:)];
    [doc addSubview:st];
    entry.stepper = st;
}

- (void)_stepped:(id)sender
{
    var cur = [sender doubleValue], f = sender._azEntry;
    if (cur === sender._azLast || !f) return;
    var dir = cur > sender._azLast ? 1 : -1;
    if (cur < 1000 || cur > 1999000)
    {
        cur = 1000000;
        [sender setDoubleValue:cur];
    }
    sender._azLast = cur;
    var v = parseFloat([f.control stringValue].replace(",", ".").trim());
    if (isNaN(v)) v = 0;
    var step = AZStepFor(f.label, f.range, v);
    // auf das Raster der Schrittweite legen (aus 0,33 wird mit 0,1 → 0,4 bzw. 0,3)
    var n = dir > 0 ? Math.floor(v / step + 1e-9) + 1 : Math.ceil(v / step - 1e-9) - 1;
    var nv = n * step;
    if (f.range)
        nv = Math.min(f.range[1], Math.max(f.range[0], nv));
    var dec = Math.max(0, Math.ceil(-Math.log(step) / Math.LN10 - 1e-9));
    [f.control setStringValue:String(parseFloat(nv.toFixed(dec))).replace(".", ",")];
    if (f.noAuto)
    {
        [self _updateSeriesState];
        return;
    }
    [self _schematicSoon];
    [self _simulateSoon];
}

- (void)_simulateSoon
{
    if (AZSimTimer) clearTimeout(AZSimTimer);
    var me = self;
    var go = function()
    {
        AZSimTimer = null;
        if (busy) { AZSimTimer = setTimeout(go, 300); return; }
        [me simulate:nil];
        [[CPRunLoop currentRunLoop] limitDateForMode:CPDefaultRunLoopMode];
    };
    AZSimTimer = setTimeout(go, 600);
}

- (void)_chkChanged:(id)sender
{
    if (config && sender._azPath)
        AZSet(config, sender._azPath, [sender state] === CPOnState);
    [self _refreshTrees];
    [self _schematicSoon];
    [self _updateSeriesState];
    // Ein- und Ausschalten im Ergebnis-Reiter rechnet gleich, sonst stünde dort weiter das alte Ergebnis
    if (["cxl.enable", "culture.enable", "culture.cells"].indexOf(sender._azPath) >= 0)
        [self _simulateSoon];
}

- (void)_popChanged:(id)sender
{
    if (config && sender._azPath)
        AZSet(config, sender._azPath, [[sender selectedItem] representedObject]);
    [self _refreshTrees];
    [self _schematicSoon];
    [self _updateSeriesState];
}

// --------------------------------------------------------------------------------
// Schnittbild live: beim Wählen des Reiters und nach Eingaben, solange er sichtbar ist
// --------------------------------------------------------------------------------

- (void)controlTextDidEndEditing:(CPNotification)n
{
    [self _schematicSoon];
    [self _updateSeriesState];
}

- (BOOL)_schematicVisible
{
    return rightTabs && [[rightTabs selectedTabViewItem] label] === "Schnittbild";
}

- (void)_schematicSoon
{
    if (![self _schematicVisible]) return;
    if (AZSchemTimer) clearTimeout(AZSchemTimer);
    var me = self;
    AZSchemTimer = setTimeout(function() { AZSchemTimer = null; [me refreshSchematic]; [[CPRunLoop currentRunLoop] limitDateForMode:CPDefaultRunLoopMode]; }, 450);
}

- (void)refreshSchematic
{
    if (!config) return;
    AZQuietPush = true;
    [self _pushFormsIntoConfig];
    AZQuietPush = false;
    var payload = AZCopy(config);
    var key = JSON.stringify(payload);
    if (key === AZSchemKey) return;
    var seq = ++AZSchemSeq, me = self;
    AZPost("api/schematic", payload, function(r)
    {
        if (seq !== AZSchemSeq) return;   // veraltete Antwort
        AZSchemKey = key;
        [me _showImage:"schematic" url:AZSvgURL(r.schematicSvg) size:AZSvgSize(r.schematicSvg) zoom:1];
    }, function(e)
    {
        if (seq !== AZSchemSeq) return;
        [me setStatus:@"Schnittbild: " + e];
    });
}

- (void)_refreshTrees
{
    for (var i = 0; i < AZTrees.length; i++)
        [self _layoutTree:AZTrees[i]];
    [self _markTabs];
}

- (float)_layoutTree:(JSObject)tree
{
    return [self _layoutTree:tree animate:NO];
}

- (float)_layoutTree:(JSObject)tree animate:(BOOL)animate
{
    var y = 8, items = tree.items, moves = [];
    for (var k = 0; k < items.length; k++)
    {
        var t = items[k], vis = true;
        if (t.kind !== "sec" && t.sec >= 0 && !items[t.sec].open) vis = false;
        if (t.kind === "sec") t.bottomY = y + t.h;
        if (t.button)
        {
            var on = t.enablePath && config && AZIsOn(config, t.enablePath);
            [t.button setTitle:t.title + (on ? "   ● aktiv" : "")];
            if (t.tri) [t.tri setOpen:t.open animate:animate];
        }
        for (var j = 0; j < t.views.length; j++)
        {
            var v = t.views[j], to = { x: t.origins[j].x, y: t.origins[j].y - t.y0 + y };
            if (!animate)
            {
                [v setHidden:!vis];
                [v setAlphaValue:1];
                if (vis) [v setFrameOrigin:CGPointMake(to.x, to.y)];
                continue;
            }
            var was = ![v isHidden], from = [v frame].origin;
            if (vis && !was)
                moves.push({ v: v, x: to.x, y1: to.y, kind: "in", top: t.sec >= 0 ? items[t.sec].bottomY : 0 });
            else if (!vis && was)
                moves.push({ v: v, x: from.x, y0: from.y, kind: "out" });
            else if (vis)
                moves.push({ v: v, x: to.x, y0: from.y, y1: to.y, kind: "move" });
        }
        if (vis) y += t.h;
    }
    var f = [tree.doc frame], H = y + 20;
    if (!animate || !moves.length)
    {
        tree.lastY = y;
        [tree.doc setFrameSize:CGSizeMake(CGRectGetWidth(f), H)];
        return y;
    }
    // Auf- und Zuklappen wie eine Schublade: neue Zeilen gleiten mit den nachfolgenden Abschnitten mit
    // und werden erst in der zweiten Hälfte eingeblendet; wegfallende verblassen schnell.
    var dH = Math.abs(y - (tree.lastY || y));
    for (var m = 0; m < moves.length; m++)
    {
        var mv = moves[m];
        if (mv.kind === "in")
        {
            mv.y0 = Math.max(mv.top - 6, mv.y1 - dH); // nicht über die eigene Abschnittsüberschrift hinaus
            [mv.v setFrameOrigin:CGPointMake(mv.x, mv.y0)];
            [mv.v setAlphaValue:0];
            [mv.v setHidden:NO];
        }
        else if (mv.kind === "out")
            mv.y1 = mv.y0 - dH;
    }
    tree.lastY = y;
    [tree.doc setFrameSize:CGSizeMake(CGRectGetWidth(f), MAX(H, CGRectGetHeight(f)))];
    var t0 = Date.now(), dur = 260, me = self;
    tree.anim = (tree.anim || 0) + 1;
    var id = tree.anim;
    var step = function()
    {
        if (tree.anim !== id) return;
        var p = Math.min(1, (Date.now() - t0) / dur), e = p < 0.5 ? 2 * p * p : 1 - Math.pow(-2 * p + 2, 2) / 2;
        for (var m = 0; m < moves.length; m++)
        {
            var mv = moves[m];
            [mv.v setFrameOrigin:CGPointMake(mv.x, mv.y0 + (mv.y1 - mv.y0) * e)];
            if (mv.kind === "in") [mv.v setAlphaValue:Math.max(0, Math.min(1, (e - 0.45) / 0.55))];
            else if (mv.kind === "out") [mv.v setAlphaValue:Math.max(0, 1 - e / 0.35)];
        }
        if (p < 1)
            window.requestAnimationFrame(step);
        else
        {
            for (var m = 0; m < moves.length; m++)
                if (moves[m].kind === "out") { [moves[m].v setHidden:YES]; [moves[m].v setAlphaValue:1]; }
                else [moves[m].v setAlphaValue:1];
            [tree.doc setFrameSize:CGSizeMake(CGRectGetWidth([tree.doc frame]), H)];
        }
        AZFlush();
    };
    window.requestAnimationFrame(step);
    return y;
}

- (void)_toggleTreeItem:(id)sender
{
    var it = sender._azItem;
    it.open = !it.open;
    AZStore(it.key, it.open);
    [self _layoutTree:sender._azTree animate:YES];
}

- (void)_label:(CPString)t at:(CGPoint)p into:(CPView)doc
{
    var l = [CPTextField labelWithTitle:t];
    [l setFont:AZLabelFont];
    [l setFrame:CGRectMake(p.x, p.y, 226, 20)];
    [l setLineBreakMode:CPLineBreakByTruncatingTail];
    [l setToolTip:t];
    [doc addSubview:l];
}

- (void)_pullConfigIntoForms
{
    for (var i = 0; i < fields.length; i++)
    {
        var f = fields[i];
        if (!f.path) continue;
        var v = AZGet(config, f.path);
        if (f.type === "num")
            [f.control setStringValue:(v === undefined || v === null) ? @"" : String(v).replace(".", ",")];
        else if (f.type === "list")
            [f.control setStringValue:(v || []).map(function(x) { return String(x).replace(".", ","); }).join("; ")];
        else if (f.type === "chk")
            [f.control setState:v ? CPOnState : CPOffState];
        else if (f.type === "pop")
        {
            var idx = 0;
            for (var k = 0; k < f.options.length; k++)
                if (f.options[k][0] == v) idx = k;
            [f.control selectItemAtIndex:idx];
        }
        else if (f.type === "file")
            [f.control setStringValue:v ? ("geladen: " + Math.round(v.length / 1024) + " kB") : @"keine Datei"];
    }
    [self _refreshTrees];
}

- (void)_pushFormsIntoConfig
{
    var clamped = [];
    for (var i = 0; i < fields.length; i++)
    {
        var f = fields[i];
        if (!f.path) continue;
        if (f.type === "num")
        {
            var s = [f.control stringValue].replace(",", ".").trim(),
                v = parseFloat(s);
            if (!isNaN(v))
            {
                if (f.range && (v < f.range[0] || v > f.range[1]))
                {
                    v = Math.min(f.range[1], Math.max(f.range[0], v));
                    if (!AZQuietPush)
                        [f.control setStringValue:String(v).replace(".", ",")];
                    clamped.push((f.label || f.path).replace(/ \(.*$/, "") + " → " + String(v).replace(".", ","));
                }
                AZSet(config, f.path, v);
            }
        }
        else if (f.type === "list")
        {
            var parts = [f.control stringValue].split(/[;\s]+/).map(function(x) { return parseFloat(x.replace(",", ".")); }).filter(function(x) { return !isNaN(x) && x > 0; });
            AZSet(config, f.path, parts);
        }
        else if (f.type === "chk")
            AZSet(config, f.path, [f.control state] === CPOnState);
        else if (f.type === "pop")
            AZSet(config, f.path, [[f.control selectedItem] representedObject]);
    }
    window.AZClamped = clamped;
    [self _refreshTrees];
}

- (void)pickFile:(id)sender
{
    var f = fields[[sender tag]], me = self;
    AZPickFile(f.accept, f.mode, function(data, name, size)
    {
        AZSet(config, f.path, data);
        [f.control setStringValue:name + " (" + Math.round(size / 1024) + " kB)"];
    });
}

- (void)clearFile:(id)sender
{
    var f = fields[[sender tag]];
    AZSet(config, f.path, "");
    [f.control setStringValue:@"keine Datei"];
}

- (void)loadPreset:(id)sender
{
    var pop = nil;
    for (var i = 0; i < fields.length; i++)
        if (fields[i].type === "presetpop") pop = fields[i].control;
    var idx = [pop indexOfSelectedItem],
        presets = AZPresets();
    // Vorlage: Standardauge + Änderungen; Gitter und Messungen des Nutzers bleiben
    [self _pushFormsIntoConfig];
    var keep = config ? { numerics: AZCopy(config.numerics) } : null;
    config = AZCopy(defaults);
    if (keep)
        config.numerics = keep.numerics;
    presets[idx][1](config);
    [self _pullConfigIntoForms];
    [self setStatus:@"Beispielfall „" + presets[idx][0] + "“ geladen."];
    [self simulate:nil];
}

- (void)resetDefaults:(id)sender
{
    config = AZCopy(defaults);
    [self _pullConfigIntoForms];
    [self setStatus:@"Standardwerte wiederhergestellt."];
}

// Pentacam-Ausdruck: der Server liest die Karten, der Nutzer vergleicht Original und Rückrechnung und übernimmt dann.
- (void)loadPentacam:(id)sender
{
    if (busy || !config) return;
    var me = self;
    AZPickFile(".png,.jpg,.jpeg,.pdf,image/png,image/jpeg,application/pdf", "buffer", function(buf)
    {
        [me _pushFormsIntoConfig];
        [me setBusy:YES];
        [me setStatus:@"Pentacam-Ausdruck wird gelesen …"];
        fetch("api/pentacam?epithel=" + (config.eye.epiUm || 50), { method: "POST", headers: { "Content-Type": "application/octet-stream" }, body: buf })
            .then(function(r) { return r.json(); })
            .then(function(j)
            {
                [me setBusy:NO];
                if (j.error)
                    [me setStatus:@"Pentacam: " + j.error];
                else
                {
                    [me setStatus:@"Pentacam-Ausdruck gelesen. Bitte Karten vergleichen."];
                    AZPentacamDialog(j.befunde[0], function(b) { [me _applyPentacam:b]; });
                }
                AZFlush();
            }, function(e) { [me setBusy:NO]; [me setStatus:@"Fehler: " + e]; AZFlush(); });
    });
}

- (void)_applyPentacam:(id)b
{
    var e = b.config.eye, k = b.config.keratoconus;
    ["kMeanD", "cylD", "cylAxisDeg", "q", "cctUm", "periphUm"].forEach(function(n) { config.eye[n] = e[n]; });
    config.keratoconus = AZCopy(k);
    config.cxl.soakUm = b.config.cxl.soakUm;
    [self _pullConfigIntoForms];
    [self setStatus:@"Auge aus dem Pentacam-Ausdruck übernommen."];
    [self simulate:nil];
}

- (void)saveConfig:(id)sender
{
    [self _pushFormsIntoConfig];
    AZDownload("hornhautzwilling-konfiguration.json", JSON.stringify(config, null, 2));
}

- (void)loadConfig:(id)sender
{
    var me = self;
    AZPickFile(".json,application/json", "text", function(text, name)
    {
        try
        {
            var c = JSON.parse(text), base = AZCopy(defaults);
            // rekursiv über Standardwerte legen (fehlende Felder bleiben erhalten)
            (function merge(dst, src) {
                for (var k in src)
                    if (src[k] !== null && typeof src[k] === "object" && !Array.isArray(src[k]) && typeof dst[k] === "object")
                        merge(dst[k], src[k]);
                    else
                        dst[k] = src[k];
            })(base, c);
            config = base;
            [me _pullConfigIntoForms];
            [me setStatus:@"Konfiguration „" + name + "“ geladen."];
        }
        catch (e)
        {
            [me setStatus:@"Datei ist keine gültige Konfiguration: " + e];
        }
    });
}

// --------------------------------------------------------------------------------
// Ergebnis-Tabs
// --------------------------------------------------------------------------------

- (CPScrollView)_imageScroll:(CPString)name frame:(CGRect)f
{
    var sv = [[CPScrollView alloc] initWithFrame:f];
    [sv setAutoresizingMask:CPViewWidthSizable | CPViewHeightSizable];
    [sv setAutohidesScrollers:YES];
    [[sv contentView] setBackgroundColor:[CPColor whiteColor]];
    var iv = [[CPImageView alloc] initWithFrame:CGRectMake(0, 0, 10, 10)];
    [iv setImageScaling:CPImageScaleAxesIndependently];
    [sv setDocumentView:iv];
    views[name] = iv;
    return sv;
}

- (void)_tab:(CPString)label view:(CPView)v
{
    var item = [[CPTabViewItem alloc] initWithIdentifier:label];
    [item setLabel:label];
    // Inhalt unter die Reiterleiste schieben
    var f = [v frame], wrap = [[CPView alloc] initWithFrame:CGRectMake(0, 0, CGRectGetWidth(f), CGRectGetHeight(f))];
    [v setFrame:CGRectMake(0, 16, CGRectGetWidth(f), CGRectGetHeight(f) - 16)];
    [v setAutoresizingMask:CPViewWidthSizable | CPViewHeightSizable];
    [wrap addSubview:v];
    v = wrap;
    [item setView:v];
    [rightTabs addTabViewItem:item];
}

- (CPScrollView)_sideTab:(CPString)label image:(CPString)name width:(float)W height:(float)H
{
    var v = [[CPView alloc] initWithFrame:CGRectMake(0, 0, W, H)],
        form = [[CPScrollView alloc] initWithFrame:CGRectMake(0, 0, AZSideFormW, H)];
    [form setAutohidesScrollers:YES];
    [form setHasHorizontalScroller:NO];
    [form setAutoresizingMask:CPViewHeightSizable];
    [v addSubview:form];
    [v addSubview:[self _imageScroll:name frame:CGRectMake(AZSideFormW, 0, W - AZSideFormW, H)]];
    [self _tab:label view:v];
    return form;
}

// gemessene Zelldichte aus dem Endothelfoto in beide Zellrechnungen übernehmen
- (void)_useDensity:(float)d
{
    if (!config) return;
    [self _pushFormsIntoConfig];
    config.cxl.endoCellsPerMm = Math.min(4000, Math.max(500, d));
    config.culture.cellsPerMm2 = Math.min(4500, Math.max(300, d));
    [self _pullConfigIntoForms];
    [self setStatus:@"Zelldichte " + d + "/mm² für Crosslinking und Organkultur übernommen."];
}

- (void)_buildResultTabs
{
    var b = [rightTabs bounds],
        W = CGRectGetWidth(b), H = CGRectGetHeight(b) - 30;
    var names = [["Topographie", "maps"], ["Schnittbild", "schematic"], ["Tonometrie", "tonometry"], ["Corvis ST", "corvis"],
                 ["Indentation", "ni"]];
    for (var i = 0; i < names.length; i++)
        [self _tab:names[i][0] view:[self _imageScroll:names[i][1] frame:CGRectMake(0, 0, W, H)]];
    cxlForm = [self _sideTab:@"Crosslinking" image:"cxl" width:W height:H];
    cultureForm = [self _sideTab:@"Organkultur" image:"culture" width:W height:H];

    // Endothelfoto: reine HTML-Ansicht in einer Cappuccino-Hülle
    var ep = [[CPView alloc] initWithFrame:CGRectMake(0, 0, W, H)];
    [self _tab:@"Endothelfoto" view:ep];
    var me = self;
    AZEndoView(ep._DOMElement, function(d) { [me _useDensity:d]; AZFlush(); });

    // Verlauf: Einstellungen oben (aus AZProgressForm), Ergebnis darunter
    var cp = [[CPView alloc] initWithFrame:CGRectMake(0, 0, W, H)];
    progressHeader = [[CPView alloc] initWithFrame:CGRectMake(0, 0, W, AZProgressHeaderH)];
    [progressHeader setAutoresizingMask:CPViewWidthSizable | CPViewMaxYMargin];
    [cp addSubview:progressHeader];
    [cp addSubview:[self _imageScroll:"progress" frame:CGRectMake(0, AZProgressHeaderH, W, H - AZProgressHeaderH)]];
    [self _tab:@"Verlauf" view:cp];

    // Druckreihe: Einstellungen oben (aus AZSeriesForm, nach dem Laden der Standardwerte gebaut), Ergebnis darunter
    var cs = [[CPView alloc] initWithFrame:CGRectMake(0, 0, W, H)];
    seriesHeader = [[CPView alloc] initWithFrame:CGRectMake(0, 0, W, AZSeriesHeaderH)];
    [seriesHeader setAutoresizingMask:CPViewWidthSizable | CPViewMaxYMargin];
    [cs addSubview:seriesHeader];
    var sv = [self _imageScroll:"series" frame:CGRectMake(0, AZSeriesHeaderH, W, H - AZSeriesHeaderH)];
    [cs addSubview:sv];
    [self _tab:@"Druckreihe" view:cs];

    // Kennzahlen
    var c7 = [[CPView alloc] initWithFrame:CGRectMake(0, 0, W, H)];
    var ts = [[CPScrollView alloc] initWithFrame:CGRectMake(0, 0, W, H * 0.6)];
    [ts setAutoresizingMask:CPViewWidthSizable | CPViewHeightSizable | CPViewMaxYMargin];
    [ts setAutohidesScrollers:YES];
    metricsTable = [[CPTableView alloc] initWithFrame:[ts bounds]];
    [metricsTable setUsesAlternatingRowBackgroundColors:YES];
    var cn = [[CPTableColumn alloc] initWithIdentifier:@"name"];
    [[cn headerView] setStringValue:@"Kennzahl"];
    [cn setWidth:380];
    [metricsTable addTableColumn:cn];
    var cv = [[CPTableColumn alloc] initWithIdentifier:@"value"];
    [[cv headerView] setStringValue:@"Wert (vorher → nachher)"];
    [cv setWidth:440];
    [metricsTable addTableColumn:cv];
    metricsSource = [[AZTableSource alloc] init];
    [metricsTable setDataSource:metricsSource];
    [ts setDocumentView:metricsTable];
    [c7 addSubview:ts];
    var ns = [[CPScrollView alloc] initWithFrame:CGRectMake(0, H * 0.6 + 6, W, H * 0.4 - 6)];
    [ns setAutoresizingMask:CPViewWidthSizable | CPViewHeightSizable | CPViewMinYMargin];
    [ns setAutohidesScrollers:YES];
    notesView = [[CPTextView alloc] initWithFrame:[ns bounds]];
    [notesView setEditable:NO];
    [notesView setAutoresizingMask:CPViewWidthSizable];
    [notesView setFont:[CPFont systemFontOfSize:12.0]];
    [ns setDocumentView:notesView];
    [c7 addSubview:ns];
    [self _tab:@"Kennzahlen" view:c7];
}

- (void)_showImage:(CPString)name url:(CPString)url size:(CGSize)size zoom:(float)z
{
    var iv = views[name];
    if (!iv || !url) return;
    var s = CGSizeMake(Math.round(size.width * z), Math.round(size.height * z));
    [iv setFrameSize:s];
    [iv setImage:[[CPImage alloc] initWithContentsOfFile:url size:size]];
}

- (void)_showSVG:(CPString)name svg:(CPString)svg
{
    if (!svg)
    {
        var empty = '<svg xmlns="http://www.w3.org/2000/svg" width="620" height="60"><text x="12" y="34" font-family="Helvetica, Arial, sans-serif" font-size="13" fill="#666666">Nicht berechnet – im Reiter „Auge“ unter Messungen einschalten und simulieren.</text></svg>';
        svg = empty;
    }
    [self _showImage:name url:AZSvgURL(svg) size:AZSvgSize(svg) zoom:1];
}

// --------------------------------------------------------------------------------
// Simulation
// --------------------------------------------------------------------------------

- (void)simulate:(id)sender
{
    if (busy || !config) return;
    [self _pushFormsIntoConfig];
    [self setBusy:YES];
    [self setStatus:@"Finite-Elemente-Rechnung läuft (Vorspannung, Eingriffe, Applanation, Luftstoß, Verlauf) …"];
    var me = self, t0 = Date.now(), payload = AZCopy(config);
    var skey = JSON.stringify(payload);
    AZPost("api/simulate", payload, function(r)
    {
        AZSchemKey = skey;
        AZSchemSeq++;
        [me setBusy:NO];
        [me _showResult:r];
        [me _updateSeriesState];
        [me setStatus:@"Fertig in " + AZFmt((Date.now() - t0) / 1000, 1) + " s (Server " + r.elapsedMs + " ms)." + (r.warnings && r.warnings.length ? "  ⚠ " + r.warnings.length + " Hinweis(e) – siehe Kennzahlen." : "") + (window.AZClamped && window.AZClamped.length ? "  Auf zulässigen Bereich begrenzt: " + window.AZClamped.join(", ") + "." : "")];
    }, function(e)
    {
        [me setBusy:NO];
        [me setStatus:@"Fehler: " + e];
    });
}

- (void)_showResult:(JSObject)r
{
    lastResult = r;
    [self _showSVG:"maps" svg:r.mapsSvg];
    [self _showSVG:"schematic" svg:r.schematicSvg];
    [self _showSVG:"corvis" svg:r.corvisSvg];
    [self _showSVG:"tonometry" svg:r.tonometrySvg];
    [self _showSVG:"ni" svg:r.niSvg];
    [self _showSVG:"cxl" svg:r.cxlSvg || '<svg xmlns="http://www.w3.org/2000/svg" width="760" height="70"><text font-family="Helvetica, Arial, sans-serif" font-size="13" fill="#666666"><tspan x="12" y="30">Crosslinking nicht aktiv &#8211; links &#8222;aktiv&#8220; ankreuzen (epi-off).</tspan></text></svg>'];
    [self _showSVG:"culture" svg:r.cultureSvg || '<svg xmlns="http://www.w3.org/2000/svg" width="760" height="70"><text font-family="Helvetica, Arial, sans-serif" font-size="13" fill="#666666"><tspan x="12" y="30">Organkultur nicht aktiv – links „aktiv“ ankreuzen.</tspan></text></svg>'];
    if (r.progressSvg)
    {
        lastProgressSvg = r.progressSvg;
        lastProgressKey = [self _progressKey];
    }
    if (lastProgressSvg)
        [self _showSVG:"progress" svg:lastProgressSvg];
    else
        [self _showSVG:"progress" svg:'<svg xmlns="http://www.w3.org/2000/svg" width="760" height="70"><text font-family="Helvetica, Arial, sans-serif" font-size="13" fill="#666666"><tspan x="12" y="30">Noch kein Verlauf – oben den Zeitraum wählen und „Jetzt rechnen“ drücken.</tspan><tspan x="12" y="50">Es gelten Auge, Erkrankungen und Eingriffe aus den linken Reitern.</tspan></text></svg>'];
    if (!lastSeries)
        [self _showSVG:"series" svg:'<svg xmlns="http://www.w3.org/2000/svg" width="760" height="70"><text font-family="Helvetica, Arial, sans-serif" font-size="13" fill="#666666"><tspan x="12" y="30">Noch keine Druckreihe – oben den Druckbereich wählen und „Druckreihe rechnen“ drücken.</tspan><tspan x="12" y="50">Es gelten Auge, Erkrankungen, Eingriffe und Messungen aus den linken Reitern.</tspan></text></svg>'];
    var rows = r.metrics.map(function(m) { return [m.name, m.value]; });
    [metricsSource setRows:rows];
    [metricsTable reloadData];
    var txt = "";
    if (r.warnings && r.warnings.length)
        txt += "Warnungen:\n" + r.warnings.map(function(w) { return "  ⚠ " + w; }).join("\n") + "\n\n";
    txt += "Modell und Eingriffe:\n" + (r.notes || []).map(function(n) { return "  • " + n; }).join("\n");
    txt += "\n\nNur für Forschung sowie Aus- und Weiterbildung – kein Medizinprodukt, nicht zur Planung von Behandlungen.";
    [notesView setString:txt];
}

// --------------------------------------------------------------------------------
// Verlauf auf Knopfdruck
// --------------------------------------------------------------------------------

- (void)runProgress:(id)sender
{
    if (busy || !config) return;
    [self _pushFormsIntoConfig];
    var payload = AZCopy(config);
    payload.progression.enable = true;
    [self setBusy:YES];
    [self setStatus:@"Verlauf über " + payload.progression.years + " Jahre läuft (mit allen Messungen) …"];
    var me = self, t0 = Date.now();
    AZPost("api/simulate", payload, function(r)
    {
        [me setBusy:NO];
        [me _showResult:r];
        [me _updateSeriesState];
        for (var i = 0; i < [rightTabs numberOfTabViewItems]; i++)
            if ([[rightTabs tabViewItemAtIndex:i] label] === "Verlauf")
                [rightTabs selectTabViewItemAtIndex:i];
        [me setStatus:@"Verlauf fertig in " + AZFmt((Date.now() - t0) / 1000, 1) + " s."];
    }, function(e)
    {
        [me setBusy:NO];
        [me setStatus:@"Fehler: " + e];
    });
}

// --------------------------------------------------------------------------------
// Druckreihe
// --------------------------------------------------------------------------------

- (void)runSeries:(id)sender
{
    if (busy || !config) return;
    [self _pushFormsIntoConfig];
    var key = JSON.stringify(AZCopy(config));
    var s = config.series, n = Math.floor((s.toMmHg - s.fromMmHg) / Math.max(s.stepMmHg, 0.1) + 1e-9) + 1;
    [self setBusy:YES];
    [self setStatus:@"Druckreihe läuft (" + n + " Stufen, je Stufe Vorspannung, Eingriffe und Messungen) …"];
    var me = self, t0 = Date.now();
    AZPost("api/series", AZCopy(config), function(r)
    {
        [me setBusy:NO];
        lastSeries = r;
        lastSeriesKey = key;
        [me _updateSeriesState];
        [me _showSVG:"series" svg:r.svg];
        for (var i = 0; i < [rightTabs numberOfTabViewItems]; i++)
            if ([[rightTabs tabViewItemAtIndex:i] label] === "Druckreihe")
                [rightTabs selectTabViewItemAtIndex:i];
        [me setStatus:@"Druckreihe fertig in " + AZFmt((Date.now() - t0) / 1000, 1) + " s (" + r.nPoints + " Stufen)." + (r.warnings && r.warnings.length ? "  ⚠ " + r.warnings.join(" ") : "")];
    }, function(e)
    {
        [me setBusy:NO];
        [me setStatus:@"Fehler: " + e];
    });
}

- (void)saveSeriesCSV:(id)sender
{
    if (!lastSeries)
    {
        [self setStatus:@"Bitte zuerst „Druckreihe rechnen“."];
        return;
    }
    var blob = new Blob(["\ufeff" + lastSeries.csv], { type: "text/csv;charset=utf-8" });
    var a = document.createElement("a");
    a.href = URL.createObjectURL(blob);
    a.download = "hornhautzwilling-druckreihe.csv";
    document.body.appendChild(a);
    a.click();
    setTimeout(function() { document.body.removeChild(a); }, 100);
}

- (void)tabView:(CPTabView)tv didSelectTabViewItem:(CPTabViewItem)item
{
    if (tv === rightTabs && [item label] === "Schnittbild")
        [self refreshSchematic];
}

@end
