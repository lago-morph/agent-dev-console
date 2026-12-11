import { MODEL_CREDENTIAL_TYPES, PROVIDER_CONFIG, modelFieldDefs, type FieldDef } from "../../shared/config";
import { PROVIDERS, type ObjectOf, type Provider } from "../../shared/model";
import { box, el, hint, httpsInput, requiredNote, row, select, textArea, textInput } from "../dom";
import { credentialSlot, slotStateFrom, slotValue, type FormContext, type KindForm } from "../widgets";

/** Suggested API endpoints per provider (prototype values). */
const DEFAULT_BASE_URLS: Readonly<Record<Provider, string>> = {
  anthropic: "https://api.anthropic.com",
  bedrock: "https://bedrock-runtime.us-east-1.amazonaws.com",
  openai: "https://api.openai.com/v1",
};

function isProvider(v: string): v is Provider {
  return PROVIDERS.some((p) => p === v);
}

const defaultText = (d: FieldDef): string => (d.default === undefined ? "" : String(d.default));

/** Field values as typed in the form (empty = not stored). */
function initialFields(provider: Provider, stored: Readonly<Record<string, string | number | boolean>> | undefined): Map<string, string> {
  const values = new Map<string, string>();
  for (const d of modelFieldDefs(provider)) {
    const v = stored?.[d.name];
    if (v !== undefined) values.set(d.name, String(v));
    else if (d.required === true) values.set(d.name, defaultText(d));
  }
  return values;
}

function toStored(d: FieldDef, raw: string): string | number | boolean {
  if (d.type === "boolean") return raw === "true";
  if (d.type === "integer") {
    const n = Number(raw);
    return Number.isInteger(n) && raw.trim() !== "" ? n : raw;
  }
  return raw;
}

/** Model (UI-19): provider, model, API endpoint, credential and provider-specific fields. */
export function modelForm(obj: ObjectOf<"Model"> | null, ctx: FormContext): KindForm {
  let provider: Provider = obj?.spec.provider ?? "anthropic";
  let modelId = obj?.spec.modelId ?? PROVIDER_CONFIG[provider].models[0] ?? "";
  let baseUrl = obj?.spec.baseUrl ?? DEFAULT_BASE_URLS[provider];
  let values = initialFields(provider, obj?.spec.fields);
  const slot = slotStateFrom(obj?.spec.credentialRef, obj?.spec.secretRef, obj?.spec.credentialAdminRelate);

  const modelHolder = el("div");
  const fieldsHolder = el("div", "", "provider-fields");
  const hostPart = (url: string): string => url.replace(/^https:\/\//, "");
  const baseUrlField = httpsInput(baseUrl, hostPart(DEFAULT_BASE_URLS[provider]), (v) => {
    baseUrl = v;
  });
  const baseUrlInput = baseUrlField.input;
  baseUrlInput.classList.add("wide");

  const renderModels = (): void => {
    const ids = [...PROVIDER_CONFIG[provider].models];
    if (!ids.includes(modelId) && modelId !== "") ids.push(modelId);
    const s = select(
      ids.map((m) => ({ value: m, label: PROVIDER_CONFIG[provider].models.includes(m) ? m : `${m} (not available)` })),
      modelId,
      (v) => {
        modelId = v;
      },
    );
    s.classList.add("mono");
    modelHolder.replaceChildren(s);
  };

  const renderFields = (): void => {
    fieldsHolder.replaceChildren(el("h4", `${PROVIDER_CONFIG[provider].label} settings`), hint("Empty fields are not stored; the placeholder shows the default."));
    for (const d of modelFieldDefs(provider)) {
      const current = values.get(d.name) ?? "";
      const set = (v: string): void => {
        values.set(d.name, v);
      };
      let control: HTMLElement;
      if (d.type === "boolean") {
        control = select(
          [
            { value: "", label: `unset${d.default === undefined ? "" : ` (default ${String(d.default)})`}` },
            { value: "true", label: "true" },
            { value: "false", label: "false" },
          ],
          current,
          set,
        );
      } else if (d.type === "enum") {
        control = select([{ value: "", label: `unset${d.default === undefined ? "" : ` (default ${String(d.default)})`}` }, ...(d.values ?? []).map((v) => ({ value: v, label: v }))], current, set);
      } else if (d.type === "json") {
        const area = textArea(current, 2, set);
        area.placeholder = '{"key": "value"}';
        area.classList.add("mono");
        control = area;
      } else {
        const input = textInput(current, defaultText(d), set);
        if (d.type === "integer") {
          input.type = "number";
          input.step = "1";
        }
        if (d.type === "decimal") input.inputMode = "decimal";
        control = input;
      }
      fieldsHolder.append(row(`${d.name}${d.required === true ? " *" : ""}`, control, el("span", d.type, "muted small-text type-note")));
    }
  };

  const providerSelect = select(
    PROVIDERS.map((p) => ({ value: p, label: PROVIDER_CONFIG[p].label })),
    provider,
    (v) => {
      if (!isProvider(v) || v === provider) return;
      const newDefs = new Map(modelFieldDefs(v).map((d) => [d.name, d]));
      const oldDefs = new Map(modelFieldDefs(provider).map((d) => [d.name, d]));
      const lost = [...values.entries()].filter(([name, val]) => val !== "" && newDefs.get(name)?.type !== oldDefs.get(name)?.type).map(([name]) => name);
      if (lost.length > 0 && !window.confirm(`Changing the provider erases these fields: ${lost.join(", ")}. Continue?`)) {
        providerSelect.value = provider;
        return;
      }
      const kept = new Map<string, string>();
      for (const [name, val] of values) if (!lost.includes(name) && newDefs.has(name)) kept.set(name, val);
      for (const d of modelFieldDefs(v)) if (d.required === true && (kept.get(d.name) ?? "") === "") kept.set(d.name, defaultText(d));
      if (baseUrl === "" || baseUrl === DEFAULT_BASE_URLS[provider]) {
        baseUrl = DEFAULT_BASE_URLS[v];
        baseUrlInput.value = hostPart(baseUrl);
      }
      baseUrlInput.placeholder = hostPart(DEFAULT_BASE_URLS[v]);
      provider = v;
      values = kept;
      if (!PROVIDER_CONFIG[v].models.includes(modelId)) modelId = PROVIDER_CONFIG[v].models[0] ?? "";
      renderModels();
      renderFields();
    },
  );

  renderModels();
  renderFields();
  const fields = box(
    "div",
    "",
    row("Provider", providerSelect),
    row("Model", modelHolder),
    row("API endpoint *", baseUrlField.field),
    row("Credential *", credentialSlot(slot, { ctx, allowedTypes: MODEL_CREDENTIAL_TYPES, originalId: obj?.spec.credentialRef?.id ?? null })),
    fieldsHolder,
    requiredNote(),
  );
  return {
    fields,
    collect: () => {
      const stored: Record<string, string | number | boolean> = {};
      for (const d of modelFieldDefs(provider)) {
        const raw = values.get(d.name) ?? "";
        if (raw.trim() !== "") stored[d.name] = toStored(d, raw);
      }
      return { provider, modelId, baseUrl, ...slotValue(slot), credentialAdminRelate: slot.adminRelate ? true : undefined, fields: stored };
    },
  };
}
