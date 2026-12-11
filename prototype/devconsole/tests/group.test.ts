import { describe, expect, it } from "vitest";
import {
  actor,
  connectionSpec,
  credentialSpec,
  endpointSpec,
  flags,
  gitRepositorySpec,
  json,
  makeModel,
  open,
  promptSpec,
  workerSpec,
  type Actor,
  type Res,
} from "./console-helpers";

async function pair(): Promise<{ a: Actor; u: Actor }> {
  const t = await open();
  const a = actor(t, "alice");
  const u = actor(t, "bob");
  expect((await u.setGroup("user")).status).toBe(200);
  return { a, u };
}

const reasons = (r: Res): string[] => (r.body.denials ?? []).map((d) => d.reason);

function expectForbidden(r: Res, reason: string): void {
  expect(r.status, JSON.stringify(r.body)).toBe(403);
  expect(r.body.code).toBe("forbidden");
  expect(reasons(r)).toContain(reason);
  for (const d of r.body.denials ?? []) expect(d.message.length).toBeGreaterThan(0);
}

describe("simulated group", () => {
  it("defaults to admin, persists per signed-in user, and is independent between users", async () => {
    const t = await open();
    const alice = actor(t, "alice");
    const bob = actor(t, "bob");
    expect(await alice.getGroup()).toBe("admin");
    expect(await bob.getGroup()).toBe("admin");
    const put = await alice.setGroup("user");
    expect(put.status).toBe(200);
    expect(put.body).toEqual({ group: "user" });
    expect(await alice.getGroup()).toBe("user");
    expect(await bob.getGroup()).toBe("admin");
    await bob.setGroup("user");
    await alice.setGroup("admin");
    expect(await alice.getGroup()).toBe("admin");
    expect(await bob.getGroup()).toBe("user");
  });

  it("rejects an unknown group with 400", async () => {
    const t = await open();
    const alice = actor(t, "alice");
    const r = await alice.req("/api/state", json("PUT", { group: "root" }));
    expect(r.status).toBe(400);
    expect(r.body).toMatchObject({ error: { code: "HTTP.INVALID_INPUT" } });
    expect(await alice.getGroup()).toBe("admin");
  });

  it("decides permissions, not the mock user: the same person can create a Model only while simulating admin", async () => {
    const t = await open();
    const alice = actor(t, "alice");
    const cred = await alice.must("Credential", "key", credentialSpec(), "v");
    await alice.setGroup("user");
    const spec = { permissions: flags(true), provider: "anthropic", modelId: "claude-sonnet-5-5", baseUrl: "https://x.example.com", credentialRef: { id: cred.id } };
    expectForbidden(await alice.create("Model", "m", spec), "adminOnlyKind");
    await alice.setGroup("admin");
    expect((await alice.create("Model", "m", spec)).status).toBe(201);
  });
});

describe("user create rights", () => {
  it("denies a user every admin-only kind (adminOnlyKind) and creates nothing", async () => {
    const { a, u } = await pair();
    const cred = await a.must("Credential", "key", credentialSpec(), "v");
    const attempts: [string, unknown, string?][] = [
      ["Credential", credentialSpec(), "v"],
      ["Model", { permissions: flags(true), provider: "anthropic", modelId: "claude-sonnet-5-5", baseUrl: "https://x.example.com", credentialRef: { id: cred.id } }],
      ["Connection", connectionSpec()],
      ["GitRepository", gitRepositorySpec()],
      ["Endpoint", endpointSpec()],
    ];
    for (const [kind, spec, value] of attempts) {
      const r = await u.create(kind, "x", spec, value);
      expectForbidden(r, "adminOnlyKind");
      expect(r.body.denials?.[0]?.message).toContain(kind);
    }
    expect((await a.list()).map((o) => o.kind)).toEqual(["Credential"]);
  });

  it("lets a user create a Worker and a Prompt with the kind defaults", async () => {
    const { u } = await pair();
    const p = await u.must("Prompt", "p", promptSpec());
    await u.must("Worker", "w", workerSpec({ systemPrompt: [{ promptRef: { id: p.id } }] }));
  });

  it("denies a user non-default flags on create (flagsAdminOnly)", async () => {
    const { a, u } = await pair();
    expectForbidden(await u.create("Prompt", "p", promptSpec("t", flags(true))), "flagsAdminOnly");
    expectForbidden(await u.create("Worker", "w", workerSpec({ permissions: flags(false, false, true) })), "flagsAdminOnly");
    expectForbidden(await u.create("Worker", "w", workerSpec({ permissions: flags(false, true, false) })), "flagsAdminOnly");
    // an admin may override them
    expect((await a.create("Prompt", "p", promptSpec("t", flags(true, true)))).status).toBe(201);
  });

  it("denies a user changing the flags on update (flagsAdminOnly)", async () => {
    const { u } = await pair();
    const w = await u.must("Worker", "w", workerSpec());
    expectForbidden(await u.update("Worker", w.id, "w", workerSpec({ permissions: flags(false, false, true) })), "flagsAdminOnly");
  });
});

describe("adminEdit", () => {
  it("makes an object read-only and undeletable for a user, but not for an admin", async () => {
    const { a, u } = await pair();
    const p = await a.must("Prompt", "p", promptSpec("orig", flags(true)));
    const w = await a.must("Worker", "w", workerSpec({ permissions: flags(true) }));
    expectForbidden(await u.update("Prompt", p.id, "p", promptSpec("changed", flags(true))), "adminEdit");
    expectForbidden(await u.update("Worker", w.id, "w", workerSpec({ permissions: flags(true), description: "x" })), "adminEdit");
    expectForbidden(await u.remove("Prompt", p.id), "adminEdit");
    // an admin-only kind object (default adminEdit) too
    const m = await makeModel(a, "alpha");
    expectForbidden(await u.update("Model", m.id, "alpha", m.spec), "adminEdit");
    expectForbidden(await u.remove("Model", m.id), "adminEdit");
    expect((await a.update("Prompt", p.id, "p", promptSpec("changed", flags(true)))).status).toBe(200);
    expect((await a.remove("Worker", w.id)).status).toBe(204);
  });

  it("lets a user edit and delete an object without adminEdit", async () => {
    const { a, u } = await pair();
    const p = await a.must("Prompt", "p", promptSpec("orig"));
    expect((await u.update("Prompt", p.id, "p", promptSpec("mine"))).status).toBe(200);
    expect((await u.remove("Prompt", p.id)).status).toBe(204);
  });

  it("lets a user set the value of a Credential without adminEdit", async () => {
    const { a, u } = await pair();
    const c = await a.must("Credential", "c", credentialSpec("api-key", flags()), "v1");
    const r = await u.update("Credential", c.id, "c", credentialSpec("api-key", flags()), "v2");
    expect(r.status).toBe(200);
    expect((await u.value(c.id)).body.value).toBe("v2");
  });
});

describe("adminConnect", () => {
  async function fixtures(a: Actor) {
    const model = await makeModel(a, "fable", flags(true, true));
    const prompt = await a.must("Prompt", "locked", promptSpec("t", flags(false, true)));
    const endpoint = await a.must("Endpoint", "chat", endpointSpec({ permissions: flags(true, true) }));
    const plainPrompt = await a.must("Prompt", "plain", promptSpec());
    return { model, prompt, endpoint, plainPrompt };
  }

  it("denies a user attaching an adminConnect Model, Prompt or Endpoint to a Worker", async () => {
    const { a, u } = await pair();
    const f = await fixtures(a);
    const w = await u.must("Worker", "w", workerSpec());
    const m = await u.update("Worker", w.id, "w", workerSpec({ models: [f.model.id] }));
    expectForbidden(m, "adminConnect");
    expect(m.body.denials?.[0]?.message).toContain("Model 'fable'");
    expectForbidden(await u.update("Worker", w.id, "w", workerSpec({ systemPrompt: [{ promptRef: { id: f.prompt.id } }] })), "adminConnect");
    expectForbidden(await u.update("Worker", w.id, "w", workerSpec({ endpoints: [f.endpoint.id] })), "adminConnect");
    // also on create, and all three listed at once
    const all = await u.create("Worker", "w2", workerSpec({ models: [f.model.id], systemPrompt: [{ promptRef: { id: f.prompt.id } }], endpoints: [f.endpoint.id] }));
    expect(all.status).toBe(403);
    expect(reasons(all).filter((r) => r === "adminConnect")).toHaveLength(3);
    // a non-adminConnect Prompt is fine
    expect((await u.update("Worker", w.id, "w", workerSpec({ systemPrompt: [{ promptRef: { id: f.plainPrompt.id } }] }))).status).toBe(200);
  });

  it("keeps an already-attached adminConnect object through user edits, and lets the user remove it", async () => {
    const { a, u } = await pair();
    const f = await fixtures(a);
    const w = await a.must("Worker", "w", workerSpec({ models: [f.model.id], systemPrompt: [{ promptRef: { id: f.prompt.id } }], endpoints: [f.endpoint.id] }));
    const keep = await u.update("Worker", w.id, "w", workerSpec({ models: [f.model.id], systemPrompt: [{ promptRef: { id: f.prompt.id } }], endpoints: [f.endpoint.id], description: "edited" }));
    expect(keep.status, JSON.stringify(keep.body)).toBe(200);
    const removed = await u.update("Worker", w.id, "w", workerSpec({ description: "edited" }));
    expect(removed.status, JSON.stringify(removed.body)).toBe(200);
    expect(removed.body.object?.spec.modelRefs).toEqual([]);
    // and re-adding it is denied again
    expectForbidden(await u.update("Worker", w.id, "w", workerSpec({ models: [f.model.id] })), "adminConnect");
  });

  it("lets an admin attach adminConnect objects", async () => {
    const { a } = await pair();
    const f = await fixtures(a);
    expect((await a.create("Worker", "w", workerSpec({ models: [f.model.id], endpoints: [f.endpoint.id] }))).status).toBe(201);
  });
});

describe("adminRelate on a Worker", () => {
  async function relatedWorker(a: Actor) {
    const p1 = await a.must("Prompt", "p1", promptSpec("one"));
    const p2 = await a.must("Prompt", "p2", promptSpec("two"));
    const m = await makeModel(a, "alpha");
    const parts = { permissions: flags(false, false, true), systemPrompt: [{ promptRef: { id: p1.id } }, { text: "inline" }], models: [m.id] };
    const w = await a.must("Worker", "w", workerSpec(parts));
    return { p1, p2, m, w, parts };
  }

  it("blocks a user adding, removing, replacing or reordering contained items", async () => {
    const { a, u } = await pair();
    const { p1, p2, w, parts } = await relatedWorker(a);
    const attempts = [
      { ...parts, systemPrompt: [...parts.systemPrompt, { promptRef: { id: p2.id } }] }, // add
      { ...parts, systemPrompt: [{ promptRef: { id: p1.id } }] }, // remove inline text
      { ...parts, systemPrompt: [{ promptRef: { id: p2.id } }, { text: "inline" }] }, // replace
      { ...parts, systemPrompt: [{ text: "inline" }, { promptRef: { id: p1.id } }] }, // reorder
      { ...parts, models: [] }, // remove a Model
    ];
    for (const p of attempts) expectForbidden(await u.update("Worker", w.id, "w", workerSpec(p)), "adminRelate");
  });

  it("allows a user to edit the description and inline text in place", async () => {
    const { a, u } = await pair();
    const { p1, w, parts } = await relatedWorker(a);
    const r = await u.update("Worker", w.id, "w", workerSpec({ ...parts, description: "new description", systemPrompt: [{ promptRef: { id: p1.id } }, { text: "edited inline" }] }));
    expect(r.status, JSON.stringify(r.body)).toBe(200);
    expect(r.body.object?.spec).toMatchObject({ description: "new description", systemPrompt: [{ promptRef: { id: p1.id } }, { text: "edited inline" }] });
  });

  it("denies a user deleting a Worker with adminRelate that contains objects, but allows an empty one", async () => {
    const { a, u } = await pair();
    const { w } = await relatedWorker(a);
    expectForbidden(await u.remove("Worker", w.id), "adminRelate");
    const empty = await a.must("Worker", "empty", workerSpec({ permissions: flags(false, false, true), systemPrompt: [{ text: "only text" }] }));
    // inline text is not a relation, so the Worker contains no objects (DM-INV-23 reading)
    expect((await u.remove("Worker", empty.id)).status).toBe(204);
    expect((await a.remove("Worker", w.id)).status).toBe(204);
  });

  it("lets an admin change the lists", async () => {
    const { a } = await pair();
    const { w, parts } = await relatedWorker(a);
    expect((await a.update("Worker", w.id, "w", workerSpec({ ...parts, models: [] }))).status).toBe(200);
  });
});

describe("adminRelate on other containers", () => {
  it("blocks a user changing an Endpoint's credential when the Endpoint has adminRelate but not adminEdit", async () => {
    const { a, u } = await pair();
    const c1 = await a.must("Credential", "b1", credentialSpec("bearer-token"), "v");
    const c2 = await a.must("Credential", "b2", credentialSpec("bearer-token"), "v");
    const e = await a.must("Endpoint", "e", endpointSpec({ permissions: flags(false, false, true), type: "bearer-token", credentialRef: { id: c1.id } }));
    expectForbidden(await u.update("Endpoint", e.id, "e", { ...e.spec, credentialRef: { id: c2.id } }), "adminRelate");
    // enabling the external side is a plain update
    const r = await u.update("Endpoint", e.id, "e", { ...e.spec, external: true });
    expect(r.status, JSON.stringify(r.body)).toBe(200);
  });
});
