import { eq, newId, now, type PortableDb } from "@lago-morph/prototype-framework";
import { groupSchema, type Group } from "../shared/model";
import { simulatedGroups } from "./schema";

/** The simulated group of a signed-in person; admin until they switch. */
export async function getGroup(db: PortableDb, userId: string): Promise<Group> {
  const rows = await db.select({ groupName: simulatedGroups.groupName }).from(simulatedGroups).where(eq(simulatedGroups.userId, userId)).limit(1);
  const parsed = groupSchema.safeParse(rows[0]?.groupName);
  return parsed.success ? parsed.data : "admin";
}

export async function setGroup(db: PortableDb, userId: string, group: Group): Promise<void> {
  await db
    .insert(simulatedGroups)
    .values({ id: newId(), userId, groupName: group, updatedAt: now() })
    .onConflictDoUpdate({ target: simulatedGroups.userId, set: { groupName: group, updatedAt: now() } });
}
