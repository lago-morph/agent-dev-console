import { createTestApp, mockUsers, type TestApp } from "@lago-morph/prototype-framework/testing";
import { afterEach } from "vitest";
import app from "../src/app";
import { KIND_DEFAULT_FLAGS } from "../src/shared/config";
import { z } from "zod";
import { groupSchema, refSchema, type Flags, type Group, type Kind } from "../src/shared/model";

/** Shared helpers for the console API tests: each test builds its own fixtures through the API. */

export const json = (method: string, body: unknown): RequestInit => ({
  method,
  headers: { "content-type": "application/json" },
  body: JSON.stringify(body),
});

let opened: TestApp[] = [];
afterEach(async () => {
  await Promise.all(opened.map((t) => t.dispose()));
  opened = [];
});

export async function open(): Promise<TestApp> {
  const t = await createTestApp(app);
  opened.push(t);
  return t;
}

export type Client = ReturnType<TestApp["as"]>;

/** A stored object as it comes back over the wire; the spec is left loosely typed for assertions. */
export const wireObjectSchema = z.looseObject({
  id: z.string(),
  kind: z.string(),
  name: z.string(),
  spec: z.record(z.string(), z.unknown()),
});
export type WireObject = z.infer<typeof wireObjectSchema>;

/**
 * The union of the response body fields the tests look at. Loose: unknown keys are kept (not stripped),
 * so equality and "does not contain" assertions still see the whole body.
 */
export const bodySchema = z.looseObject({
  code: z.string().optional(),
  denials: z.array(z.looseObject({ reason: z.string(), message: z.string() })).optional(),
  errors: z.array(z.string()).optional(),
  group: groupSchema.optional(),
  object: wireObjectSchema.optional(),
  objects: z.array(wireObjectSchema).optional(),
  referrers: z.array(z.string()).optional(),
  contains: z.array(z.string()).optional(),
  value: z.string().optional(),
  error: z.looseObject({ code: z.string().optional() }).optional(),
});
export type Body = z.infer<typeof bodySchema>;

export interface Res {
  status: number;
  /** The parsed JSON body; an empty response body is reported as `{}`. */
  body: Body;
}

async function call(c: Client, path: string, init?: RequestInit): Promise<Res> {
  const r = await c.request(path, init);
  const text = await r.text();
  const raw: unknown = text === "" ? {} : JSON.parse(text);
  return { status: r.status, body: bodySchema.parse(raw) };
}

/** The id of a `{ id }` reference held in a loosely typed spec field. */
export const refId = (v: unknown): string => refSchema.parse(v).id;

export const flags = (adminEdit = false, adminConnect = false): Flags => ({ adminEdit, adminConnect });
export const defaults = (kind: Kind): Flags => ({ ...KIND_DEFAULT_FLAGS[kind] });

/** A signed-in person with helpers for the console API. */
export function actor(t: TestApp, id: string) {
  const c = t.as(mockUsers.user(id));
  return {
    c,
    req: (path: string, init?: RequestInit) => call(c, path, init),
    setGroup: (group: Group) => call(c, "/api/state", json("PUT", { group })),
    getGroup: async (): Promise<Group> => groupSchema.parse((await call(c, "/api/state")).body.group),
    create: (kind: string, name: string, spec: unknown, value?: string) => call(c, `/api/objects/${kind}`, json("POST", value === undefined ? { name, spec } : { name, spec, value })),
    update: (kind: string, id: string, name: string, spec: unknown, value?: string) =>
      call(c, `/api/objects/${kind}/${id}`, json("PUT", value === undefined ? { name, spec } : { name, spec, value })),
    remove: (kind: string, id: string) => call(c, `/api/objects/${kind}/${id}`, { method: "DELETE" }),
    list: async (): Promise<WireObject[]> => z.array(wireObjectSchema).parse((await call(c, "/api/objects")).body.objects),
    value: (id: string) => call(c, `/api/credentials/${id}/value`),
    /** Creates and asserts 201; returns the stored object. */
    async must(kind: string, name: string, spec: unknown, value?: string): Promise<WireObject> {
      const r = await this.create(kind, name, spec, value);
      if (r.status !== 201 || r.body.object === undefined) throw new Error(`create ${kind} ${name} failed: ${r.status} ${JSON.stringify(r.body)}`);
      return r.body.object;
    },
  };
}
export type Actor = ReturnType<typeof actor>;

// ---------- minimal valid specs ----------

export const credentialSpec = (type = "api-key", permissions: Flags = defaults("Credential")) => ({ permissions, type });

export const modelSpec = (credentialId: string, over: Record<string, unknown> = {}) => ({
  permissions: defaults("Model"),
  provider: "anthropic",
  modelId: "claude-sonnet-5-5",
  baseUrl: "https://api.anthropic.example.com",
  credentialRef: { id: credentialId },
  ...over,
});

export const egress = (origin = "https://api.github.com") => ({
  origins: [{ name: "main", origin, rules: [{ name: "all", pathMatch: "Prefix", path: "/", methods: ["GET"] }] }],
});

export const connectionSpec = (over: Record<string, unknown> = {}) => ({ permissions: defaults("Connection"), egress: egress(), ...over });

export const gitRepositorySpec = (over: Record<string, unknown> = {}) => ({
  permissions: defaults("GitRepository"),
  url: "https://github.com/acme/repo",
  ...over,
});

export const endpointSpec = (over: Record<string, unknown> = {}) => ({ permissions: defaults("Endpoint"), type: "open", internal: true, external: false, ...over });

export const promptSpec = (text = "Be helpful.", permissions: Flags = defaults("Prompt")) => ({ permissions, text });

/** A Worker entry: an object id, or an id with the relationship's Admin relate flag. */
export type Entry = string | { id: string; adminRelate?: boolean };
export interface WorkerParts {
  permissions?: Flags;
  description?: string;
  systemPrompt?: (({ promptRef: { id: string } } | { text: string }) & { adminRelate?: boolean })[];
  models?: Entry[];
  connections?: Entry[];
  gitRepositories?: Entry[];
  endpoints?: Entry[];
}
const refs = (list: Entry[] | undefined) => (list ?? []).map((e) => (typeof e === "string" ? { id: e } : e));
export const workerSpec = (p: WorkerParts = {}) => ({
  ...(p.description === undefined ? {} : { description: p.description }),
  permissions: p.permissions ?? defaults("Worker"),
  systemPrompt: p.systemPrompt ?? [],
  modelRefs: refs(p.models),
  connectionRefs: refs(p.connections),
  gitRepositoryRefs: refs(p.gitRepositories),
  endpointRefs: refs(p.endpoints),
});

/** An admin-created api-key Credential plus a Model using it. */
export async function makeModel(admin: Actor, name: string, modelFlags: Flags = defaults("Model")): Promise<WireObject> {
  const cred = await admin.must("Credential", `${name}-key`, credentialSpec(), "sk-secret");
  return admin.must("Model", name, modelSpec(cred.id, { permissions: modelFlags }));
}
