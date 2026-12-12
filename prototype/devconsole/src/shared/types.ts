import type { ConsoleObject, Group } from "./model";

/** GET /api/state: the simulated group of the signed-in person. */
export interface SimState {
  readonly group: Group;
}

/** GET /api/objects: every console object (small prototype data set). */
export interface ObjectList {
  readonly objects: readonly ConsoleObject[];
}

/** POST/PUT /api/objects/...: the stored object. */
export interface ObjectResult {
  readonly object: ConsoleObject;
}

/** GET /api/credentials/:id/value */
export interface CredentialValue {
  readonly value: string | null;
}

/** POST /api/data/clear and /api/data/load-test */
export interface DataResult {
  readonly objects: number;
}

/**
 * Error bodies (AppError) the API sends besides the framework's own:
 * 422 { code: "invalid", errors: string[] }
 * 403 { code: "forbidden", denials: { reason, message }[] }
 * 409 { code: "inUse", contains: string[], referrers: string[] } (an object with any relationship cannot be deleted)
 */
export interface InvalidBody {
  readonly code: "invalid";
  readonly errors: readonly string[];
}
export interface ForbiddenBody {
  readonly code: "forbidden";
  readonly denials: readonly { readonly reason: string; readonly message: string }[];
}
export interface InUseBody {
  readonly code: "inUse";
  /** Objects this object holds a relationship to, e.g. "Model 'alpha'". */
  readonly contains: readonly string[];
  /** Objects that hold a relationship to this object. */
  readonly referrers: readonly string[];
}
