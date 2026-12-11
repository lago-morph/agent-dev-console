import { defineTable, text, id, timestamp } from "@lago-morph/prototype-framework";

/** One console object per row: kind + name is unique; the object body is JSON text. */
export const consoleObjects = defineTable(
  "console_objects",
  {
    id: id(),
    kind: text(),
    name: text(),
    body: text(),
    createdAt: timestamp(),
    updatedAt: timestamp(),
  },
  { indexes: [["kind", "name"]], uniques: [["kind", "name"]] },
);

/** The simulated group (admin or user) chosen by each signed-in person. */
export const simulatedGroups = defineTable("simulated_groups", {
  id: id(),
  userId: text().unique(),
  groupName: text(),
  updatedAt: timestamp(),
});

/** Simulated Credential values (not real secrets), kept apart from the object spec. */
export const credentialValues = defineTable("credential_values", {
  id: id(),
  credentialId: text().unique(),
  value: text(),
  updatedAt: timestamp(),
});
