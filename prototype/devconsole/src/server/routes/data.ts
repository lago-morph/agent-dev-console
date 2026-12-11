import { atomic, newId, now, requireUser, type PortableDb, type WriteStep } from "@lago-morph/prototype-framework";
import type { Hono } from "hono";
import type { DataResult } from "../../shared/types";
import type { Env } from "../env";
import { consoleObjects, credentialValues } from "../schema";
import { loadAll } from "../store";
import { buildTestData } from "../testdata";

/** Removes every console object and Credential value (simulated groups stay). */
export async function clearAll(db: PortableDb): Promise<void> {
  await atomic(db, [(w) => w.delete(credentialValues), (w) => w.delete(consoleObjects)]);
}

/** Replaces the database's console objects with the themed test data set. */
export async function loadTestData(db: PortableDb): Promise<number> {
  const data = buildTestData();
  const t = now();
  const steps: WriteStep[] = [(w) => w.delete(credentialValues), (w) => w.delete(consoleObjects)];
  data.objects.forEach((o, i) => {
    steps.push((w) => w.insert(consoleObjects).values({ id: o.id, kind: o.kind, name: o.name, body: JSON.stringify(o.spec), createdAt: t + i, updatedAt: t + i }));
  });
  for (const [credentialId, value] of data.values) {
    steps.push((w) => w.insert(credentialValues).values({ id: newId(), credentialId, value, updatedAt: t }));
  }
  await atomic(db, steps);
  return data.objects.length;
}

/** The two prototype buttons: clear the database, load the test data. Any signed-in person may use them. */
export function dataRoutes(api: Hono<Env>): void {
  api.post("/data/clear", requireUser(), async (c) => {
    await clearAll(c.var.sql);
    c.var.log.write("data", "info", "database cleared");
    const body: DataResult = { objects: 0 };
    return c.json(body);
  });

  api.post("/data/load-test", requireUser(), async (c) => {
    await loadTestData(c.var.sql);
    c.var.log.write("data", "info", "test data loaded");
    const body: DataResult = { objects: (await loadAll(c.var.sql)).length };
    return c.json(body);
  });
}
