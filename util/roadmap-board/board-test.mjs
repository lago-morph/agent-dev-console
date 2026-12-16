// Headless test of the page: drag-and-drop, insert, rename, tentative, Save, saved JSON.
// No npm dependencies: Chromium over the DevTools protocol (Node 22's WebSocket).
// Usage: node util/roadmap-board/board-test.mjs   (CHROME=<path to chrome> to override)
// Starts server.py --no-auth on 127.0.0.1 with a synthetic snapshot; touches no beads.
import { spawn } from "node:child_process";
import { mkdtempSync, readFileSync, writeFileSync, existsSync } from "node:fs";
import { tmpdir, homedir } from "node:os";
import { join, dirname } from "node:path";
import { fileURLToPath } from "node:url";
import assert from "node:assert/strict";

const here = dirname(fileURLToPath(import.meta.url));
const chrome = process.env.CHROME ?? join(homedir(), ".cache/ms-playwright/chromium-1255/chrome-linux64/chrome");
const dir = mkdtempSync(join(tmpdir(), "roadmap-board-test-"));
const port = 18000 + Math.floor(Math.random() * 1000);
const snapshot = {
  taken_at: "2026-12-16T00:00:00Z",
  rectangles: [
    { epic: "e-2", kind: "release", version: "0.2", name: "", title: "Release 0.2 (roadmap)" },
    { epic: "e-3", kind: "release", version: "0.3", name: "events", title: "Release 0.3 (roadmap): events" },
    { epic: "e-b", kind: "fixed", label: "backlog", name: "Backlog", title: "Backlog" },
  ],
  cards: [
    { id: "e-2.1", title: "one", parent: "e-2", tentative: false, stages: ["idea"], description: "first\nline" },
    { id: "e-2.10", title: "ten", parent: "e-2", tentative: false, stages: [], description: "" },
    { id: "e-2.2", title: "two", parent: "e-2", tentative: true, stages: [], description: "" },
    { id: "e-3.1", title: "three", parent: "e-3", tentative: false, stages: [], description: "" },
    { id: "e-b.1", title: "backlog one", parent: "e-b", tentative: false, stages: [], description: "" },
  ],
};
writeFileSync(join(dir, "snapshot.json"), JSON.stringify(snapshot));
const saved = join(dir, "saved.json");

const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const server = spawn("python3", [join(here, "server.py"), "--no-auth", "--port", String(port),
  "--snapshot", join(dir, "snapshot.json"), "--saved", saved], { stdio: "ignore" });
const browser = spawn(chrome, ["--headless=new", "--no-sandbox", "--disable-gpu", "--remote-debugging-port=0",
  `--user-data-dir=${join(dir, "profile")}`, "about:blank"], { stdio: "ignore" });
try {
  let wsUrl;
  for (let i = 0; i < 100 && !wsUrl; i++) {
    await sleep(100);
    const f = join(dir, "profile", "DevToolsActivePort");
    if (existsSync(f)) {
      const [p] = readFileSync(f, "utf8").split("\n");
      const list = await (await fetch(`http://127.0.0.1:${p}/json/list`)).json();
      wsUrl = list.find((t) => t.type === "page")?.webSocketDebuggerUrl;
    }
  }
  assert.ok(wsUrl, "Chromium did not start");
  const ws = new WebSocket(wsUrl);
  await new Promise((r) => ws.addEventListener("open", r));
  let seq = 0;
  const pending = new Map();
  ws.addEventListener("message", (m) => { const d = JSON.parse(m.data); pending.get(d.id)?.(d); });
  const cdp = (method, params = {}) => new Promise((res) => { const id = ++seq; pending.set(id, res); ws.send(JSON.stringify({ id, method, params })); });
  const js = async (expr) => {
    const r = await cdp("Runtime.evaluate", { expression: expr, awaitPromise: true, returnByValue: true });
    if (r.result.exceptionDetails) throw new Error(JSON.stringify(r.result.exceptionDetails));
    return r.result.result.value;
  };
  await cdp("Page.navigate", { url: `http://127.0.0.1:${port}/` });
  for (let i = 0; i < 50 && !(await js("document.querySelectorAll('.card').length")); i++) await sleep(100);

  // Cards sorted by id (natural order) inside a rectangle.
  assert.deepEqual(await js(`[...document.querySelectorAll('[data-key="e-2"] .card')].map(c => c.dataset.id)`), ["e-2.1", "e-2.2", "e-2.10"]);
  // Drag e-2.1 to the backlog with real DragEvents and a DataTransfer.
  const drag = (id, key) => js(`(() => {
    const dt = new DataTransfer(), card = document.querySelector('[data-id="${id}"]'), box = document.querySelector('[data-key="${key}"]');
    card.dispatchEvent(new DragEvent('dragstart', { bubbles: true, dataTransfer: dt }));
    box.dispatchEvent(new DragEvent('dragover', { bubbles: true, cancelable: true, dataTransfer: dt }));
    box.dispatchEvent(new DragEvent('drop', { bubbles: true, cancelable: true, dataTransfer: dt }));
    card.dispatchEvent(new DragEvent('dragend', { bubbles: true, dataTransfer: dt }));
  })()`);
  await drag("e-2.1", "e-b");
  assert.deepEqual(await js(`[...document.querySelectorAll('[data-key="e-b"] .card')].map(c => c.dataset.id)`), ["e-2.1", "e-b.1"]);
  // Insert a release before 0.2: the new one is 0.2, the old 0.2 and 0.3 become 0.3 and 0.4.
  await js(`document.querySelectorAll('.insert')[0].click()`);
  assert.deepEqual(await js(`[...document.querySelectorAll('.rect.release .ver')].map(e => e.textContent)`), ["Release 0.2", "Release 0.3", "Release 0.4"]);
  await drag("e-3.1", "new-1");
  // Name the new release and rename the old 0.3.
  const name = (i, v) => js(`(() => { const e = document.querySelectorAll('.rect.release input')[${i}]; e.value = ${JSON.stringify(v)}; e.dispatchEvent(new Event('input')); })()`);
  await name(0, "split off");
  await name(2, "events and RBAC");
  // Toggle tentative twice on one card (back to the start: not recorded) and once on another.
  await js(`document.querySelector('[data-id="e-2.10"] .tbtn').click()`);
  await js(`document.querySelector('[data-id="e-2.10"] .tbtn').click()`);
  await js(`document.querySelector('[data-id="e-2.2"] .tbtn').click()`);
  // Clicking a card shows its description, read-only.
  await js(`document.querySelector('[data-id="e-2.1"] .t').click()`);
  assert.equal(await js(`document.querySelector('#dlg').open && document.querySelector('#dlg-body').textContent`), "first\nline");
  await js(`document.querySelector('#dlg-close').click()`);
  // Nothing is written before Save.
  assert.equal(existsSync(saved), false);
  await js(`document.querySelector('#save').click()`);
  for (let i = 0; i < 50 && !existsSync(saved); i++) await sleep(100);
  const d = JSON.parse(readFileSync(saved, "utf8"));
  assert.deepEqual(d.releases.map((r) => [r.key, r.epic, r.version, r.name, r.was_version, r.was_name]), [
    ["new-1", null, "0.2", "split off", null, null],
    ["e-2", "e-2", "0.3", "", "0.2", ""],
    ["e-3", "e-3", "0.4", "events and RBAC", "0.3", "events"],
  ]);
  assert.deepEqual(d.moves.map((m) => [m.id, m.from, m.to]), [["e-2.1", "e-2", "e-b"], ["e-3.1", "e-3", "new-1"]]);
  assert.deepEqual(d.tentative, [{ id: "e-2.2", tentative: false }]);
  assert.match(d.saved_at, /^\d{4}-\d\d-\d\dT/);
  assert.match(await js(`document.querySelector('#status').textContent`), /^Saved/);
  if (process.env.SCREENSHOT) {
    const shot = await cdp("Page.captureScreenshot", { format: "png" });
    writeFileSync(process.env.SCREENSHOT, Buffer.from(shot.result.data, "base64"));
  }
  ws.close();
  console.log("ok: drag-and-drop, insert, rename, tentative, description, save");
} finally {
  browser.kill();
  server.kill();
}
