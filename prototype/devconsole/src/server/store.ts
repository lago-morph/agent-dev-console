import { asc, type PortableDb } from "@lago-morph/prototype-framework";
import { kindSchema, type ConsoleObject } from "../shared/model";
import { parseObject } from "../shared/rules";
import { consoleObjects } from "./schema";

/** Upper bound on stored objects; the prototype data set is small. */
export const MAX_OBJECTS = 500;

/** Reads every console object, oldest first. Rows that no longer parse are skipped. */
export async function loadAll(db: PortableDb): Promise<ConsoleObject[]> {
  const rows = await db
    .select({ id: consoleObjects.id, kind: consoleObjects.kind, name: consoleObjects.name, body: consoleObjects.body, createdAt: consoleObjects.createdAt, updatedAt: consoleObjects.updatedAt })
    .from(consoleObjects)
    .orderBy(asc(consoleObjects.createdAt), asc(consoleObjects.id))
    .limit(MAX_OBJECTS);
  const out: ConsoleObject[] = [];
  for (const row of rows) {
    const kind = kindSchema.safeParse(row.kind);
    if (!kind.success) continue;
    let raw: unknown;
    try {
      raw = JSON.parse(row.body);
    } catch {
      continue;
    }
    const parsed = parseObject(kind.data, row.id, row.name, raw);
    if (!parsed.ok) continue;
    out.push({ ...parsed.object, createdAt: row.createdAt, updatedAt: row.updatedAt });
  }
  return out;
}

export async function findById(db: PortableDb, id: string): Promise<ConsoleObject | null> {
  const all = await loadAll(db);
  return all.find((o) => o.id === id) ?? null;
}

