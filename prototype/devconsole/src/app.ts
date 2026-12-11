import { defineApp } from "@lago-morph/prototype-framework";
import { config, secrets } from "./server/env";
import { dataRoutes } from "./server/routes/data";
import { objectRoutes } from "./server/routes/objects";
import { sessionRoutes } from "./server/routes/session";
import { consoleObjects, credentialValues, simulatedGroups } from "./server/schema";

export const app = defineApp({
  name: "devconsole",
  config,
  secrets,
  tables: { consoleObjects, simulatedGroups, credentialValues },
  routes: (api) => {
    sessionRoutes(api);
    objectRoutes(api);
    dataRoutes(api);
  },
});

export default app;
