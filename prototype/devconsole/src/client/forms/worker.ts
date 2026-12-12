import { HARNESS_IMAGE } from "../../shared/config";
import type { ConsoleObject, ObjectOf, PromptChainItem, RelRef } from "../../shared/model";
import { canConnectTo, endpointUrlRows, renderSystemPrompt } from "../../shared/rules";
import { badge, box, button, card, el, hint, row, select, textArea, type Option } from "../dom";
import { findById, ofKind } from "../state";
import { isRelateLocked, refPicker, relateToggle, type FormContext, type KindForm } from "../widgets";
import { modesText } from "./endpoint";
import { urlTable } from "./urls";

type ChainDraft = ({ kind: "prompt"; promptId: string } | { kind: "text"; text: string }) & { adminRelate: boolean };

function toChain(items: readonly PromptChainItem[]): ChainDraft[] {
  return items.map((i) =>
    i.promptRef !== undefined ? { kind: "prompt", promptId: i.promptRef.id, adminRelate: i.adminRelate === true } : { kind: "text", text: i.text ?? "", adminRelate: i.adminRelate === true },
  );
}

const copyRefs = (refs: readonly RelRef[] | undefined): RelRef[] => (refs ?? []).map((r) => ({ ...r }));

function endpointDetails(o: ConsoleObject): (Node | string)[] {
  if (o.kind !== "Endpoint") return [];
  const s = o.spec;
  const sides = [s.internal ? "internal" : "", s.external ? "external" : ""].filter((x) => x !== "");
  return [badge(s.type), " ", el("span", modesText(s.type), "muted small-text nowrap"), " ", sides.length === 0 ? badge("Disabled", "warn") : badge(sides.join(" + "))];
}

/** Worker (UI-7): system prompt chain, Models (Runtime Agents), Connections, GitRepositories, Endpoints. */
export function workerForm(obj: ObjectOf<"Worker"> | null, ctx: FormContext): KindForm {
  const spec = obj?.spec;
  const chain = toChain(spec?.systemPrompt ?? []);
  const originalPrompts = new Set(chain.flatMap((c) => (c.kind === "prompt" ? [c.promptId] : [])));
  const modelRefs = copyRefs(spec?.modelRefs);
  const connectionRefs = copyRefs(spec?.connectionRefs);
  const gitRefs = copyRefs(spec?.gitRepositoryRefs);
  const endpointRefs = copyRefs(spec?.endpointRefs);
  const prompts = ofKind(ctx.all, "Prompt");

  const promptOptions = (current: string): Option[] =>
    prompts.map((p) => {
      const ok = canConnectTo(ctx.group, p) || originalPrompts.has(p.id) || p.id === current;
      return { value: p.id, label: `${p.name}${ok ? "" : " — admin connect only"}`, disabled: !ok };
    });

  // ---- system prompt chain
  const chainList = el("ol", "", "chain");
  const renderChain = (): void => {
    chainList.replaceChildren();
    if (chain.length === 0) chainList.append(hint("The system prompt is empty."));
    chain.forEach((item, i) => {
      const li = el("li", "", "chain-item");
      const locked = isRelateLocked(ctx, item.adminRelate);
      let body: HTMLElement;
      if (item.kind === "prompt") {
        const s = select(promptOptions(item.promptId), item.promptId, (v) => {
          item.promptId = v;
        });
        if (findById(ctx.all, item.promptId) === undefined) {
          const missing = el("option", `(missing ${item.promptId})`);
          missing.value = item.promptId;
          s.append(missing);
          s.value = item.promptId;
        }
        s.disabled = locked;
        body = box("div", "", el("span", "Prompt ", "muted"), s);
      } else {
        const area = textArea(item.text, 3, (v) => {
          item.text = v;
        });
        area.disabled = locked;
        body = box("div", "", el("span", "Inline text", "muted"), area);
      }
      const move = (delta: number): void => {
        const j = i + delta;
        const other = chain[j];
        if (other === undefined) return;
        chain[j] = item;
        chain[i] = other;
        renderChain();
      };
      const up = button("↑", () => move(-1), "small");
      const down = button("↓", () => move(1), "small");
      const remove = button("Remove", () => {
        chain.splice(i, 1);
        renderChain();
      }, "small danger");
      // Locked entries can still be moved; they cannot be edited or removed.
      up.disabled = i === 0;
      down.disabled = i === chain.length - 1;
      remove.disabled = locked;
      up.title = "Move up";
      down.title = "Move down";
      const relate = relateToggle(ctx, item.adminRelate, (v) => {
        item.adminRelate = v;
      });
      li.append(body, box("div", "chain-buttons", up, down, remove, relate));
      chainList.append(li);
    });
  };
  const firstAvailable = promptOptions("").find((o) => o.disabled !== true)?.value ?? "";
  const addPromptSelect = select([{ value: "", label: "— choose a Prompt —" }, ...promptOptions("")], firstAvailable);
  const addPrompt = button("Add Prompt", () => {
    if (addPromptSelect.value === "") return;
    chain.push({ kind: "prompt", promptId: addPromptSelect.value, adminRelate: false });
    renderChain();
  }, "small");
  const addText = button("Add inline text", () => {
    chain.push({ kind: "text", text: "", adminRelate: false });
    renderChain();
  }, "small");
  renderChain();

  // ---- models and their Runtime Agents
  const modelInfo = el("ul", "", "agents");
  const renderModelInfo = (): void => {
    modelInfo.replaceChildren();
    const worker = ctx.getName() === "" ? "<worker>" : ctx.getName();
    if (modelRefs.length === 0) modelInfo.append(el("li", "No Models selected — this Worker will have no runnable agents.", "warning"));
    for (const { id } of modelRefs) {
      const m = findById(ctx.all, id);
      if (m === undefined || m.kind !== "Model") continue;
      modelInfo.append(
        box("li", "", el("code", `${worker}-${m.name}`), " — API ", el("code", m.spec.baseUrl), el("span", ": these APIs are permitted for this Worker's agents.", "muted")),
      );
    }
  };
  renderModelInfo();
  ctx.onNameChange(renderModelInfo);

  const originals = (refs: readonly RelRef[]): ReadonlySet<string> => new Set(refs.map((r) => r.id));
  const relateHint = hint(
    ctx.group === "admin"
      ? "Admin relate on an entry stops users changing or removing that entry."
      : `Entries marked ${"\u{1F512}"} Admin relate were locked by an admin: you cannot change or remove them.`,
  );
  const fields = box(
    "div",
    "",
    relateHint,
    box("div", "subsection", el("h4", "System prompt"), chainList, box("div", "inline", addPromptSelect, " ", addPrompt, " ", addText)),
    box(
      "div",
      "subsection",
      el("h4", "Models"),
      refPicker({ ctx, kind: "Model", selected: modelRefs, original: originals(modelRefs), onChange: renderModelInfo }),
      el("p", "Runtime Agents (one per Model):", "small-text"),
      modelInfo,
    ),
    box("div", "subsection", el("h4", "Connections"), refPicker({ ctx, kind: "Connection", selected: connectionRefs, original: originals(connectionRefs) })),
    box("div", "subsection", el("h4", "GitRepositories"), refPicker({ ctx, kind: "GitRepository", selected: gitRefs, original: originals(gitRefs) })),
    box("div", "subsection", el("h4", "Endpoints (subscriptions)"), refPicker({ ctx, kind: "Endpoint", selected: endpointRefs, original: originals(endpointRefs), describe: endpointDetails })),
    row("Harness", el("code", HARNESS_IMAGE), hint("The single platform harness (read-only).")),
  );

  let derived: HTMLElement | undefined;
  if (obj !== null) {
    const urls = obj.spec.modelRefs.length === 0 ? hint("This Worker has no Models, so it has no Runtime Agents and no Endpoint URLs.") : urlTable(endpointUrlRows(obj, ctx.all), false);
    const rendered = el("pre", renderSystemPrompt(obj, ctx.all), "prompt-preview");
    derived = box("div", "", card("Endpoint URLs (as saved)", urls), card("Rendered system prompt (as saved)", rendered));
  }

  return {
    fields,
    derived,
    collect: () => ({
      systemPrompt: chain.map((c) => ({ ...(c.kind === "prompt" ? { promptRef: { id: c.promptId } } : { text: c.text }), adminRelate: c.adminRelate ? true : undefined })),
      modelRefs,
      connectionRefs,
      gitRepositoryRefs: gitRefs,
      endpointRefs,
    }),
    confirmSave: () => modelRefs.length > 0 || window.confirm("No Models selected — this Worker will have no runnable agents. Save anyway?"),
  };
}
