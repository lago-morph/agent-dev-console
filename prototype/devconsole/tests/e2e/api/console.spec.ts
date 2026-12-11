import { expect, test, type APIRequestContext, type APIResponse } from "@playwright/test";
import type { Group } from "../../../src/shared/model";
import type { CredentialValue, DataResult, ForbiddenBody, InUseBody, InvalidBody, ObjectList, ObjectResult, SimState } from "../../../src/shared/types";

/**
 * The Agent Developer Console flows end to end, through the HTTP API of a local `dev` server:
 * a person signs in, picks a simulated group (admin or user), and creates, edits and deletes the
 * console objects (Credential, Model, Prompt, Endpoint, Worker) under that group's rights; the two
 * prototype buttons clear the database and load the themed test data.
 *
 * Edge cases, listed before the tests (the skill's reference/testing/e2e.md):
 * - Boundaries: a name of 64 characters (one past the DNS-label limit of 63) is refused with 422
 *   "invalid"; an empty database after "clear" lists 0 objects. The 500-object cap is not reached
 *   here: e2e keeps data small and the cap is tested in-process.
 * - Text: an upper-case name, a name with `/` and `..`, and a name ending in `-` are refused (422).
 *   Unicode and percent-encoding do not apply beyond that: names are DNS labels, refused by the
 *   same pattern. Prefix names: a Worker named like an existing one plus a suffix is a distinct
 *   object (unique names per test cover this).
 * - Order and time: objects are listed oldest first; only membership is asserted because other
 *   specs and earlier runs share the server. There is no expiry.
 * - Access: anonymous is refused (401) on reads, writes, the group switch and the data buttons;
 *   simulated "user" is refused admin-only kinds (403 adminOnlyKind), editing an adminEdit object
 *   (403 adminEdit) and displaying a Credential value (403 credentialValue); admin may do all
 *   three. "Another user's data" does not apply: console objects are shared by every person, only
 *   the simulated group is per person (a fresh person starts as admin).
 * - Repetition: switching group twice ends where it started; creating the same name twice is
 *   refused (422). Concurrent requests do not apply: one worker, and the prototype promises nothing.
 * - Failures: deleting an object that still has a relationship (it holds one, or another object
 *   holds it) is refused (409 inUse listing both sides) and the object stays; an unknown kind is
 *   404. An unavailable database is in-process only.
 *
 * Load test data / Clear database affect every object on the server, so that flow is one test, run
 * last; every other test makes its own uniquely named objects and tolerates others existing.
 */

test.describe.configure({ mode: "serial" });

/** Signs `request` in as a fresh mock person (local data is kept between runs) and returns its ID. */
async function signIn(request: APIRequestContext): Promise<string> {
  const id = `e2e-${crypto.randomUUID()}`;
  const res = await request.post("/api/auth/mock-login", { data: { level: "user", id } });
  expect(res.status()).toBe(204);
  return id;
}

async function setGroup(request: APIRequestContext, group: Group): Promise<void> {
  const res = await request.put("/api/state", { data: { group } });
  expect(res.status()).toBe(200);
  const body: SimState = await res.json();
  expect(body).toEqual({ group });
}

async function frameworkCode(res: APIResponse): Promise<string | undefined> {
  const body: { error?: { code?: string } } = await res.json();
  return body.error?.code;
}

/** A short unique DNS label, so runtime agent ids (`worker-model`) stay under 63 characters. */
const uniqueName = (prefix: string): string => `${prefix}-${crypto.randomUUID().slice(0, 8)}`;

const flags = (adminEdit: boolean): { adminEdit: boolean; adminConnect: boolean } => ({ adminEdit, adminConnect: false });

async function create(request: APIRequestContext, kind: string, name: string, spec: Record<string, unknown>, value?: string): Promise<ObjectResult> {
  const res = await request.post(`/api/objects/${kind}`, { data: value === undefined ? { name, spec } : { name, spec, value } });
  expect(res.status(), `${kind} ${name}: ${await res.text()}`).toBe(201);
  const body: ObjectResult = await res.json();
  expect(body.object).toMatchObject({ kind, name });
  return body;
}

async function listObjects(request: APIRequestContext): Promise<ObjectList> {
  const res = await request.get("/api/objects");
  expect(res.status()).toBe(200);
  const body: ObjectList = await res.json();
  return body;
}

const credentialSpec = { permissions: flags(true), type: "api-key" };
const promptSpec = (text: string): Record<string, unknown> => ({ permissions: flags(false), text, format: "markdown" });
const modelSpec = (credentialId: string): Record<string, unknown> => ({
  permissions: flags(true),
  provider: "anthropic",
  modelId: "claude-sonnet-5-5",
  baseUrl: "https://api.anthropic.com",
  credentialRef: { id: credentialId },
});
const endpointSpec = { permissions: flags(true), type: "open", internal: true, external: false };
const workerSpec = (refs: { promptId?: string; modelId?: string; endpointId?: string }): Record<string, unknown> => ({
  permissions: flags(false),
  systemPrompt: refs.promptId === undefined ? [{ text: "You are helpful." }] : [{ promptRef: { id: refs.promptId } }, { text: "Be brief." }],
  modelRefs: refs.modelId === undefined ? [] : [{ id: refs.modelId }],
  connectionRefs: [],
  gitRepositoryRefs: [],
  endpointRefs: refs.endpointId === undefined ? [] : [{ id: refs.endpointId }],
});

test("anonymous requests are refused", async ({ request }) => {
  const calls: Promise<APIResponse>[] = [
    request.get("/api/objects"),
    request.get("/api/state"),
    request.put("/api/state", { data: { group: "user" } }),
    request.post("/api/objects/Prompt", { data: { name: "anon", spec: promptSpec("hi") } }),
    request.post("/api/data/clear"),
    request.post("/api/data/load-test"),
  ];
  for (const res of await Promise.all(calls)) {
    expect(res.status(), res.url()).toBe(401);
    expect(await frameworkCode(res)).toBe("AUTH.UNAUTHENTICATED");
  }
});

test("the simulated group starts as admin and switches to user and back", async ({ request }) => {
  await signIn(request);
  const first = await request.get("/api/state");
  expect(first.status()).toBe(200);
  const initial: SimState = await first.json();
  expect(initial).toEqual({ group: "admin" });

  await setGroup(request, "user");
  const asUser: SimState = await (await request.get("/api/state")).json();
  expect(asUser).toEqual({ group: "user" });

  await setGroup(request, "admin");
  const back: SimState = await (await request.get("/api/state")).json();
  expect(back).toEqual({ group: "admin" });

  // The group is per person: a fresh person starts as admin whatever the last one chose.
  await setGroup(request, "user");
  await signIn(request);
  const fresh: SimState = await (await request.get("/api/state")).json();
  expect(fresh).toEqual({ group: "admin" });

  const bad = await request.put("/api/state", { data: { group: "root" } });
  expect(bad.status()).toBe(400);
  expect(await frameworkCode(bad)).toBe("HTTP.INVALID_INPUT");
});

test("an admin builds a Worker from a Credential, Model, Prompt and Endpoint", async ({ request }) => {
  await signIn(request);
  const credential = await create(request, "Credential", uniqueName("cred"), credentialSpec, "sk-test-value");
  expect(credential.object.spec).toMatchObject({ valueVersion: 1 });
  const model = await create(request, "Model", uniqueName("m"), modelSpec(credential.object.id));
  const prompt = await create(request, "Prompt", uniqueName("p"), promptSpec("# Role\nYou review code. Ünïcödé ✓"));
  const endpoint = await create(request, "Endpoint", uniqueName("ep"), endpointSpec);
  const workerName = uniqueName("w");
  const worker = await create(
    request,
    "Worker",
    workerName,
    workerSpec({ promptId: prompt.object.id, modelId: model.object.id, endpointId: endpoint.object.id }),
  );

  const list = await listObjects(request);
  const listed = list.objects.find((o) => o.id === worker.object.id);
  expect(listed).toMatchObject({ kind: "Worker", name: workerName });
  expect(listed?.spec).toMatchObject({
    modelRefs: [{ id: model.object.id }],
    endpointRefs: [{ id: endpoint.object.id }],
    systemPrompt: [{ promptRef: { id: prompt.object.id } }, { text: "Be brief." }],
  });
  for (const o of [credential, model, prompt, endpoint]) {
    expect(list.objects.some((x) => x.id === o.object.id)).toBe(true);
  }

  // The same name twice is refused; a name that only shares a prefix is not.
  const dup = await request.post("/api/objects/Worker", { data: { name: workerName, spec: workerSpec({}) } });
  expect(dup.status()).toBe(422);
  const dupBody: InvalidBody = await dup.json();
  expect(dupBody.code).toBe("invalid");
  await create(request, "Worker", `${workerName}-2`, workerSpec({}));

  const unknownKind = await request.post("/api/objects/Gadget", { data: { name: uniqueName("g"), spec: {} } });
  expect(unknownKind.status()).toBe(404);
});

test("a user is refused creating a Model but creates a Prompt and a Worker", async ({ request }) => {
  await signIn(request);
  // As admin, set up a Credential for the Model attempt.
  const credential = await create(request, "Credential", uniqueName("cred"), credentialSpec, "sk-user-test");
  await setGroup(request, "user");

  const modelName = uniqueName("m");
  const refused = await request.post("/api/objects/Model", { data: { name: modelName, spec: modelSpec(credential.object.id) } });
  expect(refused.status()).toBe(403);
  const denied: ForbiddenBody = await refused.json();
  expect(denied.code).toBe("forbidden");
  expect(denied.denials.map((d) => d.reason)).toEqual(["adminOnlyKind"]);
  expect((await listObjects(request)).objects.some((o) => o.kind === "Model" && o.name === modelName)).toBe(false);

  // A user may not set non-default permission flags either.
  const flagged = await request.post("/api/objects/Prompt", { data: { name: uniqueName("p"), spec: { ...promptSpec("x"), permissions: flags(true) } } });
  expect(flagged.status()).toBe(403);
  const flaggedBody: ForbiddenBody = await flagged.json();
  expect(flaggedBody.denials.map((d) => d.reason)).toContain("flagsAdminOnly");

  const prompt = await create(request, "Prompt", uniqueName("p"), promptSpec("Summarise the thread."));
  const worker = await create(request, "Worker", uniqueName("w"), workerSpec({ promptId: prompt.object.id }));
  const list = await listObjects(request);
  expect(list.objects.some((o) => o.id === worker.object.id)).toBe(true);
  expect(list.objects.some((o) => o.id === prompt.object.id)).toBe(true);
});

test("a user cannot edit an adminEdit object; an admin can", async ({ request }) => {
  await signIn(request);
  const name = uniqueName("ep");
  const endpoint = await create(request, "Endpoint", name, endpointSpec);
  await setGroup(request, "user");

  const edit = await request.put(`/api/objects/Endpoint/${endpoint.object.id}`, { data: { name, spec: { ...endpointSpec, description: "changed" } } });
  expect(edit.status()).toBe(403);
  const denied: ForbiddenBody = await edit.json();
  expect(denied.code).toBe("forbidden");
  expect(denied.denials.map((d) => d.reason)).toEqual(["adminEdit"]);

  const del = await request.delete(`/api/objects/Endpoint/${endpoint.object.id}`);
  expect(del.status()).toBe(403);
  const delBody: ForbiddenBody = await del.json();
  expect(delBody.denials.map((d) => d.reason)).toEqual(["adminEdit"]);

  await setGroup(request, "admin");
  const ok = await request.put(`/api/objects/Endpoint/${endpoint.object.id}`, { data: { name, spec: { ...endpointSpec, description: "changed" } } });
  expect(ok.status()).toBe(200);
  const updated: ObjectResult = await ok.json();
  expect(updated.object.spec).toMatchObject({ description: "changed" });

  const missing = await request.put(`/api/objects/Endpoint/${crypto.randomUUID()}`, { data: { name, spec: endpointSpec } });
  expect(missing.status()).toBe(404);
  expect(await frameworkCode(missing)).toBe("HTTP.NOT_FOUND");
});

test("deleting an object with relationships is refused on both sides; once removed it deletes", async ({ request }) => {
  await signIn(request);
  const promptName = uniqueName("p");
  const prompt = await create(request, "Prompt", promptName, promptSpec("In use."));
  const workerName = uniqueName("w");
  const worker = await create(request, "Worker", workerName, workerSpec({ promptId: prompt.object.id }));

  const refused = await request.delete(`/api/objects/Prompt/${prompt.object.id}`);
  expect(refused.status()).toBe(409);
  const inUse: InUseBody = await refused.json();
  expect(inUse).toMatchObject({ code: "inUse", contains: [], referrers: [`Worker '${workerName}'`] });
  expect((await listObjects(request)).objects.some((o) => o.id === prompt.object.id)).toBe(true);

  // The Worker holds the Prompt, so it cannot be deleted either.
  const refusedWorker = await request.delete(`/api/objects/Worker/${worker.object.id}`);
  expect(refusedWorker.status()).toBe(409);
  const holds: InUseBody = await refusedWorker.json();
  expect(holds).toMatchObject({ code: "inUse", contains: [`Prompt '${promptName}'`], referrers: [] });

  // Remove the relationship, then both go.
  const detached = await request.put(`/api/objects/Worker/${worker.object.id}`, { data: { name: workerName, spec: workerSpec({}) } });
  expect(detached.status()).toBe(200);
  expect((await request.delete(`/api/objects/Worker/${worker.object.id}`)).status()).toBe(204);
  expect((await request.delete(`/api/objects/Prompt/${prompt.object.id}`)).status()).toBe(204);
  const after = await listObjects(request);
  expect(after.objects.some((o) => o.id === prompt.object.id || o.id === worker.object.id)).toBe(false);

  const again = await request.delete(`/api/objects/Prompt/${prompt.object.id}`);
  expect(again.status()).toBe(404);
});

test("a Credential value is absent from the list and displayable only by an admin", async ({ request }) => {
  await signIn(request);
  const secret = `sk-${crypto.randomUUID()}`;
  const credential = await create(request, "Credential", uniqueName("cred"), credentialSpec, secret);

  const listRes = await request.get("/api/objects");
  expect(listRes.status()).toBe(200);
  const listText = await listRes.text();
  expect(listText).not.toContain(secret);
  const list: ObjectList = JSON.parse(listText);
  expect(list.objects.find((o) => o.id === credential.object.id)?.spec).not.toHaveProperty("value");

  const shown = await request.get(`/api/credentials/${credential.object.id}/value`);
  expect(shown.status()).toBe(200);
  const value: CredentialValue = await shown.json();
  expect(value).toEqual({ value: secret });

  await setGroup(request, "user");
  const hidden = await request.get(`/api/credentials/${credential.object.id}/value`);
  expect(hidden.status()).toBe(403);
  const hiddenText = await hidden.text();
  expect(hiddenText).not.toContain(secret);
  const denied: ForbiddenBody = JSON.parse(hiddenText);
  expect(denied.code).toBe("forbidden");
  expect(denied.denials.map((d) => d.reason)).toEqual(["credentialValue"]);

  // A new Credential needs a value.
  await setGroup(request, "admin");
  const noValue = await request.post("/api/objects/Credential", { data: { name: uniqueName("cred"), spec: credentialSpec } });
  expect(noValue.status()).toBe(422);
  const noValueBody: InvalidBody = await noValue.json();
  expect(noValueBody.code).toBe("invalid");
});

test("a bad name is refused with 422 invalid", async ({ request }) => {
  await signIn(request);
  const bad = ["Upper-Case", "../etc", "a/b", "trailing-", "", "x".repeat(64)];
  for (const name of bad) {
    const res = await request.post("/api/objects/Prompt", { data: { name, spec: promptSpec("text") } });
    expect(res.status(), JSON.stringify(name.slice(0, 20))).toBe(422);
    const body: InvalidBody = await res.json();
    expect(body.code).toBe("invalid");
    expect(body.errors.some((e) => e.startsWith("name:"))).toBe(true);
    expect((await listObjects(request)).objects.some((o) => o.kind === "Prompt" && o.name === name)).toBe(false);
  }
  // 63 characters is the limit and is accepted.
  const longest = `${uniqueName("p")}-${"x".repeat(52)}`;
  expect(longest).toHaveLength(63);
  await create(request, "Prompt", longest, promptSpec("text"));

  // A spec that fails its schema is refused the same way.
  const badSpec = await request.post("/api/objects/Prompt", { data: { name: uniqueName("p"), spec: { permissions: flags(false), text: "" } } });
  expect(badSpec.status()).toBe(422);
  const badSpecBody: InvalidBody = await badSpec.json();
  expect(badSpecBody.code).toBe("invalid");
});

// Touches every object on the server: kept as the one test of the data buttons, run last.
test("load test data, then clear the database", async ({ request }) => {
  await signIn(request);
  const loaded = await request.post("/api/data/load-test");
  expect(loaded.status()).toBe(200);
  const loadedBody: DataResult = await loaded.json();
  expect(loadedBody).toEqual({ objects: 33 });

  const themed = await listObjects(request);
  expect(themed.objects).toHaveLength(33);
  const names = themed.objects.map((o) => `${o.kind}/${o.name}`);
  for (const expected of ["Worker/otter", "Model/alpha", "Prompt/allegro", "Credential/oak", "Connection/ruby", "GitRepository/amazon", "Endpoint/orion"]) {
    expect(names).toContain(expected);
  }

  // Loading again replaces rather than adds.
  const reloaded: DataResult = await (await request.post("/api/data/load-test")).json();
  expect(reloaded).toEqual({ objects: 33 });
  expect((await listObjects(request)).objects).toHaveLength(33);

  // Any group may use the buttons.
  await setGroup(request, "user");
  const cleared = await request.post("/api/data/clear");
  expect(cleared.status()).toBe(200);
  const clearedBody: DataResult = await cleared.json();
  expect(clearedBody).toEqual({ objects: 0 });
  expect((await listObjects(request)).objects).toEqual([]);
});
