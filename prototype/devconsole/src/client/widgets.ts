import type { ConsoleObject, Flags, Group, Kind, Ref, RelRef, SecretKeyRef } from "../shared/model";
import { canConnectTo } from "../shared/rules";
import { box, checkbox, el, hint, link, restrictedInput, select, type Option } from "./dom";
import { hrefObject, ofKind } from "./state";

/** What a kind form knows about the page it sits in. */
export interface FormContext {
  readonly group: Group;
  readonly all: readonly ConsoleObject[];
  /** The person may update the object (or is creating it). */
  readonly editable: boolean;
  /** The name currently typed in the form. */
  readonly getName: () => string;
  /** Registers a callback run when the name input changes. */
  readonly onNameChange: (fn: () => void) => void;
}

/** The part of a form a kind adds to the common fields. */
export interface KindForm {
  /** Editable fields (disabled as a whole when read-only). */
  readonly fields: HTMLElement;
  /** Read-only, derived sections shown below the form (stay usable when read-only). */
  readonly derived?: HTMLElement | undefined;
  /** The kind-specific part of the spec (description and permissions are added by the page). */
  collect(): Record<string, unknown>;
  /** A new Credential value, only when it was changed. */
  value?(): string | undefined;
  /** Extra confirmation before saving; false cancels. */
  confirmSave?(): boolean;
}

export const LOCK = "\u{1F512}";

/** A user may not change a relationship whose Admin relate is set. */
export const isRelateLocked = (ctx: FormContext, adminRelate: boolean | undefined): boolean => ctx.group !== "admin" && adminRelate === true;

/**
 * The Admin relate checkbox of one relationship: an admin sets or clears it; a user sees it
 * greyed out, with a lock when it is set (that relationship cannot be changed or removed).
 */
export function relateToggle(ctx: FormContext, value: boolean, onChange: (v: boolean) => void): HTMLLabelElement {
  const locked = isRelateLocked(ctx, value);
  const c = checkbox(locked ? `${LOCK} Admin relate` : "Admin relate", value, onChange);
  c.input.disabled = ctx.group !== "admin";
  c.label.classList.add("relate");
  c.label.title =
    ctx.group === "admin"
      ? "When set, a user cannot change or remove this relationship."
      : locked
        ? "Set by an admin: only an admin can change or remove this relationship."
        : "Only an admin can set Admin relate.";
  return c.label;
}

/** The two object permission checkboxes (UI-3): greyed out for users. */
export function permissionBoxes(flags: Flags, group: Group): HTMLElement {
  const wrap = el("div", "", "flags");
  const items: [keyof Flags, string][] = [
    ["adminEdit", "Admin edit"],
    ["adminConnect", "Admin connect"],
  ];
  for (const [key, label] of items) {
    const c = checkbox(label, flags[key], (v) => {
      flags[key] = v;
    });
    c.input.disabled = group !== "admin";
    if (group !== "admin") c.label.title = "Only an admin can change the permission flags.";
    wrap.append(c.label);
  }
  return wrap;
}

// ---------------------------------------------------------------------------------------------
// Credential slot (UI-5, FR-048): a console Credential or a Kubernetes Secret name + key.

export interface SlotState {
  mode: "credential" | "secret";
  credentialId: string;
  secretName: string;
  secretKey: string;
  /** Admin relate on this credential relationship. */
  adminRelate: boolean;
}

export function slotStateFrom(credentialRef: Ref | undefined, secretRef: SecretKeyRef | undefined, adminRelate: boolean | undefined = false): SlotState {
  return {
    mode: secretRef !== undefined && credentialRef === undefined ? "secret" : "credential",
    credentialId: credentialRef?.id ?? "",
    secretName: secretRef?.name ?? "",
    secretKey: secretRef?.key ?? "",
    adminRelate: adminRelate === true,
  };
}

export function slotValue(s: SlotState): { credentialRef?: Ref; secretRef?: SecretKeyRef } {
  if (s.mode === "credential") return s.credentialId === "" ? {} : { credentialRef: { id: s.credentialId } };
  if (s.secretName === "" && s.secretKey === "") return {};
  return { secretRef: { name: s.secretName, key: s.secretKey } };
}

let slotCounter = 0;

export interface SlotOptions {
  readonly ctx: FormContext;
  /** Credential types the slot accepts; null = any type. */
  readonly allowedTypes: readonly string[] | null;
  /** The Credential attached when the form opened (stays selectable even with adminConnect). */
  readonly originalId: string | null;
  readonly onChange?: () => void;
}

export function credentialSlot(state: SlotState, opts: SlotOptions): HTMLElement {
  const { ctx, allowedTypes } = opts;
  const radioName = `slot-${++slotCounter}`;
  const wrap = el("div", "", "slot");
  const locked = isRelateLocked(ctx, state.adminRelate);

  const radio = (mode: SlotState["mode"], label: string): HTMLLabelElement => {
    const input = el("input");
    input.type = "radio";
    input.name = radioName;
    input.checked = state.mode === mode;
    input.disabled = locked;
    input.addEventListener("change", () => {
      if (!input.checked) return;
      state.mode = mode;
      sync();
      opts.onChange?.();
    });
    return box("label", "check", input, ` ${label}`);
  };

  const creds = ofKind(ctx.all, "Credential").filter((c) => allowedTypes === null || allowedTypes.includes(c.spec.type) || c.id === state.credentialId);
  const options: Option[] = [{ value: "", label: "— choose a Credential —" }];
  for (const c of creds) {
    const connectable = canConnectTo(ctx.group, c) || c.id === opts.originalId;
    const wrongType = allowedTypes !== null && !allowedTypes.includes(c.spec.type);
    options.push({
      value: c.id,
      label: `${c.name} (${c.spec.type})${connectable ? "" : " — admin connect only"}${wrongType ? " — wrong type" : ""}`,
      disabled: !connectable,
    });
  }
  const picker = select(options, state.credentialId, (v) => {
    state.credentialId = v;
    opts.onChange?.();
  });
  picker.disabled = locked;

  const secretName = restrictedInput(state.secretName, "Secret name", /[a-z0-9.-]/, true, (v) => {
    state.secretName = v;
    opts.onChange?.();
  });
  const secretKey = restrictedInput(state.secretKey, "key", /[-._a-zA-Z0-9]/, false, (v) => {
    state.secretKey = v;
    opts.onChange?.();
  });
  const credentialPart = box("div", "slot-part", picker);
  if (allowedTypes !== null) credentialPart.append(hint(`Accepted types: ${allowedTypes.join(", ")}`));
  if (creds.length === 0) credentialPart.append(hint("No matching Credential exists yet; create one in the Credentials section."));
  secretName.disabled = locked;
  secretKey.disabled = locked;
  const secretPart = box(
    "div",
    "slot-part",
    secretName,
    " ",
    secretKey,
    hint("Secret name: lowercase letters, digits, '-' and '.'. Key: letters, digits, '-', '_' and '.'. Not checked or looked up; the Secret must exist in the cluster."),
  );

  function sync(): void {
    credentialPart.hidden = state.mode !== "credential";
    secretPart.hidden = state.mode !== "secret";
  }
  sync();
  const relate = relateToggle(ctx, state.adminRelate, (v) => {
    state.adminRelate = v;
    opts.onChange?.();
  });
  wrap.append(box("div", "slot-modes", radio("credential", "Console Credential"), radio("secret", "Kubernetes Secret"), relate), credentialPart, secretPart);
  return wrap;
}

// ---------------------------------------------------------------------------------------------
// Picker for a list of references (Models, Connections, GitRepositories, Endpoints).

export interface RefPickerOptions {
  readonly ctx: FormContext;
  readonly kind: Kind;
  /** Selected references in order, each with its Admin relate flag; mutated in place. */
  readonly selected: RelRef[];
  /** Ids attached when the form opened (adminConnect does not block them). */
  readonly original: ReadonlySet<string>;
  readonly describe?: (o: ConsoleObject) => (Node | string)[];
  readonly onChange?: () => void;
}

/** One row per object of the kind: tick to attach it; an attached one has its own Admin relate. */
export function refPicker(opts: RefPickerOptions): HTMLElement {
  const { ctx, kind, selected } = opts;
  const list = el("div", "", "picker");
  const objects = ofKind(ctx.all, kind);
  const render = (): void => {
    list.replaceChildren();
    if (objects.length === 0) list.append(hint(`No ${kind} exists yet.`));
    for (const o of objects) {
      const ref = selected.find((r) => r.id === o.id);
      const connectable = canConnectTo(ctx.group, o) || opts.original.has(o.id);
      const locked = ref !== undefined && isRelateLocked(ctx, ref.adminRelate);
      const c = checkbox("", ref !== undefined, (v) => {
        const at = selected.findIndex((r) => r.id === o.id);
        if (v && at < 0) selected.push({ id: o.id });
        if (!v && at >= 0) selected.splice(at, 1);
        render();
        opts.onChange?.();
      });
      c.input.disabled = locked || (ref === undefined && !connectable);
      c.label.append(link(o.name, hrefObject(o.kind, o.id), "mono"));
      if (o.spec.description !== undefined && o.spec.description !== "") c.label.append(el("span", ` — ${o.spec.description}`, "muted"));
      if (opts.describe !== undefined) c.label.append(" ", ...opts.describe(o));
      if (!connectable && ref === undefined) {
        c.label.classList.add("unavailable");
        c.label.title = `Only an admin can attach ${o.kind} '${o.name}' (adminConnect).`;
        c.label.append(" ", el("span", "admin connect only", "badge"));
      }
      const line = box("div", "picker-row", c.label);
      if (ref !== undefined) {
        line.append(
          relateToggle(ctx, ref.adminRelate === true, (v) => {
            ref.adminRelate = v || undefined;
            opts.onChange?.();
          }),
        );
      }
      list.append(line);
    }
  };
  render();
  return list;
}
