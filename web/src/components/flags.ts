import type { Config, Schemas } from '../api/client.ts'
import { defaultsKey, type Kind } from '../api/kinds.ts'

/** Flags a new object starts with: the configured kind default (FR-145, E2 kindDefaults). */
export function defaultFlags(kind: Kind, config: Config): Schemas['Flags'] {
  return { ...config.kindDefaults[defaultsKey(kind)].permissions }
}

/** A user may not add an adminConnect object to a container (FR-015, UI-5). */
export function mayConnect(isAdmin: boolean, flags: Schemas['Flags']): boolean {
  return isAdmin || !flags.adminConnect
}
