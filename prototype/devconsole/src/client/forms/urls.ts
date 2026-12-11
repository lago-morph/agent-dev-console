import type { EndpointUrlRow } from "../../shared/rules";
import { box, copyable, el, hint } from "../dom";

const MODE_HINTS: Readonly<Record<string, string>> = {
  async: "SendMessage with configuration.returnImmediately: true",
  sync: "SendMessage",
  "sync-streaming": "SendStreamingMessage",
};

/** Endpoint URL rows (UI-17, UI-22) with Copy buttons. */
export function urlTable(rows: readonly EndpointUrlRow[], showWorker: boolean): HTMLElement {
  if (rows.length === 0) return hint("No Endpoint URLs.");
  const table = el("table", "", "urls");
  const head = el("tr");
  for (const h of [...(showWorker ? ["Worker"] : []), "Runtime Agent", "Endpoint", "Type / modes", "Side", "URL"]) head.append(el("th", h));
  table.append(box("thead", "", head));
  const body = el("tbody");
  for (const r of rows) {
    const tr = el("tr");
    if (showWorker) tr.append(el("td", r.worker, "mono"));
    const modes = r.endpointType === "webhook" ? `${r.modes.join(", ")} — input only, no result retrieval` : r.modes.map((m) => `${m}: ${MODE_HINTS[m] ?? m}`).join("; ");
    tr.append(
      el("td", r.runtimeAgent, "mono"),
      el("td", r.endpoint, "mono"),
      box("td", "", el("div", r.endpointType), el("div", modes, "muted small-text")),
      el("td", r.side),
      box("td", "", r.url === null ? el("span", "disabled — no URL", "muted") : copyable(r.url)),
    );
    body.append(tr);
  }
  table.append(body);
  return box("div", "", table, hint("Callers use A2A 1.0 with header A2A-Version: 1.0."));
}
