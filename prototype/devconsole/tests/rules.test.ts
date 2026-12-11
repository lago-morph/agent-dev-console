import { describe, expect, it } from "vitest";
import { INBOUND_BASE_URLS, KIND_DEFAULT_FLAGS } from "../src/shared/config";
import { KINDS, type ConsoleObject, type Flags, type Kind, type ObjectOf, type SpecByKind } from "../src/shared/model";
import {
  canCreateKind,
  canDisplayValue,
  cloneDirectory,
  deleteBlockers,
  deleteDenials,
  endpointSubscriberRows,
  endpointUrlRows,
  gitEgress,
  lockedRelations,
  parseObject,
  referrersOf,
  renderSystemPrompt,
  runtimeAgentIds,
  writeDenials,
} from "../src/shared/rules";

/** Pure unit tests of shared/rules.ts, on hand-built objects (no app). */

let seq = 0;
const nextId = (): string => `00000000-0000-4000-8000-${String(++seq).padStart(12, "0")}`;
const F = (adminEdit = false, adminConnect = false): Flags => ({ adminEdit, adminConnect });

/** One builder per kind, so each object literal carries a concrete kind literal. */
const MAKERS: { [K in Kind]: (id: string, name: string, spec: SpecByKind[K]) => ObjectOf<K> } = {
  Worker: (id, name, spec) => ({ id, kind: "Worker", name, spec, createdAt: 0, updatedAt: 0 }),
  Prompt: (id, name, spec) => ({ id, kind: "Prompt", name, spec, createdAt: 0, updatedAt: 0 }),
  Model: (id, name, spec) => ({ id, kind: "Model", name, spec, createdAt: 0, updatedAt: 0 }),
  Connection: (id, name, spec) => ({ id, kind: "Connection", name, spec, createdAt: 0, updatedAt: 0 }),
  GitRepository: (id, name, spec) => ({ id, kind: "GitRepository", name, spec, createdAt: 0, updatedAt: 0 }),
  Endpoint: (id, name, spec) => ({ id, kind: "Endpoint", name, spec, createdAt: 0, updatedAt: 0 }),
  Credential: (id, name, spec) => ({ id, kind: "Credential", name, spec, createdAt: 0, updatedAt: 0 }),
};

function obj<K extends Kind>(kind: K, name: string, spec: SpecByKind[K]): ObjectOf<K> {
  const make: (id: string, name: string, spec: SpecByKind[K]) => ObjectOf<K> = MAKERS[kind];
  return make(nextId(), name, spec);
}

const model = (name: string): ObjectOf<"Model"> =>
  obj("Model", name, { permissions: F(true), provider: "anthropic", modelId: "claude-sonnet-5-5", baseUrl: "https://x.example.com", secretRef: { name: "s", key: "k" } });
const endpoint = (name: string, over: Partial<SpecByKind["Endpoint"]> = {}): ObjectOf<"Endpoint"> =>
  obj("Endpoint", name, { permissions: F(true), type: "open", internal: true, external: false, ...over });
const prompt = (name: string, text: string): ObjectOf<"Prompt"> => obj("Prompt", name, { permissions: F(), text });
const worker = (name: string, over: Partial<SpecByKind["Worker"]> = {}, permissions: Flags = F()): ObjectOf<"Worker"> =>
  obj("Worker", name, { permissions, systemPrompt: [], modelRefs: [], connectionRefs: [], gitRepositoryRefs: [], endpointRefs: [], ...over });

describe("runtimeAgentIds", () => {
  it("is <worker>-<model> per referenced Model and skips missing ones", () => {
    const a = model("alpha");
    const b = model("beta");
    const objects = new Map<string, ConsoleObject>([[a.id, a], [b.id, b]]);
    expect(runtimeAgentIds("review", [{ id: a.id }, { id: "missing" }, { id: b.id }], objects)).toEqual(["review-alpha", "review-beta"]);
  });
});

describe("endpointUrlRows", () => {
  it("makes one row per runtime agent x subscribed Endpoint x enabled side", () => {
    const a = model("alpha");
    const b = model("beta");
    const internal = endpoint("chat");
    const both = endpoint("hook", { type: "webhook", internal: true, external: true, credentialRef: { id: "c" } });
    const w = worker("review", { modelRefs: [{ id: a.id }, { id: b.id }], endpointRefs: [{ id: internal.id }, { id: both.id }] });
    const rows = endpointUrlRows(w, [a, b, internal, both, w]);
    expect(rows).toEqual([
      { worker: "review", endpoint: "chat", endpointType: "open", modes: ["async", "sync", "sync-streaming"], runtimeAgent: "review-alpha", side: "internal", url: `${INBOUND_BASE_URLS.internal}/chat/review-alpha` },
      { worker: "review", endpoint: "chat", endpointType: "open", modes: ["async", "sync", "sync-streaming"], runtimeAgent: "review-beta", side: "internal", url: `${INBOUND_BASE_URLS.internal}/chat/review-beta` },
      { worker: "review", endpoint: "hook", endpointType: "webhook", modes: ["async"], runtimeAgent: "review-alpha", side: "internal", url: `${INBOUND_BASE_URLS.internal}/hook/review-alpha` },
      { worker: "review", endpoint: "hook", endpointType: "webhook", modes: ["async"], runtimeAgent: "review-alpha", side: "external", url: `${INBOUND_BASE_URLS.external}/hook/review-alpha` },
      { worker: "review", endpoint: "hook", endpointType: "webhook", modes: ["async"], runtimeAgent: "review-beta", side: "internal", url: `${INBOUND_BASE_URLS.internal}/hook/review-beta` },
      { worker: "review", endpoint: "hook", endpointType: "webhook", modes: ["async"], runtimeAgent: "review-beta", side: "external", url: `${INBOUND_BASE_URLS.external}/hook/review-beta` },
    ]);
  });

  it("gives a disabled Endpoint one row per runtime agent with side 'disabled' and no URL", () => {
    const a = model("alpha");
    const off = endpoint("off", { internal: false, external: false });
    const w = worker("w", { modelRefs: [{ id: a.id }], endpointRefs: [{ id: off.id }] });
    expect(endpointUrlRows(w, [a, off, w])).toEqual([{ worker: "w", endpoint: "off", endpointType: "open", modes: ["async", "sync", "sync-streaming"], runtimeAgent: "w-alpha", side: "disabled", url: null }]);
  });

  it("has no rows for a Worker without Models and skips missing Endpoints", () => {
    const e = endpoint("chat");
    expect(endpointUrlRows(worker("w", { endpointRefs: [{ id: e.id }] }), [e])).toEqual([]);
    const a = model("alpha");
    expect(endpointUrlRows(worker("w", { modelRefs: [{ id: a.id }], endpointRefs: [{ id: "gone" }] }), [a])).toEqual([]);
  });

  it("endpointSubscriberRows lists the rows of every subscribing Worker for that Endpoint only", () => {
    const a = model("alpha");
    const e = endpoint("chat");
    const other = endpoint("other");
    const w1 = worker("w1", { modelRefs: [{ id: a.id }], endpointRefs: [{ id: e.id }, { id: other.id }] });
    const w2 = worker("w2", { modelRefs: [{ id: a.id }], endpointRefs: [{ id: e.id }] });
    const w3 = worker("w3", { modelRefs: [{ id: a.id }], endpointRefs: [{ id: other.id }] });
    const rows = endpointSubscriberRows(e, [a, e, other, w1, w2, w3]);
    expect(rows.map((r) => r.url)).toEqual([`${INBOUND_BASE_URLS.internal}/chat/w1-alpha`, `${INBOUND_BASE_URLS.internal}/chat/w2-alpha`]);
  });
});

describe("renderSystemPrompt", () => {
  it("joins chain items in order, each followed by a newline, resolving Prompt refs", () => {
    const p1 = prompt("p1", "You are a reviewer.");
    const p2 = prompt("p2", "Be terse.");
    const w = worker("w", { systemPrompt: [{ promptRef: { id: p1.id } }, { text: "Inline middle." }, { promptRef: { id: p2.id } }] });
    expect(renderSystemPrompt(w, [p1, p2, w])).toBe("You are a reviewer.\nInline middle.\nBe terse.\n");
  });

  it("is empty for an empty chain and skips missing Prompts", () => {
    expect(renderSystemPrompt(worker("w"), [])).toBe("");
    expect(renderSystemPrompt(worker("w", { systemPrompt: [{ promptRef: { id: "gone" } }, { text: "x" }] }), [])).toBe("x\n");
  });
});

describe("gitEgress and cloneDirectory", () => {
  it("derives the origin and repository path from the remote URL, with GET and POST", () => {
    expect(gitEgress("https://GitHub.com/acme/widgets")).toEqual({ origin: "https://github.com", path: "/acme/widgets", methods: ["GET", "POST"] });
    expect(gitEgress("https://git.example.com:8443/platform/deploy.git/")).toEqual({ origin: "https://git.example.com:8443", path: "/platform/deploy.git", methods: ["GET", "POST"] });
    expect(gitEgress("https://github.com")).toBeNull();
  });

  it("clones into <root>/<GitRepository name>", () => {
    expect(cloneDirectory("/workspace/repos", "github-test")).toBe("/workspace/repos/github-test");
    expect(cloneDirectory("/workspace/repos", "")).toBe("/workspace/repos/<name>");
  });
});

describe("GitRepository URL", () => {
  const parse = (url: string): boolean => parseObject("GitRepository", nextId(), "r", { permissions: F(true), url }).ok;
  it("needs https://, a host and a repository path; .git is optional", () => {
    expect(parse("https://github.com/acme/widgets")).toBe(true);
    expect(parse("https://github.com/acme/widgets.git")).toBe(true);
    expect(parse("https://bitbucket.org/team/repo/")).toBe(true);
    expect(parse("https://a.com")).toBe(false);
    expect(parse("http://github.com/acme/widgets")).toBe(false);
    expect(parse("https://user:pw@github.com/acme/widgets")).toBe(false);
    expect(parse("https://github.com/acme/widgets?x=1")).toBe(false);
    expect(parse("https://github.com/acme/widgets#main")).toBe(false);
  });
});

describe("parseObject", () => {
  it("drops empty-string Model fields and reports schema errors with their path", () => {
    const ok = parseObject("Model", nextId(), "m", { permissions: F(true), provider: "openai", modelId: "gpt-5.6", baseUrl: "https://x.example.com", fields: { organization: "  ", seed: 1 } });
    expect(ok.ok && ok.object.kind === "Model" && ok.object.spec.fields).toEqual({ seed: 1 });
    const bad = parseObject("Prompt", nextId(), "p", { permissions: F(), text: "" });
    expect(bad.ok).toBe(false);
    if (!bad.ok) expect(bad.errors[0]).toMatch(/^text:/);
  });
});

describe("permission functions", () => {
  it("canCreateKind follows the kind default adminEdit", () => {
    for (const kind of KINDS) {
      expect(canCreateKind("user", kind)).toBe(!KIND_DEFAULT_FLAGS[kind].adminEdit);
      expect(canCreateKind("admin", kind)).toBe(true);
    }
  });

  it("canDisplayValue follows the Credential's adminEdit", () => {
    const locked = obj("Credential", "a", { permissions: F(true), type: "api-key" });
    const open = obj("Credential", "b", { permissions: F(false), type: "api-key" });
    expect(canDisplayValue("user", locked)).toBe(false);
    expect(canDisplayValue("user", open)).toBe(true);
    expect(canDisplayValue("admin", locked)).toBe(true);
  });

  it("deleteDenials: a user may not delete an adminEdit object; an admin may", () => {
    expect(deleteDenials("user", worker("w", {}, F(true)))[0]?.reason).toBe("adminEdit");
    expect(deleteDenials("user", worker("w"))).toEqual([]);
    expect(deleteDenials("admin", worker("w", {}, F(true)))).toEqual([]);
  });

  it("deleteBlockers lists what an object holds and what holds it; inline text is no relationship", () => {
    const a = model("alpha");
    const w = worker("w", { modelRefs: [{ id: a.id }], systemPrompt: [{ text: "x" }] });
    expect(deleteBlockers(w, [a, w])).toEqual({ contains: ["Model 'alpha'"], referrers: [] });
    expect(deleteBlockers(a, [a, w])).toEqual({ contains: [], referrers: ["Worker 'w'"] });
    const lone = worker("lone", { systemPrompt: [{ text: "x" }] });
    expect(deleteBlockers(lone, [lone])).toEqual({ contains: [], referrers: [] });
  });

  it("writeDenials: removing an adminConnect item is allowed, adding one is not", () => {
    const fable = obj("Model", "fable", { ...model("x").spec, permissions: F(true, true) });
    const before = worker("w", { modelRefs: [{ id: fable.id }] });
    const removed = { ...before, spec: { ...before.spec, modelRefs: [] } };
    expect(writeDenials("user", before, removed, [fable, before], false)).toEqual([]);
    const empty = worker("w2");
    const added = { ...empty, spec: { ...empty.spec, modelRefs: [{ id: fable.id }] } };
    expect(writeDenials("user", empty, added, [fable, empty], false).map((d) => d.reason)).toEqual(["adminConnect"]);
    expect(writeDenials("admin", empty, added, [fable, empty], false)).toEqual([]);
  });

  it("writeDenials: only an admin sets Admin relate on a relationship or removes a locked one", () => {
    const a = model("alpha");
    const b = model("beta");
    const p = prompt("p", "t");
    const all = [a, b, p];
    const base = worker("w", { modelRefs: [{ id: a.id, adminRelate: true }, { id: b.id }], systemPrompt: [{ promptRef: { id: p.id }, adminRelate: true }, { text: "free" }] });
    const change = (over: Partial<SpecByKind["Worker"]>): ObjectOf<"Worker"> => ({ ...base, spec: { ...base.spec, ...over } });
    const reasons = (after: ObjectOf<"Worker">, group: "admin" | "user" = "user"): string[] => writeDenials(group, base, after, [...all, base], false).map((d) => d.reason);
    // Unlocked entries stay free for a user, and every entry may be reordered.
    expect(reasons(change({ systemPrompt: [{ text: "free" }, { promptRef: { id: p.id }, adminRelate: true }] }))).toEqual([]);
    expect(reasons(change({ modelRefs: [{ id: a.id, adminRelate: true }] }))).toEqual([]);
    expect(reasons(change({ systemPrompt: [{ promptRef: { id: p.id }, adminRelate: true }, { text: "edited" }] }))).toEqual([]);
    // Locked entries cannot be removed, unlocked or edited by a user.
    expect(reasons(change({ modelRefs: [{ id: b.id }] }))).toEqual(["adminRelate"]);
    expect(reasons(change({ modelRefs: [{ id: a.id }, { id: b.id }] }))).toEqual(["adminRelate"]);
    expect(reasons(change({ systemPrompt: [{ text: "free" }] }))).toEqual(["adminRelate"]);
    // A user cannot lock an entry either.
    expect(reasons(change({ modelRefs: [{ id: a.id, adminRelate: true }, { id: b.id, adminRelate: true }] }))).toEqual(["adminRelate"]);
    // An admin can do all of it.
    expect(reasons(change({ modelRefs: [] }), "admin")).toEqual([]);
  });

  it("lockedRelations covers credential relationships of Model, Endpoint, Connection and GitRepository", () => {
    const m = obj("Model", "m", { ...model("x").spec, credentialAdminRelate: true });
    expect(lockedRelations(m)).toHaveLength(1);
    const g = obj("GitRepository", "g", { permissions: F(true), url: "https://github.com/a/b", auth: { secretRef: { name: "s", key: "k" }, scheme: "basic", username: "x-access-token", adminRelate: true } });
    expect(lockedRelations(g)).toHaveLength(1);
    // The lock covers the credential, not where it is sent: the URL may change.
    expect(lockedRelations({ ...g, spec: { ...g.spec, url: "https://gitlab.com/a/b" } })).toEqual(lockedRelations(g));
    const c = obj("Connection", "c", {
      permissions: F(true),
      egress: { origins: [{ name: "api", origin: "https://api.example.com", rules: [{ id: "r1", path: "/x", methods: ["GET"] }] }] },
      credential: { secretRef: { name: "s", key: "k" }, in: "header", name: "Authorization", format: "Bearer {{value}}", adminRelate: true },
    });
    expect(lockedRelations(c)).toHaveLength(1);
    expect(lockedRelations({ ...c, spec: { ...c.spec, egress: { origins: [{ name: "other", origin: "https://other.example.com", rules: [] }] } } })).toEqual(lockedRelations(c));
    expect(lockedRelations(endpoint("e"))).toEqual([]);
  });

  it("referrersOf names every object that references the target", () => {
    const p = prompt("p", "t");
    const w = worker("review", { systemPrompt: [{ promptRef: { id: p.id } }] });
    expect(referrersOf(p.id, [p, w])).toEqual(["Worker 'review'"]);
    expect(referrersOf(w.id, [p, w])).toEqual([]);
  });
});
