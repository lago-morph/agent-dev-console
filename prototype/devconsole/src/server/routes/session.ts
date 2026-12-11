import { jsonBody, requireUser, z } from "@lago-morph/prototype-framework";
import type { Hono } from "hono";
import { GROUPS } from "../../shared/model";
import type { SimState } from "../../shared/types";
import type { Env } from "../env";
import { getGroup, setGroup } from "../group";

/** The simulated group (admin or user) of the signed-in person. */
export function sessionRoutes(api: Hono<Env>): void {
  api.get("/state", requireUser(), async (c) => {
    const body: SimState = { group: await getGroup(c.var.sql, c.var.user.id) };
    return c.json(body);
  });

  api.put("/state", requireUser(), jsonBody(z.object({ group: z.enum(GROUPS) })), async (c) => {
    const { group } = c.req.valid("json");
    await setGroup(c.var.sql, c.var.user.id, group);
    const body: SimState = { group };
    return c.json(body);
  });
}
