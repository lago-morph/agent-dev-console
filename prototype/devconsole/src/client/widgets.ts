import type { ConsoleObject, Flags, Group, Kind, Ref, SecretKeyRef } from "../shared/model";
import { canConnectTo, kindContains } from "../shared/rules";
import { box, checkbox, el, hint, link, select, textInput, type Option } from "./dom";
import { hrefObject, ofKind } from "./state";

/** What a kind form knows about the page it sits in. */
export interface FormContext {
  readonly group: Group;
  readonly all: readonly ConsoleObject[];
  /** The person may update the object (or is creating it). */
  readonly editable: boolean;
  /** Contained lists may not be changed (a user on an object with adminRelate or adminEdit set). */
  readonly locked: boolean;
  /** The object has Admin relate set and the person is a user: contained lists show the lock marker (UI-6). */
  readonly relateLocked: boolean;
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

/** A lock marker on contained lists locked by Admin relate (a read-only object needs none). */
export function lockNote(ctx: FormContext): HTMLElement {
  if (!ctx.relateLocked) return el("span");
  return el("span", `${LOCK} locked (Admin relate)`, "lock");
}

/** The three permission checkboxes (UI-3, UI-6): greyed out for users, Admin relate disabled on Prompt and Credential. */
export function permissionBoxes(flags: Flags, kind: Kind, group: Group): HTMLElement {
  const wrap = el("div", "", "flags");
  const items: [keyof Flags, string][] = [
    ["adminEdit", "Admin edit"],
    ["adminConnect", "Admin connect"],
    ["adminRelate", "Admin relate"],
  ];
  for (const [key, label] of items) {
    const c = checkbox(label, flags[key], (v) => {
      flags[key] = v;
    });
    c.input.disabled = group !== "admin" || (key === "adminRelate" && !kindContains(kind));
    if (key === "adminRelate" && !kindContains(kind)) c.label.title = `A ${kind} contains nothing, so Admin relate has no effect.`;
    else if (group !== "admin") c.label.title = "Only an admin can change the permission flags.";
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
}

export function slotStateFrom(credentialRef: Ref | undefined, secretRef: SecretKeyRef | undefined): SlotState {
  return {
    mode: secretRef !== undefined && credentialRef === undefined ? "secret" : "credential",
    credentialId: credentialRef?.id ?? "",
    secretName: secretRef?.name ?? "",
    secretKey: secretRef?.key ?? "",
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

  const radio = (mode: SlotState["mode"], label: string): HTMLLabelElement => {
    const input = el("input");
    input.type = "radio";
    input.name = radioName;
    input.checked = state.mode === mode;
    input.disabled = ctx.locked;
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
  picker.disabled = ctx.locked;

  const secretName = textInput(state.secretName, "Secret name", (v) => {
    state.secretName = v;
    opts.onChange?.();
  });
  const secretKey = textInput(state.secretKey, "key", (v) => {
    state.secretKey = v;
    opts.onChange?.();
  });
  const credentialPart = box("div", "slot-part", picker);
  if (allowedTypes !== null) credentialPart.append(hint(`Accepted types: ${allowedTypes.join(", ")}`));
  if (creds.length === 0) credentialPart.append(hint("No matching Credential exists yet; create one in the Credentials section."));
  const secretPart = box("div", "slot-part", secretName, " ", secretKey, hint("Not checked or looked up; the Secret must exist in the cluster."));

  function sync(): void {
    credentialPart.hidden = state.mode !== "credential";
    secretPart.hidden = state.mode !== "secret";
  }
  sync();
  wrap.append(box("div", "slot-modes", radio("credential", "Console Credential"), radio("secret", "Kubernetes Secret"), lockNote(ctx)), credentialPart, secretPart);
  return wrap;
}

// ---------------------------------------------------------------------------------------------
// Picker for a list of references (Models, Connections, GitRepositories, Endpoints).

export interface RefPickerOptions {
  readonly ctx: FormContext;
  readonly kind: Kind;
  /** Selected ids in order; mutated in place. */
  readonly selected: string[];
  /** Ids attached when the form opened (adminConnect does not block them). */
  readonly original: ReadonlySet<string>;
  readonly describe?: (o: ConsoleObject) => (Node | string)[];
  readonly onChange?: () => void;
}

export function refPicker(opts: RefPickerOptions): HTMLElement {
  const { ctx, kind, selected } = opts;
  const list = el("div", "", "picker");
  const objects = ofKind(ctx.all, kind);
  if (objects.length === 0) list.append(hint(`No ${kind} exists yet.`));
  for (const o of objects) {
    const connectable = canConnectTo(ctx.group, o) || opts.original.has(o.id);
    const c = checkbox("", selected.includes(o.id), (v) => {
      const at = selected.indexOf(o.id);
      if (v && at < 0) selected.push(o.id);
      if (!v && at >= 0) selected.splice(at, 1);
      opts.onChange?.();
    });
    c.input.disabled = ctx.locked || !connectable;
    c.label.append(link(o.name, hrefObject(o.kind, o.id), "mono"));
    if (o.spec.description !== undefined && o.spec.description !== "") c.label.append(el("span", ` — ${o.spec.description}`, "muted"));
    if (opts.describe !== undefined) c.label.append(" ", ...opts.describe(o));
    if (!connectable) {
      c.label.classList.add("unavailable");
      c.label.title = `Only an admin can attach ${o.kind} '${o.name}' (adminConnect).`;
      c.label.append(" ", el("span", "admin connect only", "badge"));
    }
    list.append(c.label);
  }
  return box("div", "", lockNote(ctx), list);
}
