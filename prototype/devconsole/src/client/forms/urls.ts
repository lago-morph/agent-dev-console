import type { EndpointUrlRow } from "../../shared/rules";
import { badge, box, copyable, el, hint } from "../dom";

const MODE_HINTS: readonly (readonly [string, string])[] = [
  ["async", "SendMessage with configuration.returnImmediately: true"],
  ["sync", "SendMessage"],
  ["sync-streaming", "SendStreamingMessage"],
];

/** How a caller uses each served mode (A2A 1.0), shown once under a URL table. */
function callerHints(rows: readonly EndpointUrlRow[]): HTMLElement {
  const used = new Set(rows.flatMap((r) => (r.endpointType === "webhook" ? [] : r.modes)));
  const list = el("ul", "", "mode-hints");
  for (const [mode, text] of MODE_HINTS) {
    if (used.has(mode)) list.append(box("li", "", el("strong", mode), `: ${text}`));
  }
  if (rows.some((r) => r.endpointType === "webhook")) list.append(box("li", "", el("strong", "webhook"), ": async only — input only, no result retrieval"));
  return box("div", "hint", "Callers use A2A 1.0 with header A2A-Version: 1.0.", list);
}

/**
 * Endpoint URL rows (UI-17, UI-22) with Copy buttons. On a Worker page the rows name the Endpoint;
 * on an Endpoint page (`byWorker`) they name the subscribing Worker instead.
 */
export function urlTable(rows: readonly EndpointUrlRow[], byWorker: boolean): HTMLElement {
  if (rows.length === 0) return hint("No Endpoint URLs.");
  const table = el("table", "", "urls");
  const head = el("tr");
  for (const h of [byWorker ? "Worker" : "Endpoint", "Runtime Agent", "Type", "Modes", "Side", "URL"]) head.append(el("th", h));
  table.append(box("thead", "", head));
  const body = el("tbody");
  for (const r of rows) {
    const tr = el("tr");
    const modes = box("td", "muted small-text");
    r.modes.forEach((m, i) => modes.append(i === 0 ? "" : ", ", el("span", m, "nowrap")));
    if (r.endpointType === "webhook") modes.append(" (input only)");
    tr.append(
      el("td", byWorker ? r.worker : r.endpoint, "mono nowrap"),
      el("td", r.runtimeAgent, "mono nowrap"),
      box("td", "nowrap", badge(r.endpointType)),
      modes,
      el("td", r.side, "nowrap"),
      box("td", "", r.url === null ? el("span", "disabled — no URL", "muted") : copyable(r.url)),
    );
    body.append(tr);
  }
  table.append(body);
  return box("div", "", box("div", "table-scroll", table), callerHints(rows));
}
