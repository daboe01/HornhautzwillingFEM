// Copyright © 2026 Prof. Dr. Daniel Böhringer, Klinik für Augenheilkunde, Universitätsklinikum Freiburg.
// Alle Rechte vorbehalten. Nur für Forschung sowie Aus- und Weiterbildung, kein Medizinprodukt.
//
// Referenztest: rechnet alle Vorlagen der Oberfläche (web/Presets.j) über den Server und vergleicht jede Kennzahl mit
// testdata/referenz.json. Findet auch Änderungen, die noch in den Toleranzen der Validierung liegen.
//
//   node tests/referenz.mjs          prüfen (Fehler = Rückgabewert 1)
//   node tests/referenz.mjs --neu    absichtlich geänderte Ergebnisse als neue Referenz übernehmen
//   --server URL  laufenden Server verwenden      --bericht DATEI  Abweichungen als Markdown schreiben
import { readFileSync, writeFileSync, mkdtempSync, rmSync, existsSync } from "node:fs";
import { execFileSync, spawn } from "node:child_process";
import { tmpdir } from "node:os";
import { join, dirname } from "node:path";
import { fileURLToPath } from "node:url";

const wurzel = join(dirname(fileURLToPath(import.meta.url)), "..");
const datei = join(wurzel, "testdata", "referenz.json");
const arg = (n) => { const i = process.argv.indexOf(n); return i < 0 ? null : process.argv[i + 1]; };
const neu = process.argv.includes("--neu");

// Erlaubte Abweichung einer Zahl: 0,5 % oder eine Einheit der letzten gezeigten Stelle (Rundung, andere Prozessoren)
const REL = 0.005;
const ZAHL = /[+−-]?\d+(?:,\d+)?/g;
const wert = (s) => parseFloat(s.replace("−", "-").replace(",", "."));
const stellen = (s) => (s.split(",")[1] || "").length;
const geruest = (s) => s.replace(ZAHL, "#");

export function vergleiche(soll, ist, name = "") {
  if (geruest(soll) !== geruest(ist)) return false;
  const a = soll.match(ZAHL) || [], b = ist.match(ZAHL) || [];
  return a.every((s, i) => {
    let d = Math.abs(wert(s) - wert(b[i]));
    // Astigmatismus "Zylinder × Achse": Achse ist periodisch und bei kleinem Zylinder schlecht bestimmt
    if (name.startsWith("Hornhautastigmatismus") && i % 2 === 1) {
      d = Math.min(d % 180, 180 - (d % 180));
      const cyl = wert(a[i - 1]);
      return cyl < 0.1 || d <= Math.max(1, 0.5 / cyl) + 1e-9;
    }
    return d <= Math.max(REL * Math.abs(wert(s)), 1.01 * 10 ** -stellen(s));
  });
}

async function hauptlauf() {
  let url = arg("--server"), proc = null, tmp = null;
  if (!url) {
    tmp = mkdtempSync(join(tmpdir(), "hhz-"));
    const exe = join(tmp, process.platform === "win32" ? "server.exe" : "server");
    execFileSync("go", ["build", "-o", exe, "./cmd/server"], { cwd: wurzel, stdio: "inherit" });
    const port = 20000 + Math.floor(Math.random() * 20000);
    url = `http://127.0.0.1:${port}`;
    proc = spawn(exe, ["-addr", `127.0.0.1:${port}`, "-web", join(wurzel, "web")], { stdio: "ignore" });
  }
  try {
    let standard = null;
    for (let i = 0; i < 100 && !standard; i++) {
      try { standard = (await (await fetch(url + "/api/defaults")).json()).config; } catch { await new Promise((r) => setTimeout(r, 100)); }
    }
    if (!standard) throw new Error("Server antwortet nicht: " + url);
    const seite = await fetch(url + "/");
    if (!seite.ok || !(await seite.text()).includes("<html")) throw new Error("Oberfläche wird nicht ausgeliefert");
    const vorlagen = new Function(readFileSync(join(wurzel, "web", "Presets.j"), "utf8") + "\nreturn AZPresets();")();
    const ist = {};
    for (const [name, setze] of vorlagen) {
      const c = structuredClone(standard);
      setze(c);
      const t0 = Date.now();
      const antwort = await fetch(url + "/api/simulate", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(c) });
      const text = await antwort.text();
      if (!antwort.ok) throw new Error(`${name}: HTTP ${antwort.status} ${text.slice(0, 300)}`);
      const r = JSON.parse(text);
      if (r.error) throw new Error(`${name}: ${r.error}`);
      if (name in ist) throw new Error("Vorlage doppelt: " + name);
      ist[name] = { kennzahlen: Object.fromEntries(r.metrics.map((m) => [m.name, m.value])), warnungen: r.warnings || [] };
      console.log(`${((Date.now() - t0) / 1000).toFixed(1).padStart(6)} s  ${name}`);
    }
    const soll = existsSync(datei) ? JSON.parse(readFileSync(datei, "utf8")) : {};
    const ab = [];
    for (const n of new Set([...Object.keys(soll), ...Object.keys(ist)])) {
      if (!ist[n]) { ab.push([n, "ganze Vorlage", "vorhanden", "fehlt"]); continue; }
      if (!soll[n]) { ab.push([n, "ganze Vorlage", "keine Referenz", "neu"]); continue; }
      const a = soll[n].kennzahlen, b = ist[n].kennzahlen;
      for (const k of new Set([...Object.keys(a), ...Object.keys(b)]))
        if (!(k in a) || !(k in b) || !vergleiche(a[k], b[k], k)) ab.push([n, k, a[k] ?? "–", b[k] ?? "–"]);
      const wa = soll[n].warnungen.join(" / "), wb = ist[n].warnungen.join(" / ");
      if (!vergleiche(wa, wb)) ab.push([n, "Warnungen", wa || "keine", wb || "keine"]);
    }
    const zahl = Object.values(ist).reduce((s, v) => s + Object.keys(v.kennzahlen).length, 0);
    const kopf = `${Object.keys(ist).length} Vorlagen, ${zahl} Kennzahlen, ${ab.length} Abweichungen`;
    const z = (s) => String(s).replaceAll("|", "\\|");
    const md = `### Referenztest: ${kopf}\n\n` + (ab.length ? "| Vorlage | Kennzahl | Referenz | jetzt |\n| --- | --- | --- | --- |\n" + ab.map((a) => `| ${a.map(z).join(" | ")} |`).join("\n") + "\n" : "Alle Kennzahlen stimmen mit der Referenz überein.\n");
    if (arg("--bericht")) writeFileSync(arg("--bericht"), md, { flag: "a" });
    for (const [n, k, a, b] of ab) console.log(`\n${n}\n  ${k}\n    Referenz: ${a}\n    jetzt:    ${b}`);
    console.log("\n" + kopf);
    if (neu) { writeFileSync(datei, JSON.stringify(ist, null, 1) + "\n"); console.log("Neue Referenz geschrieben: testdata/referenz.json"); return 0; }
    if (ab.length) console.log("Absichtlich? Dann: node tests/referenz.mjs --neu und die geänderte testdata/referenz.json mit einchecken.");
    return ab.length ? 1 : 0;
  } finally {
    proc?.kill();
    if (tmp) rmSync(tmp, { recursive: true, force: true });
  }
}

if (process.argv[1] === fileURLToPath(import.meta.url)) process.exitCode = await hauptlauf().catch((e) => { console.error("Fehler: " + e.message); return 1; });
