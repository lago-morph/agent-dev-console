// Kind forms plugged into the object page (one bead per kind adds its module).
import type { Kind } from '../api/kinds.ts'
import type { AnyKindModule } from './kindModule.ts'

export const KIND_MODULES: Partial<Record<Kind, AnyKindModule>> = {}
