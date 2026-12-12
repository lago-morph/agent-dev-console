import { describe, expect, it } from "vitest";
import {
  actor,
  connectionSpec,
  credentialSpec,
  egress,
  endpointSpec,
  gitRepositorySpec,
  json,
  makeModel,
  modelSpec,
  open,
  promptSpec,
  workerSpec,
  refId,
  type Actor,
  type Res,
} from "./console-helpers";

async function adminSetup(): Promise<Actor> {
  const t = await open();
  return actor(t, "alice");
}

const errorsOf = (r: Res): string => (r.body.errors ?? []).join(" | ");

describe("authentication", () => {
  it("refuses every route to an anonymous request with 401 AUTH.UNAUTHENTICATED", async () => {
    const t = await open();
    const routes: [string, RequestInit | undefined][] = [
      ["/api/state", undefined],
      ["/api/state", json("PUT", { group: "user" })],
      ["/api/objects", undefined],
      ["/api/objects/Prompt", json("POST", { name: "p", spec: promptSpec() })],
      ["/api/objects/Prompt/00000000-0000-4000-8000-000000000000", json("PUT", { name: "p", spec: promptSpec() })],
      ["/api/objects/Prompt/00000000-0000-4000-8000-000000000000", { method: "DELETE" }],
      ["/api/credentials/00000000-0000-4000-8000-000000000000/value", undefined],
      ["/api/data/clear", { method: "POST" }],
    ];
    for (const [path, init] of routes) {
      const r = await t.request(path, init);
      expect(r.status, `${init?.method ?? "GET"} ${path}`).toBe(401);
      expect(await r.json()).toMatchObject({ error: { code: "AUTH.UNAUTHENTICATED" } });
    }
  });
});

describe("create, update, delete basics (admin)", () => {
  it("creates one object of each of the 7 kinds with minimal valid specs and lists them", async () => {
    const a = await adminSetup();
    const cred = await a.must("Credential", "key", credentialSpec(), "sk-1");
    const model = await a.must("Model", "alpha", modelSpec(cred.id));
    const conn = await a.must("Connection", "github-api", connectionSpec());
    const repo = await a.must("GitRepository", "repo", gitRepositorySpec());
    const ep = await a.must("Endpoint", "chat", endpointSpec());
    const prompt = await a.must("Prompt", "style", promptSpec());
    const worker = await a.must(
      "Worker",
      "review",
      workerSpec({ systemPrompt: [{ promptRef: { id: prompt.id } }, { text: "inline" }], models: [model.id], connections: [conn.id], gitRepositories: [repo.id], endpoints: [ep.id] }),
    );
    expect(worker.kind).toBe("Worker");
    expect(cred.spec).toMatchObject({ type: "api-key", valueVersion: 1 });
    const all = await a.list();
    expect(all.map((o) => `${o.kind}/${o.name}`).sort()).toEqual(
      ["Credential/key", "Model/alpha", "Connection/github-api", "GitRepository/repo", "Endpoint/chat", "Prompt/style", "Worker/review"].sort(),
    );
  });

  it("returns 404 HTTP.NOT_FOUND for an unknown kind or id", async () => {
    const a = await adminSetup();
    const p = await a.must("Prompt", "p", promptSpec());
    const unknownKind = await a.create("Widget", "x", {});
    expect(unknownKind.status).toBe(404);
    expect(unknownKind.body).toMatchObject({ error: { code: "HTTP.NOT_FOUND" } });
    expect((await a.update("Prompt", "00000000-0000-4000-8000-000000000000", "p", promptSpec())).body).toMatchObject({ error: { code: "HTTP.NOT_FOUND" } });
    expect((await a.remove("Prompt", "not-a-uuid")).status).toBe(404);
    // right id, wrong kind
    expect((await a.remove("Model", p.id)).status).toBe(404);
    expect((await a.value(p.id)).status).toBe(404);
  });

  it("returns 400 HTTP.INVALID_INPUT for a malformed body", async () => {
    const a = await adminSetup();
    const r = await a.req("/api/objects/Prompt", json("POST", { name: 3 }));
    expect(r.status).toBe(400);
    expect(r.body).toMatchObject({ error: { code: "HTTP.INVALID_INPUT" } });
    const r2 = await a.req("/api/objects/Prompt", { method: "POST", headers: { "content-type": "application/json" }, body: "{not json" });
    expect(r2.status).toBe(400);
  });

  it("returns 422 invalid for a spec that fails its schema", async () => {
    const a = await adminSetup();
    const r = await a.create("Prompt", "p", { permissions: {}, text: "" });
    expect(r.status).toBe(422);
    expect(r.body.code).toBe("invalid");
    expect(r.body.errors?.length).toBeGreaterThan(0);
  });

  it("updates an object in place and deletes an unreferenced one", async () => {
    const a = await adminSetup();
    const p = await a.must("Prompt", "p", promptSpec("one"));
    const u = await a.update("Prompt", p.id, "p2", promptSpec("two"));
    expect(u.status).toBe(200);
    expect(u.body.object).toMatchObject({ id: p.id, name: "p2", spec: { text: "two" } });
    expect((await a.remove("Prompt", p.id)).status).toBe(204);
    expect(await a.list()).toEqual([]);
  });

  it("rejects deleting a referenced object with 409 inUse listing the referrers (for any group)", async () => {
    const t = await open();
    const a = actor(t, "alice");
    const u = actor(t, "bob");
    await u.setGroup("user");
    const p = await a.must("Prompt", "shared", promptSpec());
    await a.must("Worker", "w1", workerSpec({ systemPrompt: [{ promptRef: { id: p.id } }] }));
    await a.must("Worker", "w2", workerSpec({ systemPrompt: [{ promptRef: { id: p.id } }] }));
    for (const who of [a, u]) {
      const r = await who.remove("Prompt", p.id);
      expect(r.status).toBe(409);
      expect(r.body.code).toBe("inUse");
      expect([...(r.body.referrers ?? [])].sort()).toEqual(["Worker 'w1'", "Worker 'w2'"]);
    }
    const m = await makeModel(a, "alpha");
    const credId = refId(m.spec.credentialRef);
    const r = await a.remove("Credential", credId);
    expect(r.status).toBe(409);
    expect(r.body.referrers).toEqual(["Model 'alpha'"]);
  });
});

describe("Credential values", () => {
  async function setup() {
    const t = await open();
    const a = actor(t, "alice");
    const u = actor(t, "bob");
    await u.setGroup("user");
    return { t, a, u };
  }

  it("never includes a value in GET /api/objects or in the write response", async () => {
    const { a } = await setup();
    const r = await a.create("Credential", "key", credentialSpec(), "super-secret-value");
    expect(r.status).toBe(201);
    expect(JSON.stringify(r.body)).not.toContain("super-secret-value");
    const raw = await a.req("/api/objects");
    expect(JSON.stringify(raw.body)).not.toContain("super-secret-value");
    const first = raw.body.objects?.[0];
    expect(first).toBeDefined();
    expect(JSON.stringify(first)).not.toMatch(/"value"/);
  });

  it("is displayable by an admin, and by a user only when adminEdit is unset", async () => {
    const { a, u } = await setup();
    const locked = await a.must("Credential", "locked", credentialSpec("api-key"), "v-locked");
    const open_ = await a.must("Credential", "open", credentialSpec("api-key", { adminEdit: false, adminConnect: false }), "v-open");
    expect((await a.value(locked.id)).body).toEqual(expect.objectContaining({ value: "v-locked" }));
    expect((await a.value(open_.id)).body).toEqual(expect.objectContaining({ value: "v-open" }));
    const denied = await u.value(locked.id);
    expect(denied.status).toBe(403);
    expect(denied.body.code).toBe("forbidden");
    expect(denied.body.denials?.[0]?.reason).toBe("credentialValue");
    const ok = await u.value(open_.id);
    expect(ok.status).toBe(200);
    expect(ok.body.value).toBe("v-open");
  });

  it("updates the value and bumps valueVersion only when a value is sent", async () => {
    const { a } = await setup();
    const c = await a.must("Credential", "key", credentialSpec(), "v1");
    const keep = await a.update("Credential", c.id, "key", { ...credentialSpec(), description: "d" });
    expect(keep.status).toBe(200);
    expect(keep.body.object?.spec.valueVersion).toBe(1);
    expect((await a.value(c.id)).body.value).toBe("v1");
    const bump = await a.update("Credential", c.id, "key", credentialSpec(), "v2");
    expect(bump.body.object?.spec.valueVersion).toBe(2);
    expect((await a.value(c.id)).body.value).toBe("v2");
  });

  it("rejects a new Credential without a value with 422", async () => {
    const { a } = await setup();
    for (const value of [undefined, ""]) {
      const r = await a.create("Credential", "key", credentialSpec(), value);
      expect(r.status).toBe(422);
      expect(errorsOf(r)).toMatch(/needs a value/);
    }
  });

  it("rejects changing a Credential's type with 422", async () => {
    const { a } = await setup();
    const c = await a.must("Credential", "key", credentialSpec("api-key"), "v1");
    const r = await a.update("Credential", c.id, "key", credentialSpec("bearer-token"));
    expect(r.status).toBe(422);
    expect(errorsOf(r)).toMatch(/type cannot be changed/);
  });

  it("deleting a Credential deletes its value too", async () => {
    const { a } = await setup();
    const c = await a.must("Credential", "key", credentialSpec(), "v1");
    expect((await a.remove("Credential", c.id)).status).toBe(204);
    expect((await a.value(c.id)).status).toBe(404);
    // a fresh Credential with the same name starts with only its own value
    const c2 = await a.must("Credential", "key", credentialSpec(), "v2");
    expect((await a.value(c2.id)).body.value).toBe("v2");
  });
});

describe("validation", () => {
  it("rejects a bad name", async () => {
    const a = await adminSetup();
    for (const name of ["Bad", "-x", "x-", "a_b", "", "a".repeat(64)]) {
      const r = await a.create("Prompt", name, promptSpec());
      expect(r.status, name).toBe(422);
      expect(errorsOf(r)).toMatch(/^name:/);
    }
    expect((await a.create("Prompt", "a".repeat(63), promptSpec())).status).toBe(201);
  });

  it("rejects a duplicate name within a kind but allows the same name in another kind", async () => {
    const a = await adminSetup();
    await a.must("Prompt", "same", promptSpec());
    const dup = await a.create("Prompt", "same", promptSpec());
    expect(dup.status).toBe(422);
    expect(errorsOf(dup)).toMatch(/Prompt 'same' already exists/);
    expect((await a.create("Worker", "same", workerSpec())).status).toBe(201);
  });

  it("rejects a duplicate name on rename", async () => {
    const a = await adminSetup();
    await a.must("Prompt", "one", promptSpec());
    const two = await a.must("Prompt", "two", promptSpec());
    expect((await a.update("Prompt", two.id, "one", promptSpec())).status).toBe(422);
  });

  it("rejects a Connection/GitRepository cross-kind name clash, both ways", async () => {
    const a = await adminSetup();
    await a.must("Connection", "shared", connectionSpec());
    const r = await a.create("GitRepository", "shared", gitRepositorySpec());
    expect(r.status).toBe(422);
    expect(errorsOf(r)).toMatch(/Connection 'shared' already exists/);
    await a.must("GitRepository", "repo", gitRepositorySpec());
    const r2 = await a.create("Connection", "repo", connectionSpec());
    expect(r2.status).toBe(422);
    expect(errorsOf(r2)).toMatch(/GitRepository 'repo' already exists/);
  });

  it("rejects reserved Endpoint names", async () => {
    const a = await adminSetup();
    for (const name of ["healthz", "livez", "readyz", "metrics"]) {
      const r = await a.create("Endpoint", name, endpointSpec());
      expect(r.status, name).toBe(422);
      expect(errorsOf(r)).toMatch(/reserved/);
    }
  });

  it("rejects an Endpoint whose Credential type does not match its type", async () => {
    const a = await adminSetup();
    const apiKey = await a.must("Credential", "api", credentialSpec("api-key"), "v");
    const hook = await a.must("Credential", "hook", credentialSpec("webhook-shared-secret"), "v");
    const bearer = await a.must("Credential", "bearer", credentialSpec("bearer-token"), "v");
    const r1 = await a.create("Endpoint", "wh", endpointSpec({ type: "webhook", credentialRef: { id: apiKey.id } }));
    expect(r1.status).toBe(422);
    expect(errorsOf(r1)).toMatch(/webhook Endpoint needs a Credential of type webhook-shared-secret/);
    const r2 = await a.create("Endpoint", "bt", endpointSpec({ type: "bearer-token", credentialRef: { id: hook.id } }));
    expect(r2.status).toBe(422);
    expect(errorsOf(r2)).toMatch(/bearer-token Endpoint needs a Credential of type bearer-token/);
    expect((await a.create("Endpoint", "wh", endpointSpec({ type: "webhook", credentialRef: { id: hook.id } }))).status).toBe(201);
    expect((await a.create("Endpoint", "bt", endpointSpec({ type: "bearer-token", credentialRef: { id: bearer.id } }))).status).toBe(201);
    // non-open endpoint without any credential
    const r3 = await a.create("Endpoint", "nocred", endpointSpec({ type: "webhook" }));
    expect(r3.status).toBe(422);
    expect(errorsOf(r3)).toMatch(/credential is required/);
  });

  it("rejects an open Endpoint with a credential", async () => {
    const a = await adminSetup();
    const bearer = await a.must("Credential", "bearer", credentialSpec("bearer-token"), "v");
    const r = await a.create("Endpoint", "e", endpointSpec({ type: "open", credentialRef: { id: bearer.id } }));
    expect(r.status).toBe(422);
    expect(errorsOf(r)).toMatch(/open Endpoint has no credential/);
    const r2 = await a.create("Endpoint", "e", endpointSpec({ type: "open", secretRef: { name: "s", key: "k" } }));
    expect(r2.status).toBe(422);
  });

  it("rejects a Model whose modelId is not in its provider's list", async () => {
    const a = await adminSetup();
    const c = await a.must("Credential", "key", credentialSpec(), "v");
    const r = await a.create("Model", "m", modelSpec(c.id, { provider: "openai", modelId: "claude-sonnet-5-5" }));
    expect(r.status).toBe(422);
    expect(errorsOf(r)).toMatch(/ModelNotAvailable/);
  });

  it("rejects an unknown Model field and drops empty ones", async () => {
    const a = await adminSetup();
    const c = await a.must("Credential", "key", credentialSpec(), "v");
    const r = await a.create("Model", "m", modelSpec(c.id, { fields: { reasoningEffort: "high" } }));
    expect(r.status).toBe(422);
    expect(errorsOf(r)).toMatch(/fields.reasoningEffort: not a field of anthropic/);
    const ok = await a.create("Model", "m", modelSpec(c.id, { fields: { maxTokens: 1000, temperature: "", stream: true } }));
    expect(ok.status).toBe(201);
    expect(ok.body.object?.spec.fields).toEqual({ maxTokens: 1000, stream: true });
  });

  it("rejects a bedrock Model without a region", async () => {
    const a = await adminSetup();
    const c = await a.must("Credential", "key", credentialSpec(), "v");
    const base = { provider: "bedrock", modelId: "anthropic.claude-sonnet-5-5-v1:0" };
    const r = await a.create("Model", "m", modelSpec(c.id, base));
    expect(r.status).toBe(422);
    expect(errorsOf(r)).toMatch(/fields.region: required for bedrock/);
    expect((await a.create("Model", "m", modelSpec(c.id, { ...base, fields: { region: "eu-west-1" } }))).status).toBe(201);
  });

  it("rejects a Model whose Credential has the wrong type, or no credential", async () => {
    const a = await adminSetup();
    const c = await a.must("Credential", "hook", credentialSpec("webhook-shared-secret"), "v");
    expect(errorsOf(await a.create("Model", "m", modelSpec(c.id)))).toMatch(/api-key or bearer-token/);
    const { credentialRef: _drop, ...noCred } = modelSpec(c.id);
    expect(errorsOf(await a.create("Model", "m", noCred))).toMatch(/credential is required/);
  });

  it("explains a GitRepository URL without a repository path, and accepts one with or without .git", async () => {
    const a = await adminSetup();
    const r = await a.create("GitRepository", "repo", gitRepositorySpec({ url: "https://a.com" }));
    expect(r.status).toBe(422);
    expect(errorsOf(r)).toMatch(/url: must be https:\/\/ followed by the host and the repository path, e\.g\. github\.com\/acme\/widgets/);
    expect((await a.create("GitRepository", "plain", gitRepositorySpec({ url: "https://a.com/team/repo" }))).status).toBe(201);
    expect((await a.create("GitRepository", "dotgit", gitRepositorySpec({ url: "https://a.com/team/repo.git" }))).status).toBe(201);
  });

  it("lets two GitRepositories point at remotes with the same repository name", async () => {
    const a = await adminSetup();
    expect((await a.create("GitRepository", "github-test", gitRepositorySpec({ url: "https://github.com/me/test" }))).status).toBe(201);
    expect((await a.create("GitRepository", "bitbucket-test", gitRepositorySpec({ url: "https://bitbucket.org/me/test" }))).status).toBe(201);
  });

  it("checks the GitRepository credential scheme fields", async () => {
    const a = await adminSetup();
    const c = await a.must("Credential", "tok", credentialSpec("bearer-token"), "v");
    const cred = { credentialRef: { id: c.id } };
    const make = (auth: Record<string, unknown>) => a.create("GitRepository", "g", gitRepositorySpec({ auth }));
    expect(errorsOf(await make({ ...cred, scheme: "basic" }))).toMatch(/username: required for Basic/);
    expect(errorsOf(await make({ ...cred, scheme: "header", format: "{{value}}" }))).toMatch(/header name and a format/);
    expect(errorsOf(await make({ scheme: "bearer" }))).toMatch(/credential: a credential is required/);
    expect(errorsOf(await make({ ...cred, scheme: "bearer", username: "x" }))).toMatch(/username: only used with Basic/);
    expect((await make({ ...cred, scheme: "basic", username: "x-access-token" })).status).toBe(201);
  });

  it("accepts a Connection origin without rules and checks rule paths and the credential", async () => {
    const a = await adminSetup();
    expect((await a.create("Connection", "open", connectionSpec({ egress: { origins: [{ name: "api", origin: "https://api.example.com", rules: [] }] } }))).status).toBe(201);
    const slash = await a.create("Connection", "slash", connectionSpec({ egress: { origins: [{ name: "api", origin: "https://api.example.com", rules: [{ id: "r", path: "/repos/", methods: ["GET"] }] }] } }));
    expect(errorsOf(slash)).toMatch(/must not end with '\/'/);
    const noCred = await a.create("Connection", "nocred", connectionSpec({ credential: { in: "header", name: "Authorization", format: "Bearer {{value}}" } }));
    expect(errorsOf(noCred)).toMatch(/credential: a credential is required/);
  });

  it("refuses http:// URLs (all egress is HTTPS)", async () => {
    const a = await adminSetup();
    const c = await a.must("Credential", "key", credentialSpec(), "v");
    expect(errorsOf(await a.create("Model", "m", modelSpec(c.id, { baseUrl: "http://api.example.com" })))).toMatch(/baseUrl: must be https:\/\//);
    expect(errorsOf(await a.create("GitRepository", "g", gitRepositorySpec({ url: "http://github.com/acme/repo" })))).toMatch(/^url:/m);
    expect(errorsOf(await a.create("Connection", "c", connectionSpec({ egress: egress("http://api.example.com") })))).toMatch(/origin: must be https:\/\//);
  });

  it("rejects a Prompt over 65536 UTF-8 bytes and accepts exactly 65536", async () => {
    const a = await adminSetup();
    expect((await a.create("Prompt", "max", promptSpec("x".repeat(65536)))).status).toBe(201);
    const ascii = await a.create("Prompt", "big", promptSpec("x".repeat(65537)));
    expect(ascii.status).toBe(422);
    // under 65536 characters but over 65536 bytes (each "é" is 2 bytes)
    const multi = await a.create("Prompt", "multi", promptSpec("é".repeat(40000)));
    expect(multi.status).toBe(422);
    expect(errorsOf(multi)).toMatch(/larger than 65536 bytes/);
  });

  it("rejects a Worker reference to a missing object or the wrong kind, and duplicate refs", async () => {
    const a = await adminSetup();
    const p = await a.must("Prompt", "p", promptSpec());
    const r = await a.create("Worker", "w", workerSpec({ models: [p.id] }));
    expect(r.status).toBe(422);
    expect(errorsOf(r)).toMatch(/models: no Model with id/);
    const m = await makeModel(a, "alpha");
    const dup = await a.create("Worker", "w", workerSpec({ models: [m.id, m.id] }));
    expect(errorsOf(dup)).toMatch(/models: an entry appears more than once/);
  });

  it("rejects a duplicate runtime agent id across Workers (Worker a-b + Model c vs Worker a + Model b-c)", async () => {
    const a = await adminSetup();
    const c = await makeModel(a, "c");
    const bc = await makeModel(a, "b-c");
    await a.must("Worker", "a-b", workerSpec({ models: [c.id] }));
    const r = await a.create("Worker", "a", workerSpec({ models: [bc.id] }));
    expect(r.status).toBe(422);
    expect(errorsOf(r)).toMatch(/runtime agent id 'a-b-c' is already used by Worker 'a-b'/);
  });

  it("rejects renaming a Model when that creates a runtime agent id clash", async () => {
    const a = await adminSetup();
    const c = await makeModel(a, "c");
    const x = await makeModel(a, "x");
    await a.must("Worker", "a-b", workerSpec({ models: [c.id] })); // a-b-c
    await a.must("Worker", "a", workerSpec({ models: [x.id] })); // a-x
    const r = await a.update("Model", x.id, "b-c", x.spec); // would make a-b-c twice
    expect(r.status).toBe(422);
    expect(errorsOf(r)).toMatch(/runtime agent id 'a-b-c' would be used by Workers/);
    expect((await a.update("Model", x.id, "y", x.spec)).status).toBe(200);
  });

  it("rejects a runtime agent id longer than 63 characters", async () => {
    const a = await adminSetup();
    const m = await makeModel(a, "m".repeat(40));
    const r = await a.create("Worker", "w".repeat(30), workerSpec({ models: [m.id] }));
    expect(r.status).toBe(422);
    expect(errorsOf(r)).toMatch(/longer than 63/);
  });
});


describe("credential value on update", () => {
  it("refuses an empty value", async () => {
    const a = await adminSetup();
    const created = await a.must("Credential", "oak", credentialSpec("generic"), "x");
    const res = await a.update("Credential", created.id, "oak", created.spec, "");
    expect(res.status).toBe(422);
  });
});
