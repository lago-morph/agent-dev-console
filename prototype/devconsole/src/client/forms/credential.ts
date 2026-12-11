import { api } from "@lago-morph/prototype-framework/client";
import { CREDENTIAL_TYPES, type CredentialType, type ObjectOf } from "../../shared/model";
import { canDisplayValue } from "../../shared/rules";
import type { CredentialValue } from "../../shared/types";
import { box, button, el, errorView, hint, row, select } from "../dom";
import type { FormContext, KindForm } from "../widgets";

function isCredentialType(v: string): v is CredentialType {
  return CREDENTIAL_TYPES.some((t) => t === v);
}

/** "whsec_" + base64 of 32 random bytes (browser only, UI-12). */
export function generateSecret(): string {
  const bytes = crypto.getRandomValues(new Uint8Array(32));
  let binary = "";
  for (const b of bytes) binary += String.fromCharCode(b);
  return `whsec_${btoa(binary)}`;
}

/**
 * Credential: type (fixed after create) and value. The value is masked, revealed only through
 * Display, held only in this form (gone on navigation) and sent only when changed.
 */
export function credentialForm(obj: ObjectOf<"Credential"> | null, ctx: FormContext): KindForm {
  let type: CredentialType = obj?.spec.type ?? "api-key";
  let changed = false;
  const typeSelect = select(
    CREDENTIAL_TYPES.map((t) => ({ value: t, label: t })),
    type,
    (v) => {
      if (isCredentialType(v)) type = v;
    },
  );
  typeSelect.disabled = obj !== null;
  const typeRow = row("Type", typeSelect);
  if (obj !== null) typeRow.append(hint("The type cannot be changed after the Credential is created."));

  const status = el("div");
  const fields = box("div", "", typeRow);

  const mayDisplay = obj === null || canDisplayValue(ctx.group, obj);
  if (!mayDisplay) {
    const masked = el("input");
    masked.type = "text";
    masked.value = "•••• (admin only)";
    masked.disabled = true;
    masked.setAttribute("aria-label", "Value");
    fields.append(row("Value", masked, hint("Only an admin can display or set this value (adminEdit).")));
    return { fields, collect: () => ({ type }), value: () => undefined };
  }

  const input = el("input");
  input.type = "password";
  input.autocomplete = "off";
  input.className = "mono wide";
  input.setAttribute("aria-label", "Value");
  input.placeholder = obj === null ? "the secret value" : "unchanged — Display to reveal, or type a new value";
  input.addEventListener("input", () => {
    changed = true;
  });
  const display = button(obj === null ? "Show" : "Display", () => {
    status.replaceChildren();
    if (input.type === "text") {
      input.type = "password";
      display.textContent = obj === null ? "Show" : "Display";
      return;
    }
    if (obj === null || changed) {
      input.type = "text";
      display.textContent = "Hide";
      return;
    }
    display.disabled = true;
    api<CredentialValue>(`/credentials/${encodeURIComponent(obj.id)}/value`)
      .then((r) => {
        if (!changed) input.value = r.value ?? "";
        input.type = "text";
        display.textContent = "Hide";
        if (r.value === null) status.append(hint("No value is stored."));
      })
      .catch((error: unknown) => status.append(errorView(error)))
      .finally(() => {
        display.disabled = false;
      });
  });
  const generate = button("Generate", () => {
    input.value = generateSecret();
    changed = true;
  });
  generate.title = "whsec_ + base64 of 32 random bytes, generated in this browser";
  fields.append(
    row("Value", box("div", "inline", input, " ", display, " ", generate), status, hint(obj === null ? "Required. Never shown in lists." : "Sent only when changed. Never shown in lists.")),
  );
  return {
    fields,
    collect: () => ({ type }),
    value: () => (changed ? input.value : undefined),
  };
}
