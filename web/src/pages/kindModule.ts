// What a kind's form plugs into the object page frame (ObjectPage).
import type { ComponentType } from 'react'
import type { Config, Schemas } from '../api/client.ts'
import type { AnyResource, Kind, ResourceMap } from '../api/kinds.ts'
import type { SpecMap } from '../api/objects.ts'
import type { Session } from '../app/session.ts'

/** Lists of other kinds a form needs (pickers, credential slots). */
export type Lists = Partial<{ [K in Kind]: ResourceMap[K][] }>

export interface FormContext<K extends Kind> {
  readonly session: Session
  readonly isAdmin: boolean
  /** A create form (no stored object yet). */
  readonly creating: boolean
  /** The principal may change the object (create, or AllowedActions.update). */
  readonly editable: boolean
  /** The principal may set and clear Admin relate (AllowedActions.editRelateFlags; admins on create). */
  readonly canEditRelate: boolean
  /** The stored object, null on create. */
  readonly resource: ResourceMap[K] | null
  /** The name currently typed in the form. */
  readonly name: string
  readonly lists: Lists
  /** What loadExtra returned (undefined without it). */
  readonly extra: unknown
  /** The error of the last save or delete (null when none): forms may show parts of it at the field. */
  readonly error: unknown
}

export interface KindFormProps<K extends Kind, S> {
  readonly state: S
  readonly setState: (next: S) => void
  readonly ctx: FormContext<K>
}

export interface KindModule<K extends Kind, S> {
  readonly kind: K
  /** Lists of other kinds the form needs. */
  readonly needs?: readonly Kind[]
  /** Other data the form needs (e.g. the model catalog, E45); passed to init and the form as `extra`. */
  loadExtra?(): Promise<unknown>
  /** Form state from the stored object, or the create defaults. */
  init(resource: ResourceMap[K] | null, config: Config, extra: unknown): S
  /** Helper text under the frame's Description field (e.g. where the text is used). */
  readonly descriptionHelp?: string
  /** The kind-specific spec; the frame adds `description`. */
  toSpec(state: S): Omit<SpecMap[K], 'description' | 'permissions'>
  /** Console objects the spec holds a relationship to (UI-40). */
  contains(spec: SpecMap[K]): Schemas['ObjRef'][]
  /** Fields of the create request besides metadata, flags and spec (Credential value). */
  createExtras?(state: S): Record<string, unknown>
  /**
   * A change saved outside the spec on an edit (Credential value, E13): run
   * after the replace, before the flags; returns the new commit, or null when
   * there was nothing to save.
   */
  saveExtra?(state: S, name: string, baseCommit: string): Promise<string | null>
  /** A confirmation to ask before saving, or null (e.g. UC-8). */
  confirmSave?(state: S): string | null
  readonly Form: ComponentType<KindFormProps<K, S>>
  /** Read-only sections below the form of a stored object. */
  readonly Derived?: ComponentType<{ resource: ResourceMap[K]; ctx: FormContext<K> }>
}

// The registry holds modules of different kinds and state types.
// oxlint-disable-next-line typescript/no-explicit-any
export type AnyKindModule = KindModule<any, any>

export type { AnyResource }
