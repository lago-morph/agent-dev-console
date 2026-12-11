import type { AppEnv } from "@lago-morph/prototype-framework";

/** No configuration keys and no secrets: everything lives in the database. */
export const config = {};
export const secrets = [] as const;

export type Env = AppEnv<typeof config, (typeof secrets)[number]>;
