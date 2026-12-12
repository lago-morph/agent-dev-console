import { ENDPOINT_CREDENTIAL_TYPE, ENDPOINT_DEFAULT_SIDES, ENDPOINT_MODES, INBOUND_BASE_URLS } from "../../shared/config";
import { ENDPOINT_TYPES, type EndpointType, type ObjectOf } from "../../shared/model";
import { endpointSubscriberRows } from "../../shared/rules";
import { badge, box, card, checkbox, el, hint, httpsInput, link, requiredNote, row, select, textArea, textInput } from "../dom";
import { hrefObject, ofKind } from "../state";
import { credentialSlot, isRelateLocked, slotStateFrom, slotValue, type FormContext, type KindForm } from "../widgets";
import { urlTable } from "./urls";

function isEndpointType(v: string): v is EndpointType {
  return ENDPOINT_TYPES.some((t) => t === v);
}

export const modesText = (type: EndpointType): string => ENDPOINT_MODES[type].join(", ");

/** Endpoint (UI-21, UI-22): type, credential, Internal/External, webhook settings; subscribers and URLs. */
export function endpointForm(obj: ObjectOf<"Endpoint"> | null, ctx: FormContext): KindForm {
  const spec = obj?.spec;
  let type: EndpointType = spec?.type ?? "open";
  let internal: boolean = spec?.internal ?? ENDPOINT_DEFAULT_SIDES.internal;
  let external: boolean = spec?.external ?? ENDPOINT_DEFAULT_SIDES.external;
  let configUrl = spec?.webhook?.externalConfigUrl ?? "";
  let includeHeaders = (spec?.webhook?.payload?.includeHeaders ?? []).join(", ");
  let preamble = spec?.webhook?.payload?.preamble ?? "";
  const slot = slotStateFrom(spec?.credentialRef, spec?.secretRef, spec?.credentialAdminRelate);
  const originalCredential = spec?.credentialRef?.id ?? null;

  const modes = el("p", "", "hint");
  const slotHolder = el("div");
  const webhookSection = el("div", "", "subsection");
  const status = el("div", "", "inline");

  const renderStatus = (): void => {
    status.replaceChildren();
    if (!internal && !external) status.append(badge("Disabled", "warn"), " ", el("span", "Neither side is enabled: subscriptions are kept but no URL is served.", "muted"));
    if (type === "open" && external) status.append(el("p", "Warning: Anyone on the internet can call subscribed agents (open Endpoint with External enabled).", "warning"));
  };

  const renderType = (): void => {
    modes.textContent = `Served modes: ${modesText(type)}${type === "webhook" ? " — input only, no result retrieval" : ""}`;
    if (type === "open") {
      slotHolder.replaceChildren(row("Credential", hint("An open Endpoint has no credential.")));
    } else {
      const want = ENDPOINT_CREDENTIAL_TYPE[type];
      slotHolder.replaceChildren(row("Credential *", credentialSlot(slot, { ctx, allowedTypes: [want], originalId: originalCredential })), requiredNote());
    }
    webhookSection.hidden = type !== "webhook";
    renderStatus();
  };

  const typeSelect = select(
    ENDPOINT_TYPES.map((t) => ({ value: t, label: `${t} — ${modesText(t)}` })),
    type,
    (v) => {
      if (!isEndpointType(v)) return;
      type = v;
      renderType();
    },
  );

  typeSelect.disabled = isRelateLocked(ctx, slot.adminRelate);
  if (typeSelect.disabled) typeSelect.title = "The credential relationship is locked by an admin (Admin relate), so the type cannot change.";

  const internalBox = checkbox(`Internal (${INBOUND_BASE_URLS.internal})`, internal, (v) => {
    internal = v;
    renderStatus();
  });
  const externalBox = checkbox(`External (${INBOUND_BASE_URLS.external})`, external, (v) => {
    external = v;
    renderStatus();
  });
  const sides = box("fieldset", "sides", el("legend", "Exposure"), internalBox.label, externalBox.label, status);

  const configField = httpsInput(configUrl, "github.com/acme/widgets/settings/hooks", (v) => {
    configUrl = v;
  });
  configField.input.classList.add("wide");
  const headersInput = textInput(includeHeaders, "X-GitHub-Event, X-GitHub-Delivery", (v) => {
    includeHeaders = v;
  });
  headersInput.classList.add("wide");
  const preambleArea = textArea(preamble, 3, (v) => {
    preamble = v;
  });
  webhookSection.append(
    el("h4", "Webhook"),
    row("External system config page URL", configField.field),
    row("Include headers", headersInput, hint("Comma-separated header names passed to the agent with the payload.")),
    row(
      "Preamble",
      preambleArea,
      hint("Text placed before the webhook payload in the message the agent receives, e.g. \"A GitHub webhook event was received for acme/widgets.\" Optional."),
    ),
  );

  renderType();
  const fields = box("div", "", row("Type", typeSelect, modes), slotHolder, sides, webhookSection);

  let derived: HTMLElement | undefined;
  if (obj !== null) {
    const subscribers = ofKind(ctx.all, "Worker").filter((w) => w.spec.endpointRefs.some((r) => r.id === obj.id));
    const subList = el("ul");
    for (const w of subscribers) subList.append(box("li", "", link(w.name, hrefObject("Worker", w.id), "mono")));
    derived = card(
      "Subscribers and URLs",
      el("p", `Type ${obj.spec.type}; modes ${modesText(obj.spec.type)}; ${obj.spec.internal || obj.spec.external ? `enabled: ${[obj.spec.internal ? "internal" : "", obj.spec.external ? "external" : ""].filter((s) => s !== "").join(", ")}` : "Disabled"} (as saved).`),
      subscribers.length === 0 ? hint("No Worker subscribes to this Endpoint.") : subList,
      urlTable(endpointSubscriberRows(obj, ctx.all), true),
    );
  }

  return {
    fields,
    derived,
    collect: () => {
      const headers = includeHeaders
        .split(",")
        .map((h) => h.trim())
        .filter((h) => h !== "");
      const payload = headers.length === 0 && preamble === "" ? undefined : { includeHeaders: headers.length === 0 ? undefined : headers, preamble: preamble === "" ? undefined : preamble };
      const webhook = type === "webhook" && (configUrl !== "" || payload !== undefined) ? { externalConfigUrl: configUrl === "" ? undefined : configUrl, payload } : undefined;
      return { type, internal, external, ...(type === "open" ? {} : { ...slotValue(slot), credentialAdminRelate: slot.adminRelate ? true : undefined }), webhook };
    },
  };
}
