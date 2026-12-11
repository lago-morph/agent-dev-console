import { AppError, FrameworkError, atomic, eq, jsonBody, newId, now, requireUser, type PortableDb, type WriteStep } from "@lago-morph/prototype-framework";
import type { Hono } from "hono";
import { kindSchema, writeRequestSchema, type ConsoleObject, type Group, type Kind } from "../../shared/model";
import { canDisplayValue, deleteBlockers, deleteDenials, parseObject, renameClashes, validate, writeDenials, type Candidate, type Denial } from "../../shared/rules";
import type { CredentialValue, ForbiddenBody, InUseBody, InvalidBody, ObjectList, ObjectResult } from "../../shared/types";
import type { Env } from "../env";
import { getGroup } from "../group";
import { consoleObjects, credentialValues } from "../schema";
import { MAX_OBJECTS, loadAll } from "../store";

const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/;

function parseKind(raw: string): Kind {
  const k = kindSchema.safeParse(raw);
  if (!k.success) throw new FrameworkError("HTTP.NOT_FOUND", "unknown kind");
  return k.data;
}

function forbid(denials: readonly Denial[]): never {
  const body: ForbiddenBody = { code: "forbidden", denials };
  throw new AppError(403, body);
}

function invalid(errors: readonly string[]): never {
  const body: InvalidBody = { code: "invalid", errors };
  throw new AppError(422, body);
}

function findObject(all: readonly ConsoleObject[], kind: Kind, id: string): ConsoleObject {
  const o = UUID.test(id) ? all.find((x) => x.id === id && x.kind === kind) : undefined;
  if (o === undefined) throw new FrameworkError("HTTP.NOT_FOUND", `${kind} not found`);
  return o;
}

/** Builds and checks a candidate; throws 422 or 403 as appropriate. */
function buildCandidate(group: Group, kind: Kind, id: string, before: ConsoleObject | null, name: string, rawSpec: unknown, value: string | undefined, all: readonly ConsoleObject[]): Candidate {
  const parsed = parseObject(kind, id, name, rawSpec);
  if (!parsed.ok) invalid(parsed.errors);
  let candidate = parsed.object;
  if (candidate.kind === "Credential") {
    const prev = before !== null && before.kind === "Credential" ? before : null;
    if (prev !== null && candidate.spec.type !== prev.spec.type) invalid(["type: a Credential's type cannot be changed"]);
    if (value === undefined ? prev === null : value === "") invalid([prev === null ? "value: a new Credential needs a value" : "value: must not be empty"]);
    const valueVersion = prev === null ? 1 : (prev.spec.valueVersion ?? 1) + (value === undefined ? 0 : 1);
    candidate = { ...candidate, spec: { ...candidate.spec, valueVersion } };
  }
  const denials = writeDenials(group, before, candidate, all, value !== undefined);
  if (denials.length > 0) forbid(denials);
  const errors = [...validate(candidate, all), ...(before !== null && before.name !== name ? renameClashes(candidate, all) : [])];
  if (errors.length > 0) invalid(errors);
  return candidate;
}

function valueStep(credentialId: string, value: string): WriteStep {
  return (w) =>
    w
      .insert(credentialValues)
      .values({ id: newId(), credentialId, value, updatedAt: now() })
      .onConflictDoUpdate({ target: credentialValues.credentialId, set: { value, updatedAt: now() } });
}

async function readValue(db: PortableDb, credentialId: string): Promise<string | null> {
  const rows = await db.select({ value: credentialValues.value }).from(credentialValues).where(eq(credentialValues.credentialId, credentialId)).limit(1);
  return rows[0]?.value ?? null;
}

/** Console objects: list, create, update, delete, and Credential values, under the simulated group's rights. */
export function objectRoutes(api: Hono<Env>): void {
  api.get("/objects", requireUser(), async (c) => {
    const body: ObjectList = { objects: await loadAll(c.var.sql) };
    return c.json(body);
  });

  api.post("/objects/:kind", requireUser(), jsonBody(writeRequestSchema), async (c) => {
    const kind = parseKind(c.req.param("kind"));
    const req = c.req.valid("json");
    const group = await getGroup(c.var.sql, c.var.user.id);
    const all = await loadAll(c.var.sql);
    if (all.length >= MAX_OBJECTS) throw new FrameworkError("HTTP.CONFLICT", `the prototype holds at most ${MAX_OBJECTS} objects`);
    const id = newId();
    const cand = buildCandidate(group, kind, id, null, req.name, req.spec, req.value, all);
    const t = now();
    const steps: WriteStep[] = [(w) => w.insert(consoleObjects).values({ id, kind, name: cand.name, body: JSON.stringify(cand.spec), createdAt: t, updatedAt: t })];
    if (kind === "Credential" && req.value !== undefined) steps.push(valueStep(id, req.value));
    await atomic(c.var.sql, steps);
    c.var.log.write("objects", "info", `${group} created ${kind} ${cand.name}`);
    const body: ObjectResult = { object: { ...cand, createdAt: t, updatedAt: t } };
    return c.json(body, 201);
  });

  api.put("/objects/:kind/:id", requireUser(), jsonBody(writeRequestSchema), async (c) => {
    const kind = parseKind(c.req.param("kind"));
    const req = c.req.valid("json");
    const group = await getGroup(c.var.sql, c.var.user.id);
    const all = await loadAll(c.var.sql);
    const before = findObject(all, kind, c.req.param("id"));
    const cand = buildCandidate(group, kind, before.id, before, req.name, req.spec, req.value, all);
    const t = now();
    const steps: WriteStep[] = [(w) => w.update(consoleObjects).set({ name: cand.name, body: JSON.stringify(cand.spec), updatedAt: t }).where(eq(consoleObjects.id, before.id))];
    if (kind === "Credential" && req.value !== undefined) steps.push(valueStep(before.id, req.value));
    await atomic(c.var.sql, steps);
    c.var.log.write("objects", "info", `${group} updated ${kind} ${cand.name}`);
    const body: ObjectResult = { object: { ...cand, createdAt: before.createdAt, updatedAt: t } };
    return c.json(body);
  });

  api.delete("/objects/:kind/:id", requireUser(), async (c) => {
    const kind = parseKind(c.req.param("kind"));
    const group = await getGroup(c.var.sql, c.var.user.id);
    const all = await loadAll(c.var.sql);
    const target = findObject(all, kind, c.req.param("id"));
    const denials = deleteDenials(group, target);
    if (denials.length > 0) forbid(denials);
    const { contains, referrers } = deleteBlockers(target, all);
    if (contains.length > 0 || referrers.length > 0) {
      const body: InUseBody = { code: "inUse", contains, referrers };
      throw new AppError(409, body);
    }
    await atomic(c.var.sql, [(w) => w.delete(credentialValues).where(eq(credentialValues.credentialId, target.id)), (w) => w.delete(consoleObjects).where(eq(consoleObjects.id, target.id))]);
    c.var.log.write("objects", "info", `${group} deleted ${kind} ${target.name}`);
    return c.body(null, 204);
  });

  api.get("/credentials/:id/value", requireUser(), async (c) => {
    const group = await getGroup(c.var.sql, c.var.user.id);
    const all = await loadAll(c.var.sql);
    const cred = findObject(all, "Credential", c.req.param("id"));
    if (!canDisplayValue(group, cred)) forbid([{ reason: "credentialValue", message: `Only an admin can display the value of Credential '${cred.name}'.` }]);
    const body: CredentialValue = { value: await readValue(c.var.sql, cred.id) };
    return c.json(body);
  });
}
