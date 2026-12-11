import { connectTestStage, createTestApp, mockUsers, type TestApp } from "@lago-morph/prototype-framework/testing";
import { afterAll, beforeAll, expect, inject, it } from "vitest";
import app from "../../src/app";
import { z } from "zod";
import { groupSchema } from "../../src/shared/model";

const wire = z.object({ id: z.string(), name: z.string() });
const simStateSchema = z.object({ group: groupSchema });
const objectResultSchema = z.object({ object: wire });
const objectListSchema = z.object({ objects: z.array(wire) });

declare module "vitest" {
  interface ProvidedContext {
    /** Set by the `smoke` command: run against the stage it targets instead of in-process. */
    prototypeFrameworkSmoke: boolean;
  }
}

// One file, two ways: in-process during `verify`, against a test stage under `smoke`.
// It never clears or reloads the database, so it leaves other people's data alone.
let base: TestApp;
let user: TestApp;
const json = (method: string, body: unknown): RequestInit => ({ method, headers: { "content-type": "application/json" }, body: JSON.stringify(body) });

beforeAll(async () => {
  base = inject("prototypeFrameworkSmoke") === true ? await connectTestStage() : await createTestApp(app);
  user = base.as(mockUsers.user(`smoke-${crypto.randomUUID()}`));
});

afterAll(async () => {
  await user.dispose();
  await base.dispose();
});

it("the app is healthy", async () => {
  expect((await base.request("/api/__framework/health")).status).toBe(204);
});

it("a signed-out visitor is refused", async () => {
  expect((await base.request("/api/objects")).status).toBe(401);
});

it("the simulated group can be switched and read back", async () => {
  const put = await user.request("/api/state", json("PUT", { group: "user" }));
  expect(put.status).toBe(200);
  expect(simStateSchema.parse(await (await user.request("/api/state")).json()).group).toBe("user");
});

it("a Prompt can be created, read back and deleted", async () => {
  const name = `smoke-${crypto.randomUUID().slice(0, 8)}`;
  const created = await user.request("/api/objects/Prompt", json("POST", { name, spec: { permissions: { adminEdit: false, adminConnect: false, adminRelate: false }, text: "smoke" } }));
  expect(created.status).toBe(201);
  const { object } = objectResultSchema.parse(await created.json());
  const list = objectListSchema.parse(await (await user.request("/api/objects")).json());
  expect(list.objects.some((o) => o.id === object.id && o.name === name)).toBe(true);
  expect((await user.request(`/api/objects/Prompt/${object.id}`, { method: "DELETE" })).status).toBe(204);
});
