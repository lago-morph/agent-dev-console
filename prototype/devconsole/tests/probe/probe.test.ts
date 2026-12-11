import { connectProbeStage, createTestApp, probeTestApp, type ProbeClient, type TestApp } from "@lago-morph/prototype-framework/testing";
import { afterAll, beforeAll, expect, inject, it } from "vitest";
import app from "../../src/app";

declare module "vitest" {
  interface ProvidedContext {
    /** Set by the `probe` command: observe the stage it targets instead of running in-process. */
    prototypeFrameworkProbe: boolean;
  }
}

// One file, two ways: in-process during `verify`, against any stage (production too) under `probe`.
let local: TestApp | undefined;
let probe: ProbeClient;

beforeAll(async () => {
  if (inject("prototypeFrameworkProbe") === true) {
    probe = await connectProbeStage();
  } else {
    local = await createTestApp(app);
    probe = probeTestApp(local);
  }
});

afterAll(async () => {
  await local?.dispose();
});

it("the app is healthy", async () => {
  expect((await probe.request("/api/__framework/health")).status).toBe(204);
});

it("a signed-out visitor cannot read console objects", async () => {
  const res = await probe.request("/api/objects");
  expect(res.status).toBe(401);
  const body: { error: { code: string } } = await res.json();
  expect(body.error.code).toBe("AUTH.UNAUTHENTICATED");
});
