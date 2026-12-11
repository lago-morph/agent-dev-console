import { api } from "@lago-morph/prototype-framework/client";
import { KIND_DEFAULT_FLAGS } from "../shared/config";
import type { ConsoleObject, Flags, Kind, WriteRequest } from "../shared/model";
import { canCreateKind, canEdit, canRelate, deleteDenials, referrersOf, runtimeAgentIds } from "../shared/rules";
import type { ObjectResult } from "../shared/types";
import { badge, box, button, el, errorView, hint, link, row, textArea, textInput } from "./dom";
import { connectionForm, gitRepositoryForm } from "./forms/egress";
import { credentialForm } from "./forms/credential";
import { endpointForm } from "./forms/endpoint";
import { modelForm } from "./forms/model";
import { promptForm } from "./forms/prompt";
import { workerForm } from "./forms/worker";
import { KIND_LABELS, hrefList, hrefNew, hrefObject, nameOf, ofKind, type AppState } from "./state";
import { permissionBoxes, type FormContext, type KindForm } from "./widgets";

/** What pages need from the shell. */
export interface Shell {
  readonly state: AppState;
  /** Goes to a hash route and re-renders with fresh data, showing an optional notice. */
  go(hash: string, notice?: string): void;
}

function flagBadges(flags: Flags): HTMLElement {
  const wrap = el("span", "", "flag-badges");
  if (flags.adminEdit) wrap.append(badge("adminEdit", "flag"));
  if (flags.adminConnect) wrap.append(badge("adminConnect", "flag"));
  if (flags.adminRelate) wrap.append(badge("adminRelate", "flag"));
  if (!flags.adminEdit && !flags.adminConnect && !flags.adminRelate) wrap.append(el("span", "—", "muted"));
  return wrap;
}

function summary(o: ConsoleObject): (Node | string)[] {
  switch (o.kind) {
    case "Worker":
      return [`${o.spec.modelRefs.length} model(s), ${o.spec.endpointRefs.length} endpoint(s)`];
    case "Prompt":
      return [o.spec.format ?? "markdown"];
    case "Model":
      return [el("code", `${o.spec.provider}/${o.spec.modelId}`)];
    case "Connection":
      return [el("code", o.spec.egress.origins.map((x) => x.origin).join(", "))];
    case "GitRepository":
      return [el("code", o.spec.url)];
    case "Endpoint":
      return [badge(o.spec.type), " ", !o.spec.internal && !o.spec.external ? badge("Disabled", "warn") : [o.spec.internal ? "internal" : "", o.spec.external ? "external" : ""].filter((s) => s !== "").join(" + ")];
    case "Credential":
      return [badge(o.spec.type)];
  }
}

/** Per-kind list (UI-2): name, description, flags, used-by count; New only when the group may create the kind. */
export function listPage(shell: Shell, kind: Kind): HTMLElement {
  const { group, objects } = shell.state;
  const page = el("div");
  const head = box("div", "page-head", el("h2", KIND_LABELS[kind]));
  if (canCreateKind(group, kind)) head.append(link(`New ${kind}`, hrefNew(kind), "button primary"));
  else head.append(el("span", `Only an admin can create a ${kind}.`, "muted"));
  page.append(head);
  const items = ofKind(objects, kind);
  if (items.length === 0) {
    page.append(hint(`No ${kind} yet.`));
    return page;
  }
  const table = el("table", "", "list");
  const hr = el("tr");
  for (const h of ["Name", "Description", "Details", "Flags", "Used by"]) hr.append(el("th", h));
  table.append(box("thead", "", hr));
  const body = el("tbody");
  for (const o of items) {
    const refs = referrersOf(o.id, objects);
    const used = el("td", String(refs.length));
    used.title = refs.join(", ");
    body.append(
      box(
        "tr",
        "",
        box("td", "", link(o.name, hrefObject(o.kind, o.id), "mono")),
        el("td", o.spec.description ?? ""),
        box("td", "", ...summary(o)),
        box("td", "", flagBadges(o.spec.permissions)),
        used,
      ),
    );
  }
  table.append(body);
  page.append(table);
  return page;
}

function kindForm(kind: Kind, obj: ConsoleObject | null, ctx: FormContext): KindForm {
  switch (kind) {
    case "Worker":
      return workerForm(obj !== null && obj.kind === "Worker" ? obj : null, ctx);
    case "Prompt":
      return promptForm(obj !== null && obj.kind === "Prompt" ? obj : null, ctx);
    case "Model":
      return modelForm(obj !== null && obj.kind === "Model" ? obj : null, ctx);
    case "Connection":
      return connectionForm(obj !== null && obj.kind === "Connection" ? obj : null, ctx);
    case "GitRepository":
      return gitRepositoryForm(obj !== null && obj.kind === "GitRepository" ? obj : null, ctx);
    case "Endpoint":
      return endpointForm(obj !== null && obj.kind === "Endpoint" ? obj : null, ctx);
    case "Credential":
      return credentialForm(obj !== null && obj.kind === "Credential" ? obj : null, ctx);
  }
}

/** What a delete removes (UI-15). */
function deleteMessage(o: ConsoleObject, all: readonly ConsoleObject[]): string {
  const head = `Delete ${o.kind} '${o.name}'?`;
  switch (o.kind) {
    case "Worker": {
      const agents = runtimeAgentIds(o.name, o.spec.modelRefs, new Map(all.map((x) => [x.id, x])));
      const subs = o.spec.endpointRefs.map((r) => nameOf(all, r.id));
      return `${head}\n\nThis also removes its Runtime Agents (${agents.length === 0 ? "none" : agents.join(", ")}) and its Endpoint subscriptions (${subs.length === 0 ? "none" : subs.join(", ")}).`;
    }
    case "Credential":
      return `${head}\n\nIts value is deleted as well.`;
    case "Endpoint":
      return `${head}\n\nIts credential is kept.`;
    default:
      return head;
  }
}

/** Detail / edit / create form for any kind. */
export function detailPage(shell: Shell, kind: Kind, obj: ConsoleObject | null): HTMLElement {
  const { group, objects } = shell.state;
  const page = el("div");
  const title = obj === null ? `New ${kind}` : `${kind} `;
  const head = box("div", "page-head", box("h2", "", title, obj === null ? "" : el("code", obj.name)), link(`← ${KIND_LABELS[kind]}`, hrefList(kind)));
  page.append(head);

  if (obj === null && !canCreateKind(group, kind)) {
    page.append(el("p", `Only an admin can create a ${kind}.`, "notice"));
    return page;
  }
  const editable = obj === null || canEdit(group, obj);
  const locked = obj !== null && !canRelate(group, obj);

  let name = obj?.name ?? "";
  let description = obj?.spec.description ?? "";
  const flags: Flags = { ...(obj?.spec.permissions ?? KIND_DEFAULT_FLAGS[kind]) };
  const nameListeners: (() => void)[] = [];
  const ctx: FormContext = { group, all: objects, editable, locked, relateLocked: locked && obj !== null && obj.spec.permissions.adminRelate, getName: () => name, onNameChange: (fn) => nameListeners.push(fn) };

  if (!editable) page.append(el("p", "Only an admin can edit this resource", "notice"));
  else if (locked) page.append(el("p", "This object has Admin relate set: its contained lists are locked (\u{1F512}). Other fields stay editable.", "notice"));

  const nameInput = textInput(name, "lowercase-dns-label", (v) => {
    name = v;
    for (const fn of nameListeners) fn();
  });
  nameInput.classList.add("mono");
  const descInput = textArea(description, 2, (v) => {
    description = v;
  });
  const form = kindForm(kind, obj, ctx);
  const fieldset = box("fieldset", "form-fields", row("Name", nameInput), row("Description", descInput), form.fields);
  fieldset.disabled = !editable;

  const errors = el("div");
  const actions = box("div", "actions", permissionBoxes(flags, kind, group));
  if (editable) {
    const save = button(obj === null ? "Create" : "Save", () => {
      errors.replaceChildren();
      if (form.confirmSave !== undefined && !form.confirmSave()) return;
      const request: WriteRequest = {
        name,
        spec: { ...form.collect(), description: description === "" ? undefined : description, permissions: flags },
        value: form.value?.(),
      };
      save.disabled = true;
      const call = obj === null ? api<ObjectResult>(`/objects/${kind}`, { method: "POST", body: request }) : api<ObjectResult>(`/objects/${kind}/${encodeURIComponent(obj.id)}`, { method: "PUT", body: request });
      call
        .then((r) => shell.go(hrefObject(kind, r.object.id), `${kind} '${r.object.name}' ${obj === null ? "created" : "saved"}.`))
        .catch((error: unknown) => {
          errors.append(errorView(error));
          save.disabled = false;
        });
    }, "primary");
    actions.append(save);
  }
  if (obj !== null && deleteDenials(group, obj).length === 0) {
    const del = button("Delete", () => {
      errors.replaceChildren();
      if (!window.confirm(deleteMessage(obj, objects))) return;
      api<null>(`/objects/${kind}/${encodeURIComponent(obj.id)}`, { method: "DELETE" })
        .then(() => shell.go(hrefList(kind), `${kind} '${obj.name}' deleted.`))
        .catch((error: unknown) => errors.append(errorView(error)));
    }, "danger");
    actions.append(del);
  }
  page.append(box("section", "card", fieldset, actions, errors));

  if (obj !== null) {
    const refs = referrersOf(obj.id, objects);
    if (refs.length > 0) page.append(hint(`Used by: ${refs.join(", ")} (it cannot be deleted while in use).`));
  }
  if (form.derived !== undefined) page.append(form.derived);
  return page;
}
