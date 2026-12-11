import { describe, expect, it } from "vitest";
import { INBOUND_BASE_URLS, KIND_DEFAULT_FLAGS } from "../src/shared/config";
import { KINDS, type ConsoleObject, type Flags, type Kind, type ObjectOf, type SpecByKind } from "../src/shared/model";
import {
  allowsPush,
  canCreateKind,
  canDisplayValue,
  deleteDenials,
  endpointSubscriberRows,
  endpointUrlRows,
  parseObject,
  referrersOf,
  renderSystemPrompt,
  runtimeAgentIds,
  writeDenials,
} from "../src/shared/rules";

/** Pure unit tests of shared/rules.ts, on hand-built objects (no app). */

let seq = 0;
const nextId = (): string => `00000000-0000-4000-8000-${String(++seq).padStart(12, "0")}`;
const F = (adminEdit = false, adminConnect = false, adminRelate = false): Flags => ({ adminEdit, adminConnect, adminRelate });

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

describe("allowsPush", () => {
  it("is true only when a rule allows POST to a path ending /git-receive-pack", () => {
    const spec = (path: string, methods: SpecByKind["GitRepository"]["egress"]["origins"][number]["rules"][number]["methods"]): SpecByKind["GitRepository"] => ({
      permissions: F(true),
      url: "https://github.com/a/b.git",
      egress: { origins: [{ name: "gh", origin: "https://github.com", rules: [{ name: "r", pathMatch: "Prefix", path, methods }] }] },
    });
    expect(allowsPush(spec("/a/b.git/git-receive-pack", ["POST"]))).toBe(true);
    expect(allowsPush(spec("/a/b.git/git-receive-pack", ["GET"]))).toBe(false);
    expect(allowsPush(spec("/a/b.git/git-upload-pack", ["POST"]))).toBe(false);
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

  it("deleteDenials: adminEdit always, adminRelate only when the container holds objects", () => {
    const a = model("alpha");
    expect(deleteDenials("user", worker("w", {}, F(true)))[0]?.reason).toBe("adminEdit");
    expect(deleteDenials("user", worker("w", { modelRefs: [{ id: a.id }] }, F(false, false, true)))[0]?.reason).toBe("adminRelate");
    expect(deleteDenials("user", worker("w", { systemPrompt: [{ text: "x" }] }, F(false, false, true)))).toEqual([]);
    expect(deleteDenials("admin", worker("w", { modelRefs: [{ id: a.id }] }, F(true, false, true)))).toEqual([]);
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

  it("referrersOf names every object that references the target", () => {
    const p = prompt("p", "t");
    const w = worker("review", { systemPrompt: [{ promptRef: { id: p.id } }] });
    expect(referrersOf(p.id, [p, w])).toEqual(["Worker 'review'"]);
    expect(referrersOf(w.id, [p, w])).toEqual([]);
  });
});
