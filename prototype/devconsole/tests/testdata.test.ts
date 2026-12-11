import { createTestApp, mockUsers } from "@lago-morph/prototype-framework/testing";
import { afterEach, describe, expect, it } from "vitest";
import { z } from "zod";
import app from "../src/app";
import { buildTestData } from "../src/server/testdata";
import { KIND_DEFAULT_FLAGS } from "../src/shared/config";
import { CREDENTIAL_TYPES, ENDPOINT_TYPES, kindSchema, PROVIDERS, type ConsoleObject, type Kind, type ObjectOf } from "../src/shared/model";
import { endpointUrlRows, lockedRelations, parseObject, relationsOf, runtimeAgentIds, validate } from "../src/shared/rules";

const THEMES: Record<Kind, readonly string[]> = {
  Model: ["alpha", "beta", "gamma", "delta", "epsilon", "zeta", "eta", "theta", "iota", "kappa", "lambda", "mu", "nu", "xi", "omicron", "pi", "rho", "sigma", "tau", "upsilon", "phi", "chi", "psi", "omega"],
  Worker: ["otter", "badger", "lynx", "marmot", "hedgehog", "beaver", "fox", "wolf", "bear", "walrus", "ferret", "weasel", "moose", "bison"],
  Connection: ["ruby", "sapphire", "emerald", "topaz", "diamond", "opal", "garnet", "amethyst", "jade", "onyx", "pearl"],
  Credential: ["oak", "birch", "cedar", "maple", "willow", "pine", "elm", "ash", "beech", "spruce", "fir", "larch"],
  Prompt: ["allegro", "legato", "staccato", "fortissimo", "adagio", "andante", "crescendo", "presto", "largo", "pianissimo"],
  GitRepository: ["amazon", "danube", "nile", "rhine", "thames", "volga", "yangtze", "mekong", "ganges", "seine"],
  Endpoint: ["orion", "lyra", "draco", "cygnus", "pegasus", "andromeda", "cassiopeia", "perseus", "aquila", "hydra"],
};

const DEP_ORDER: Kind[] = ["Credential", "Prompt", "Model", "Connection", "GitRepository", "Endpoint", "Worker"];

const data = buildTestData();
const full: ConsoleObject[] = data.objects.map((o): ConsoleObject => ({ ...o, createdAt: 1, updatedAt: 1 }));
const ofKind = <K extends Kind>(k: K): ObjectOf<K>[] => full.filter((o): o is ObjectOf<K> => o.kind === k);
const byNameOf = <K extends Kind>(kind: K, name: string): ObjectOf<K> => {
  const o = ofKind(kind).find((x) => x.name === name);
  if (o === undefined) throw new Error(`no ${kind} ${name}`);
  return o;
};
/** The shape of GET /api/objects as far as these tests look at it. */
const objectListSchema = z.object({ objects: z.array(z.looseObject({ kind: kindSchema, name: z.string() })) });
const flagsOf = (o: ConsoleObject) => o.spec.permissions;

describe("test data validity", () => {
  it("every object parses and validates in dependency order and against the full set", () => {
    const sofar: ConsoleObject[] = [];
    for (const o of data.objects) {
      const parsed = parseObject(o.kind, o.id, o.name, o.spec);
      expect(parsed, `${o.kind} ${o.name}`).toMatchObject({ ok: true });
      if (!parsed.ok) continue;
      expect(parsed.object.spec, `${o.kind} ${o.name} spec round-trips`).toEqual(o.spec);
      const cand = parsed.object;
      expect(validate(cand, sofar), `${o.kind} ${o.name} in order`).toEqual([]);
      for (const r of relationsOf(cand)) expect(sofar.some((x) => x.id === r.targetId), `${o.name} ${r.slot} refers to an earlier object`).toBe(true);
      sofar.push({ ...cand, createdAt: 1, updatedAt: 1 });
    }
    for (const o of full) expect(validate(o, full), `${o.kind} ${o.name} in full set`).toEqual([]);
  });

  it("is in dependency order with ~30 objects and 3-6 of each kind", () => {
    const kinds = data.objects.map((o) => DEP_ORDER.indexOf(o.kind));
    expect(kinds).toEqual([...kinds].sort((a, b) => a - b));
    for (const k of DEP_ORDER) expect(ofKind(k).length).toBeGreaterThanOrEqual(3);
    for (const k of DEP_ORDER) expect(ofKind(k).length).toBeLessThanOrEqual(6);
  });

  it("ids are unique and fresh on each build", () => {
    const ids = data.objects.map((o) => o.id);
    expect(new Set(ids).size).toBe(ids.length);
    const again = buildTestData().objects.map((o) => o.id);
    expect(again.some((id) => ids.includes(id))).toBe(false);
  });
});

describe("names and values", () => {
  it("names follow the theme for their kind and are unique per kind", () => {
    for (const o of full) expect(THEMES[o.kind], `${o.kind} ${o.name}`).toContain(o.name);
    for (const k of DEP_ORDER) {
      const names = ofKind(k).map((o) => o.name);
      expect(new Set(names).size).toBe(names.length);
    }
    const egressNames = [...ofKind("Connection"), ...ofKind("GitRepository")].map((o) => o.name);
    expect(new Set(egressNames).size).toBe(egressNames.length);
  });

  it("every Credential has an obviously fake value and no other object does", () => {
    const creds = ofKind("Credential");
    expect([...data.values.keys()].sort()).toEqual(creds.map((c) => c.id).sort());
    for (const v of data.values.values()) expect(v.length).toBeGreaterThan(0);
  });

  it("runtime agent ids are unique across Workers", () => {
    const objects = new Map(full.map((o) => [o.id, o]));
    const ids = ofKind("Worker").flatMap((w) => runtimeAgentIds(w.name, w.spec.modelRefs, objects));
    expect(new Set(ids).size).toBe(ids.length);
  });
});

describe("coverage", () => {
  it("flags equal the kind defaults except the deliberate variations", () => {
    const varied: Record<string, Partial<Record<"adminEdit" | "adminConnect", boolean>>> = {
      birch: { adminEdit: false },
      willow: { adminConnect: true },
      staccato: { adminEdit: true },
      fortissimo: { adminConnect: true },
      epsilon: { adminConnect: true },
      pegasus: { adminConnect: true },
      marmot: { adminEdit: true },
    };
    for (const o of full) expect(flagsOf(o), `${o.kind} ${o.name}`).toEqual({ ...KIND_DEFAULT_FLAGS[o.kind], ...(varied[o.name] ?? {}) });
  });

  it("Credentials: every type, one user-managed, one adminConnect", () => {
    const creds = ofKind("Credential");
    for (const t of CREDENTIAL_TYPES) expect(creds.some((c) => c.spec.type === t), t).toBe(true);
    expect(creds.some((c) => !c.spec.permissions.adminEdit)).toBe(true);
    expect(creds.some((c) => c.spec.permissions.adminConnect)).toBe(true);
  });

  it("Models: all providers, a secretRef, an adminConnect, provider fields, bedrock region", () => {
    const models = ofKind("Model");
    for (const p of PROVIDERS) expect(models.some((m) => m.spec.provider === p), p).toBe(true);
    expect(models.some((m) => m.spec.secretRef !== undefined && m.spec.credentialRef === undefined)).toBe(true);
    expect(models.some((m) => m.spec.permissions.adminConnect)).toBe(true);
    expect(models.some((m) => Object.keys(m.spec.fields ?? {}).length > 0)).toBe(true);
    expect(models.some((m) => m.spec.fields === undefined)).toBe(true);
    for (const m of models.filter((x) => x.spec.provider === "bedrock")) expect(m.spec.fields?.region).toBeTypeOf("string");
  });

  it("Connections: credential binding, multiple origins/rules, secretRef binding, adminRelate", () => {
    const conns = ofKind("Connection");
    const bindings = (c: ObjectOf<"Connection">) => c.spec.egress.origins.flatMap((o) => o.rules.flatMap((r) => (r.credentialBinding ? [r.credentialBinding] : [])));
    expect(conns.some((c) => bindings(c).some((b) => b.credentialRef !== undefined))).toBe(true);
    expect(conns.some((c) => bindings(c).some((b) => b.secretRef !== undefined))).toBe(true);
    expect(conns.some((c) => bindings(c).some((b) => b.in === "query"))).toBe(true);
    expect(conns.some((c) => c.spec.egress.origins.length > 1 && c.spec.egress.origins.reduce((n, o) => n + o.rules.length, 0) > 2)).toBe(true);
    expect(conns.some((c) => lockedRelations(c).length > 0)).toBe(true);
  });

  it("GitRepositories: a public one, every credential scheme, a Kubernetes Secret, a locked credential", () => {
    const repos = ofKind("GitRepository");
    expect(repos.some((r) => r.spec.auth === undefined)).toBe(true);
    for (const scheme of ["basic", "header"]) expect(repos.some((r) => r.spec.auth?.scheme === scheme), scheme).toBe(true);
    expect(repos.some((r) => r.spec.auth?.secretRef !== undefined)).toBe(true);
    expect(repos.some((r) => r.spec.auth?.adminRelate === true)).toBe(true);
    expect(repos.some((r) => r.spec.url.endsWith(".git"))).toBe(true);
    expect(repos.some((r) => !r.spec.url.endsWith(".git"))).toBe(true);
  });

  it("Prompts: one adminEdit, one adminConnect", () => {
    const prompts = ofKind("Prompt");
    expect(prompts.some((p) => p.spec.permissions.adminEdit)).toBe(true);
    expect(prompts.some((p) => p.spec.permissions.adminConnect)).toBe(true);
  });

  it("Endpoints: every type, disabled, external, adminConnect, full webhook settings", () => {
    const eps = ofKind("Endpoint");
    for (const t of ENDPOINT_TYPES) expect(eps.some((e) => e.spec.type === t), t).toBe(true);
    expect(eps.some((e) => !e.spec.internal && !e.spec.external)).toBe(true);
    expect(eps.some((e) => e.spec.external)).toBe(true);
    expect(eps.some((e) => e.spec.internal && e.spec.external)).toBe(true);
    expect(eps.some((e) => e.spec.permissions.adminConnect)).toBe(true);
    expect(eps.some((e) => e.spec.type !== "open" && e.spec.secretRef !== undefined)).toBe(true);
    const hook = eps.find((e) => e.spec.type === "webhook");
    expect(hook?.spec.webhook?.externalConfigUrl).toBeTruthy();
    expect(hook?.spec.webhook?.payload?.includeHeaders?.length).toBeGreaterThan(0);
    expect(hook?.spec.webhook?.payload?.preamble).toBeTruthy();
  });

  it("Workers: fully loaded, zero models, adminRelate, adminEdit, disabled-endpoint subscriber", () => {
    const workers = ofKind("Worker");
    const loaded = workers.find(
      (w) =>
        w.spec.systemPrompt.some((i) => i.promptRef) &&
        w.spec.systemPrompt.some((i) => i.text) &&
        w.spec.modelRefs.length > 1 &&
        w.spec.connectionRefs.length > 1 &&
        w.spec.gitRepositoryRefs.length > 1 &&
        w.spec.endpointRefs.length > 1,
    );
    expect(loaded).toBeDefined();
    expect(workers.some((w) => w.spec.modelRefs.length === 0)).toBe(true);
    expect(workers.some((w) => lockedRelations(w).length > 0)).toBe(true);
    expect(workers.some((w) => w.spec.permissions.adminEdit)).toBe(true);
    const hedgehog = byNameOf("Worker", "hedgehog");
    const rows = endpointUrlRows(hedgehog, full);
    expect(rows.length).toBeGreaterThan(0);
    expect(rows.every((r) => r.side === "disabled" && r.url === null)).toBe(true);
  });
});

describe("in-process API", () => {
  let dispose: (() => Promise<void>) | null = null;
  afterEach(async () => {
    if (dispose !== null) await dispose();
    dispose = null;
  });

  it("load-test loads the set, objects lists it, clear empties it", async () => {
    const t = await createTestApp(app, { user: mockUsers.user("t") });
    dispose = () => t.dispose();
    const post = (path: string) => t.request(path, { method: "POST", headers: { "content-type": "application/json" }, body: "{}" });

    const loaded = await post("/api/data/load-test");
    expect(loaded.status).toBe(200);
    expect(await loaded.json()).toEqual({ objects: data.objects.length });

    const list = objectListSchema.parse(await (await t.request("/api/objects")).json());
    expect(list.objects).toHaveLength(data.objects.length);
    expect(list.objects.map((o) => `${o.kind}/${o.name}`).sort()).toEqual(data.objects.map((o) => `${o.kind}/${o.name}`).sort());

    const cleared = await post("/api/data/clear");
    expect(await cleared.json()).toEqual({ objects: 0 });
    const after = objectListSchema.parse(await (await t.request("/api/objects")).json());
    expect(after.objects).toHaveLength(0);
  });
});
