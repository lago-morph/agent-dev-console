// Form model of the Connection form (the rule id is kept here only, FR-206).
import type { Schemas } from '../api/client.ts'
import type { CredentialSlotValue } from '../components/CredentialSlot.tsx'

export type Method = Schemas['HttpMethod']
export type Location = NonNullable<Schemas['CredentialBinding']['in']>
/**
 * Helper text by the Description field (owner decision docs/00 §27 item 2): the
 * prompt renderer (pkg/prompt connections.tmpl) puts the description into the
 * agent's system prompt as "- <name>: <description>" with the base URLs and
 * allowed calls; further lines stay indented inside that entry.
 */
export const DESCRIPTION_HELP =
  "Also instructions for agents: this text is put into the agent's system prompt with the connection (base URL, allowed calls) when a session starts — say how to use this API (endpoints, headers, paging). Several lines are fine. Do not put credentials here."

export const HTTP_METHODS: readonly Method[] = ['GET', 'HEAD', 'POST', 'PUT', 'PATCH', 'DELETE', 'OPTIONS', 'CONNECT', 'TRACE']

export interface RuleDraft {
  /** React key of the rule row (not sent). */
  readonly key: string
  /** Hidden rule id (FR-206): the stored one, or a fresh one for a new row; never shown. */
  readonly id: string | undefined
  readonly path: string
  readonly methods: readonly Method[]
}

export interface OriginDraft {
  /** React key of the origin row (not sent). */
  readonly key: string
  readonly name: string
  readonly origin: string | undefined
  readonly rules: readonly RuleDraft[]
}

export interface State {
  readonly origins: readonly OriginDraft[]
  readonly useCredential: boolean
  readonly credential: CredentialSlotValue
  readonly adminRelate: boolean
  /** Where the credential is sent (docs/09 A-56). */
  readonly location: Location
  /** Header or query-parameter name. */
  readonly headerName: string
  /** Header format; a query parameter is always sent as {{value}}. */
  readonly format: string
}

export const newId = (): string => crypto.randomUUID()
export const newRule = (): RuleDraft => ({ key: newId(), id: newId(), path: '/', methods: ['GET'] })
export const newOrigin = (): OriginDraft => ({ key: newId(), name: '', origin: undefined, rules: [] })

