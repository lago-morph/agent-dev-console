import {
  ENDPOINT_CREDENTIAL_TYPE,
  ENDPOINT_MODES,
  INBOUND_BASE_URLS,
  KIND_DEFAULT_FLAGS,
  MODEL_CREDENTIAL_TYPES,
  PROVIDER_CONFIG,
  modelFieldDefs,
} from "./config";
import type { z } from "zod";
import {
  FORBIDDEN_INCLUDE_HEADERS,
  NAME_PATTERN,
  PROMPT_MAX_BYTES,
  RESERVED_ENDPOINT_NAMES,
  specSchemas,
  type ConsoleObject,
  type EgressOrigin,
  type Flags,
  type Group,
  type Kind,
  type ObjectOf,
  type SpecByKind,
} from "./model";

/** A candidate object being written (no timestamps yet). */
export type Candidate = { [K in Kind]: { readonly id: string; readonly kind: K; readonly name: string; readonly spec: SpecByKind[K] } }[Kind];

export type DenialReason = "adminEdit" | "adminConnect" | "adminRelate" | "adminOnlyKind" | "flagsAdminOnly" | "credentialValue";
export interface Denial {
  readonly reason: DenialReason;
  readonly message: string;
}

const label = (o: { kind: Kind; name: string }): string => `${o.kind} '${o.name}'`;
const byId = (all: readonly ConsoleObject[]): Map<string, ConsoleObject> => new Map(all.map((o) => [o.id, o]));
const sameFlags = (a: Flags, b: Flags): boolean => a.adminEdit === b.adminEdit && a.adminConnect === b.adminConnect;

// ---------------------------------------------------------------------------------------------
// Parsing

export type ParseResult = { ok: true; object: Candidate } | { ok: false; errors: string[] };

const listed = (list: readonly string[], value: string): boolean => list.includes(value);

function parseFailure(error: z.ZodError): ParseResult {
  return { ok: false, errors: error.issues.map((i) => `${i.path.length > 0 ? i.path.join(".") : "spec"}: ${i.message}`) };
}

/** Parses a raw spec against its kind's schema into a candidate object; drops empty Model fields (never stored). */
export function parseObject(kind: Kind, id: string, name: string, raw: unknown): ParseResult {
  switch (kind) {
    case "Worker": {
      const r = specSchemas.Worker.safeParse(raw);
      return r.success ? { ok: true, object: { id, kind, name, spec: r.data } } : parseFailure(r.error);
    }
    case "Prompt": {
      const r = specSchemas.Prompt.safeParse(raw);
      return r.success ? { ok: true, object: { id, kind, name, spec: r.data } } : parseFailure(r.error);
    }
    case "Model": {
      const r = specSchemas.Model.safeParse(raw);
      if (!r.success) return parseFailure(r.error);
      const { fields, ...rest } = r.data;
      if (fields === undefined) return { ok: true, object: { id, kind, name, spec: rest } };
      const kept = Object.fromEntries(Object.entries(fields).filter(([, v]) => !(typeof v === "string" && v.trim() === "")));
      return { ok: true, object: { id, kind, name, spec: { ...rest, fields: kept } } };
    }
    case "Connection": {
      const r = specSchemas.Connection.safeParse(raw);
      return r.success ? { ok: true, object: { id, kind, name, spec: r.data } } : parseFailure(r.error);
    }
    case "GitRepository": {
      const r = specSchemas.GitRepository.safeParse(raw);
      return r.success ? { ok: true, object: { id, kind, name, spec: r.data } } : parseFailure(r.error);
    }
    case "Endpoint": {
      const r = specSchemas.Endpoint.safeParse(raw);
      return r.success ? { ok: true, object: { id, kind, name, spec: r.data } } : parseFailure(r.error);
    }
    case "Credential": {
      const r = specSchemas.Credential.safeParse(raw);
      return r.success ? { ok: true, object: { id, kind, name, spec: r.data } } : parseFailure(r.error);
    }
  }
}

// ---------------------------------------------------------------------------------------------
// Relations

export interface Relation {
  /** Where the relation lives in the container, for messages. */
  readonly slot: string;
  readonly targetId: string;
}

/** Every relation (reference to another console object) an object holds. */
export function relationsOf(o: Candidate | ConsoleObject): Relation[] {
  switch (o.kind) {
    case "Worker": {
      const s = o.spec;
      return [
        ...s.systemPrompt.flatMap((item, i) => (item.promptRef === undefined ? [] : [{ slot: `systemPrompt[${i}]`, targetId: item.promptRef.id }])),
        ...s.modelRefs.map((r) => ({ slot: "models", targetId: r.id })),
        ...s.connectionRefs.map((r) => ({ slot: "connections", targetId: r.id })),
        ...s.gitRepositoryRefs.map((r) => ({ slot: "gitRepositories", targetId: r.id })),
        ...s.endpointRefs.map((r) => ({ slot: "endpoints", targetId: r.id })),
      ];
    }
    case "Model":
    case "Endpoint":
      return o.spec.credentialRef === undefined ? [] : [{ slot: "credential", targetId: o.spec.credentialRef.id }];
    case "Connection":
      return bindingsOf(o.spec.egress.origins).flatMap((b) => (b.credentialId === null ? [] : [{ slot: `binding ${b.key}`, targetId: b.credentialId }]));
    case "GitRepository":
      return o.spec.auth?.credentialRef === undefined ? [] : [{ slot: "credential", targetId: o.spec.auth.credentialRef.id }];
    case "Prompt":
    case "Credential":
      return [];
  }
}

interface BindingView {
  readonly key: string;
  readonly credentialId: string | null;
}

function bindingsOf(origins: readonly EgressOrigin[]): BindingView[] {
  return origins.flatMap((o) =>
    o.rules.flatMap((r) => {
      const b = r.credentialBinding;
      if (b === undefined) return [];
      return [{ key: `${o.name}/${r.name}`, credentialId: b.credentialRef?.id ?? null }];
    }),
  );
}

/**
 * The relationships of an object that have Admin relate set, each as a signature of everything a
 * user may not change about it. Prompt chain entries keep their order; other lists are sorted.
 */
export function lockedRelations(o: Candidate | ConsoleObject): string[] {
  switch (o.kind) {
    case "Worker": {
      const s = o.spec;
      const chain = s.systemPrompt.filter((i) => i.adminRelate === true).map((i) => `systemPrompt ${JSON.stringify(i.promptRef === undefined ? { text: i.text } : { prompt: i.promptRef.id })}`);
      const lists: [string, readonly { id: string; adminRelate?: boolean | undefined }[]][] = [
        ["models", s.modelRefs],
        ["connections", s.connectionRefs],
        ["gitRepositories", s.gitRepositoryRefs],
        ["endpoints", s.endpointRefs],
      ];
      const refs = lists.flatMap(([slot, list]) => list.filter((r) => r.adminRelate === true).map((r) => `${slot} ${r.id}`));
      return [...chain, ...refs.sort()];
    }
    case "Model":
    case "Endpoint":
      return o.spec.credentialAdminRelate === true ? [`credential ${JSON.stringify([o.spec.credentialRef ?? null, o.spec.secretRef ?? null])}`] : [];
    case "Connection":
      return o.spec.egress.origins
        .flatMap((origin) =>
          origin.rules.flatMap((r) =>
            r.credentialBinding?.adminRelate === true ? [`binding ${JSON.stringify([origin.name, origin.origin, r.name, r.pathMatch, r.path, r.methods, r.credentialBinding])}`] : [],
          ),
        )
        .sort();
    case "GitRepository":
      return o.spec.auth?.adminRelate === true ? [`credential ${JSON.stringify([o.spec.url, o.spec.auth])}`] : [];
    case "Prompt":
    case "Credential":
      return [];
  }
}

/** Objects that reference the given object, e.g. ["Worker 'review'"]. */
export function referrersOf(id: string, all: readonly ConsoleObject[]): string[] {
  return all.filter((o) => o.id !== id && relationsOf(o).some((r) => r.targetId === id)).map(label);
}

// ---------------------------------------------------------------------------------------------
// Authorization (FR-010…FR-023, DM-INV-07…13, 23)

export const canCreateKind = (group: Group, kind: Kind): boolean => group === "admin" || !KIND_DEFAULT_FLAGS[kind].adminEdit;
export const canEdit = (group: Group, o: ConsoleObject): boolean => group === "admin" || !o.spec.permissions.adminEdit;
export const canConnectTo = (group: Group, target: ConsoleObject): boolean => group === "admin" || !target.spec.permissions.adminConnect;
export const canDisplayValue = (group: Group, credential: ConsoleObject): boolean => canEdit(group, credential);

/** Why a user may not delete this object (empty when allowed). Relationships are checked by deleteBlockers. */
export function deleteDenials(group: Group, o: ConsoleObject): Denial[] {
  if (group === "admin") return [];
  if (o.spec.permissions.adminEdit) return [{ reason: "adminEdit", message: `Only an admin can delete ${label(o)} (adminEdit).` }];
  return [];
}

/** The relationships that stop anyone deleting an object: objects it holds and objects that hold it. */
export function deleteBlockers(o: ConsoleObject, all: readonly ConsoleObject[]): { contains: string[]; referrers: string[] } {
  const objects = byId(all);
  const contains = [...new Set(relationsOf(o).map((r) => r.targetId))].map((id) => {
    const t = objects.get(id);
    return t === undefined ? `missing object ${id}` : label(t);
  });
  return { contains, referrers: referrersOf(o.id, all) };
}

/** Why the group may not make this create (before = null) or update. Empty when allowed. */
export function writeDenials(group: Group, before: ConsoleObject | null, after: Candidate, all: readonly ConsoleObject[], valueChanged: boolean): Denial[] {
  if (group === "admin") return [];
  const denials: Denial[] = [];
  const objects = byId(all);
  if (before === null) {
    if (!canCreateKind(group, after.kind)) {
      denials.push({ reason: "adminOnlyKind", message: `Only an admin can create a ${after.kind}.` });
      return denials;
    }
    if (!sameFlags(after.spec.permissions, KIND_DEFAULT_FLAGS[after.kind])) {
      denials.push({ reason: "flagsAdminOnly", message: "Only an admin can set the permission flags." });
    }
  } else {
    if (before.spec.permissions.adminEdit) {
      denials.push({ reason: "adminEdit", message: `Only an admin can edit ${label(before)} (adminEdit).` });
      return denials;
    }
    if (!sameFlags(after.spec.permissions, before.spec.permissions)) {
      denials.push({ reason: "flagsAdminOnly", message: "Only an admin can change the permission flags." });
    }
    if (valueChanged && after.kind === "Credential" && before.spec.permissions.adminEdit) {
      denials.push({ reason: "credentialValue", message: `Only an admin can set the value of ${label(before)}.` });
    }
  }
  if (JSON.stringify(lockedRelations(after)) !== JSON.stringify(before === null ? [] : lockedRelations(before))) {
    denials.push({ reason: "adminRelate", message: "Only an admin can set Admin relate on a relationship, or change or remove a relationship that has it." });
  }
  const existing = new Set(before === null ? [] : relationsOf(before).map((r) => r.targetId));
  for (const r of relationsOf(after)) {
    if (existing.has(r.targetId)) continue;
    const target = objects.get(r.targetId);
    if (target !== undefined && target.spec.permissions.adminConnect) {
      denials.push({ reason: "adminConnect", message: `Only an admin can attach ${label(target)} (adminConnect).` });
      existing.add(r.targetId);
    }
  }
  return denials;
}

// ---------------------------------------------------------------------------------------------
// Validation (DM-INV-01…44, cross-object; schema checks come from parseSpec)

const utf8Length = (s: string): number => new TextEncoder().encode(s).length;

function checkSlot(errors: string[], where: string, credentialRef: unknown, secretRef: unknown, required: boolean): void {
  const count = (credentialRef === undefined ? 0 : 1) + (secretRef === undefined ? 0 : 1);
  if (count > 1) errors.push(`${where}: choose either a console Credential or a Kubernetes Secret, not both`);
  if (required && count === 0) errors.push(`${where}: a credential is required`);
}

function checkRef(errors: string[], objects: Map<string, ConsoleObject>, where: string, id: string, kind: Kind): ConsoleObject | null {
  const target = objects.get(id);
  if (target === undefined || target.kind !== kind) {
    errors.push(`${where}: no ${kind} with id ${id}`);
    return null;
  }
  return target;
}

function checkUnique(errors: string[], where: string, ids: readonly string[]): void {
  if (new Set(ids).size !== ids.length) errors.push(`${where}: an entry appears more than once`);
}

function checkEgress(errors: string[], objects: Map<string, ConsoleObject>, origins: readonly EgressOrigin[]): void {
  checkUnique(errors, "egress origins", origins.map((o) => o.name));
  for (const o of origins) {
    checkUnique(errors, `origin '${o.name}' rules`, o.rules.map((r) => r.name));
    const seen = new Map<string, string>();
    for (const r of o.rules) {
      const where = `origin '${o.name}' rule '${r.name}'`;
      if (r.pathMatch === "Prefix" && r.path !== "/" && r.path.endsWith("/")) errors.push(`${where}: a Prefix path must not end with '/'`);
      checkUnique(errors, `${where} methods`, r.methods);
      const b = r.credentialBinding;
      if (b !== undefined) {
        checkSlot(errors, `${where} binding`, b.credentialRef, b.secretRef, true);
        if (b.credentialRef !== undefined) checkRef(errors, objects, `${where} binding`, b.credentialRef.id, "Credential");
      }
      const bindingKey = JSON.stringify(b ?? null);
      for (const m of r.methods) {
        const k = `${r.pathMatch} ${r.path} ${m}`;
        const prev = seen.get(k);
        if (prev !== undefined && prev !== bindingKey) errors.push(`${where}: another rule matches ${k} with a different credential binding`);
        seen.set(k, bindingKey);
      }
    }
  }
}

/** All cross-object validation errors for a candidate (empty when valid). */
export function validate(c: Candidate, all: readonly ConsoleObject[]): string[] {
  const errors: string[] = [];
  const others = all.filter((o) => o.id !== c.id);
  const objects = byId(others);

  if (c.name.length > 63 || !NAME_PATTERN.test(c.name)) errors.push("name: must be a DNS label (lowercase letters, digits and '-', at most 63)");
  const clashKinds: Kind[] = c.kind === "Connection" || c.kind === "GitRepository" ? ["Connection", "GitRepository"] : [c.kind];
  const clash = others.find((o) => clashKinds.includes(o.kind) && o.name === c.name);
  if (clash !== undefined) errors.push(`name: ${label(clash)} already exists`);

  switch (c.kind) {
    case "Credential":
      break;
    case "Prompt":
      if (utf8Length(c.spec.text) > PROMPT_MAX_BYTES) errors.push(`text: larger than ${PROMPT_MAX_BYTES} bytes`);
      break;
    case "Model": {
      const s = c.spec;
      if (!PROVIDER_CONFIG[s.provider].models.includes(s.modelId)) errors.push(`modelId: '${s.modelId}' is not available for ${s.provider} (ModelNotAvailable)`);
      checkSlot(errors, "credential", s.credentialRef, s.secretRef, true);
      if (s.credentialRef !== undefined) {
        const cred = checkRef(errors, objects, "credential", s.credentialRef.id, "Credential");
        if (cred !== null && cred.kind === "Credential" && !listed(MODEL_CREDENTIAL_TYPES, cred.spec.type)) {
          errors.push(`credential: a Model needs a Credential of type api-key or bearer-token, not ${cred.spec.type}`);
        }
      }
      const defs = new Map(modelFieldDefs(s.provider).map((d) => [d.name, d]));
      for (const [k, v] of Object.entries(s.fields ?? {})) {
        const d = defs.get(k);
        if (d === undefined) {
          errors.push(`fields.${k}: not a field of ${s.provider} (FieldNotAvailable)`);
          continue;
        }
        const ok =
          (d.type === "boolean" && typeof v === "boolean") ||
          (d.type === "integer" && typeof v === "number" && Number.isInteger(v)) ||
          (d.type === "decimal" && typeof v === "string" && /^-?[0-9]+(\.[0-9]+)?$/.test(v)) ||
          (d.type === "string" && typeof v === "string") ||
          (d.type === "enum" && typeof v === "string" && (d.values ?? []).includes(v)) ||
          (d.type === "json" && typeof v === "string" && isJsonObject(v));
        if (!ok) errors.push(`fields.${k}: must be ${d.type === "enum" ? `one of ${(d.values ?? []).join(", ")}` : `a ${d.type}${d.type === "json" ? " object" : ""}`}`);
      }
      for (const d of modelFieldDefs(s.provider)) {
        if (d.required === true && (s.fields ?? {})[d.name] === undefined) errors.push(`fields.${d.name}: required for ${s.provider}`);
      }
      break;
    }
    case "Connection":
      checkEgress(errors, objects, c.spec.egress.origins);
      break;
    case "GitRepository": {
      const a = c.spec.auth;
      if (a === undefined) break;
      checkSlot(errors, "credential", a.credentialRef, a.secretRef, true);
      if (a.credentialRef !== undefined) checkRef(errors, objects, "credential", a.credentialRef.id, "Credential");
      if (a.scheme === "basic" && a.username === undefined) errors.push("username: required for Basic (e.g. x-access-token for GitHub)");
      if (a.scheme !== "basic" && a.username !== undefined) errors.push("username: only used with Basic");
      if (a.scheme === "header" && (a.headerName === undefined || a.format === undefined)) errors.push("header: a custom header needs a header name and a format");
      if (a.scheme !== "header" && (a.headerName !== undefined || a.format !== undefined)) errors.push("header: a header name and format are only used with a custom header");
      break;
    }
    case "Endpoint": {
      const s = c.spec;
      if (listed(RESERVED_ENDPOINT_NAMES, c.name)) errors.push(`name: '${c.name}' is reserved`);
      if (s.type === "open") {
        if (s.credentialRef !== undefined || s.secretRef !== undefined) errors.push("credential: an open Endpoint has no credential");
      } else {
        checkSlot(errors, "credential", s.credentialRef, s.secretRef, true);
        if (s.credentialRef !== undefined) {
          const cred = checkRef(errors, objects, "credential", s.credentialRef.id, "Credential");
          const want = ENDPOINT_CREDENTIAL_TYPE[s.type];
          if (cred !== null && cred.kind === "Credential" && cred.spec.type !== want) errors.push(`credential: a ${s.type} Endpoint needs a Credential of type ${want}, not ${cred.spec.type}`);
        }
      }
      if (s.webhook !== undefined && s.type !== "webhook") errors.push("webhook: settings are allowed only on a webhook Endpoint");
      for (const h of s.webhook?.payload?.includeHeaders ?? []) {
        if (listed(FORBIDDEN_INCLUDE_HEADERS, h.toLowerCase())) errors.push(`webhook.payload.includeHeaders: '${h}' may not be included`);
      }
      break;
    }
    case "Worker": {
      const s = c.spec;
      s.systemPrompt.forEach((item, i) => {
        const n = (item.promptRef === undefined ? 0 : 1) + (item.text === undefined ? 0 : 1);
        if (n !== 1) errors.push(`systemPrompt[${i}]: must be either a Prompt or inline text`);
        if (item.promptRef !== undefined) checkRef(errors, objects, `systemPrompt[${i}]`, item.promptRef.id, "Prompt");
      });
      const lists: [string, readonly { id: string }[], Kind][] = [
        ["models", s.modelRefs, "Model"],
        ["connections", s.connectionRefs, "Connection"],
        ["gitRepositories", s.gitRepositoryRefs, "GitRepository"],
        ["endpoints", s.endpointRefs, "Endpoint"],
      ];
      for (const [where, refs, kind] of lists) {
        checkUnique(errors, where, refs.map((r) => r.id));
        for (const r of refs) checkRef(errors, objects, where, r.id, kind);
      }
      const mine = runtimeAgentIds(c.name, s.modelRefs, objects);
      for (const id of mine) if (id.length > 63 || !NAME_PATTERN.test(id)) errors.push(`runtime agent id '${id}' is longer than 63 characters`);
      const taken = new Map<string, string>();
      for (const w of others) {
        if (w.kind !== "Worker") continue;
        for (const id of runtimeAgentIds(w.name, w.spec.modelRefs, objects)) taken.set(id, w.name);
      }
      for (const id of mine) {
        const owner = taken.get(id);
        if (owner !== undefined) errors.push(`runtime agent id '${id}' is already used by Worker '${owner}'`);
      }
      break;
    }
  }
  return errors;
}

function isJsonObject(text: string): boolean {
  try {
    const v: unknown = JSON.parse(text);
    return typeof v === "object" && v !== null && !Array.isArray(v);
  } catch {
    return false;
  }
}

/** When renaming a Model, its new Runtime Agent ids must not clash either. */
export function renameClashes(c: Candidate, all: readonly ConsoleObject[]): string[] {
  if (c.kind !== "Model") return [];
  const objects = byId(all.map((o) => (o.id === c.id ? { ...o, name: c.name } : o)));
  const seen = new Map<string, string>();
  const errors: string[] = [];
  for (const w of all) {
    if (w.kind !== "Worker") continue;
    for (const id of runtimeAgentIds(w.name, w.spec.modelRefs, objects)) {
      const prev = seen.get(id);
      if (prev !== undefined && prev !== w.name) errors.push(`runtime agent id '${id}' would be used by Workers '${prev}' and '${w.name}'`);
      seen.set(id, w.name);
      if (id.length > 63) errors.push(`runtime agent id '${id}' would be longer than 63 characters`);
    }
  }
  return errors;
}

// ---------------------------------------------------------------------------------------------
// Derived data (never stored)

export function runtimeAgentIds(workerName: string, modelRefs: readonly { id: string }[], objects: Map<string, ConsoleObject>): string[] {
  return modelRefs.flatMap((r) => {
    const m = objects.get(r.id);
    return m === undefined ? [] : [`${workerName}-${m.name}`];
  });
}

export interface EndpointUrlRow {
  readonly worker: string;
  readonly runtimeAgent: string;
  readonly endpoint: string;
  readonly endpointType: string;
  readonly modes: readonly string[];
  readonly side: "internal" | "external" | "disabled";
  readonly url: string | null;
}

/** One row per Runtime Agent × subscribed Endpoint × enabled side (a disabled Endpoint gets one row with no URL). */
export function endpointUrlRows(worker: ObjectOf<"Worker">, all: readonly ConsoleObject[]): EndpointUrlRow[] {
  const objects = byId(all);
  const agents = runtimeAgentIds(worker.name, worker.spec.modelRefs, objects);
  const rows: EndpointUrlRow[] = [];
  for (const ref of worker.spec.endpointRefs) {
    const e = objects.get(ref.id);
    if (e === undefined || e.kind !== "Endpoint") continue;
    const base = { worker: worker.name, endpoint: e.name, endpointType: e.spec.type, modes: ENDPOINT_MODES[e.spec.type] };
    for (const agent of agents) {
      if (!e.spec.internal && !e.spec.external) {
        rows.push({ ...base, runtimeAgent: agent, side: "disabled", url: null });
        continue;
      }
      if (e.spec.internal) rows.push({ ...base, runtimeAgent: agent, side: "internal", url: `${INBOUND_BASE_URLS.internal}/${e.name}/${agent}` });
      if (e.spec.external) rows.push({ ...base, runtimeAgent: agent, side: "external", url: `${INBOUND_BASE_URLS.external}/${e.name}/${agent}` });
    }
  }
  return rows;
}

/** Endpoint URL rows for every Worker subscribed to this Endpoint. */
export function endpointSubscriberRows(endpoint: ObjectOf<"Endpoint">, all: readonly ConsoleObject[]): EndpointUrlRow[] {
  return all.flatMap((o) => (o.kind === "Worker" && o.spec.endpointRefs.some((r) => r.id === endpoint.id) ? endpointUrlRows(o, all).filter((r) => r.endpoint === endpoint.name) : []));
}

/** The rendered system prompt: each chain item followed by a newline. */
export function renderSystemPrompt(worker: ObjectOf<"Worker">, all: readonly ConsoleObject[]): string {
  const objects = byId(all);
  return worker.spec.systemPrompt
    .map((item) => {
      if (item.text !== undefined) return `${item.text}\n`;
      const p = item.promptRef === undefined ? undefined : objects.get(item.promptRef.id);
      return p !== undefined && p.kind === "Prompt" ? `${p.spec.text}\n` : "";
    })
    .join("");
}

/** The egress a GitRepository gets from its remote URL: GET and POST under the repository path. */
export function gitEgress(url: string): { origin: string; path: string; methods: readonly ["GET", "POST"] } | null {
  const m = /^(https:\/\/[^/?#]+)(\/[^?#]*?)\/?$/.exec(url);
  if (m === null || m[1] === undefined || m[2] === undefined) return null;
  return { origin: m[1].toLowerCase(), path: m[2], methods: ["GET", "POST"] };
}

/** Where a GitRepository is cloned in the agent's sandbox. */
export const cloneDirectory = (root: string, name: string): string => `${root}/${name === "" ? "<name>" : name}`;
