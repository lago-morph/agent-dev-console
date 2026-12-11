import { api } from "@lago-morph/prototype-framework/client";
import { KINDS, type ConsoleObject, type Group, type Kind, type ObjectOf } from "../shared/model";
import type { ObjectList, SimState } from "../shared/types";

/** Everything the page shows: the simulated group and all console objects (small data set). */
export interface AppState {
  readonly group: Group;
  readonly objects: readonly ConsoleObject[];
}

export async function loadState(): Promise<AppState> {
  const [state, list] = await Promise.all([api<SimState>("/state"), api<ObjectList>("/objects")]);
  return { group: state.group, objects: list.objects };
}

export const KIND_LABELS: Readonly<Record<Kind, string>> = {
  Worker: "Workers",
  Prompt: "Prompts",
  Model: "Models",
  Connection: "Connections",
  Endpoint: "Endpoints",
  GitRepository: "GitRepositories",
  Credential: "Credentials",
};

/** Nav order (UI-1). */
export const NAV_KINDS: readonly Kind[] = ["Worker", "Prompt", "Model", "Connection", "Endpoint", "GitRepository", "Credential"];

export function isKind(v: string): v is Kind {
  return KINDS.some((k) => k === v);
}

export function ofKind<K extends Kind>(all: readonly ConsoleObject[], kind: K): ObjectOf<K>[] {
  return all.filter((o): o is ObjectOf<K> => o.kind === kind);
}

export function findById(all: readonly ConsoleObject[], id: string): ConsoleObject | undefined {
  return all.find((o) => o.id === id);
}

export function nameOf(all: readonly ConsoleObject[], id: string): string {
  return findById(all, id)?.name ?? `(missing ${id})`;
}

export type Route = { readonly kind: Kind; readonly id: string | null; readonly isNew: boolean };

/** Hash routes: #/Kind, #/Kind/new, #/Kind/<id>. Anything else shows the Workers list. */
export function parseRoute(hash: string): Route {
  const parts = hash.replace(/^#\/?/, "").split("/").filter((p) => p !== "").map(decodeURIComponent);
  const kind = parts[0] !== undefined && isKind(parts[0]) ? parts[0] : "Worker";
  const second = parts[1];
  if (second === undefined) return { kind, id: null, isNew: false };
  if (second === "new") return { kind, id: null, isNew: true };
  return { kind, id: second, isNew: false };
}

export const hrefList = (kind: Kind): string => `#/${kind}`;
export const hrefObject = (kind: Kind, id: string): string => `#/${kind}/${encodeURIComponent(id)}`;
export const hrefNew = (kind: Kind): string => `#/${kind}/new`;
