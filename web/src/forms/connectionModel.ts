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

/** One origin's credential (docs/00 §31: a credential per origin, sent only to that origin). */
export interface CredentialDraft {
  /** "Inject a credential" (true) or "No credential" (false). */
  readonly use: boolean
  readonly credential: CredentialSlotValue
  readonly adminRelate: boolean
  /** Where the credential is sent (docs/09 A-56). */
  readonly location: Location
  /** Header or query-parameter name. */
  readonly headerName: string
  /** Header format; a query parameter is always sent as {{value}}. */
  readonly format: string
  /** The console Credential attached when the form was loaded (stays selectable with adminConnect). */
  readonly original: string | undefined
  /** The stored origin names a Kubernetes Secret: only an admin changes or removes it (00 §33). */
  readonly storedSecret: boolean
}

export interface OriginDraft {
  /** React key of the origin row (not sent). */
  readonly key: string
  /**
   * The origin's name in the stored object (undefined for a new origin): the
   * association role `credential.connection[<name>]` of its credential uses it.
   */
  readonly storedName: string | undefined
  readonly name: string
  readonly origin: string | undefined
  readonly rules: readonly RuleDraft[]
  readonly credential: CredentialDraft
}

export interface State {
  readonly origins: readonly OriginDraft[]
}

export const DEFAULT_FORMAT = 'Bearer {{value}}'

export const newId = (): string => crypto.randomUUID()
export const newRule = (): RuleDraft => ({ key: newId(), id: newId(), path: '/', methods: ['GET'] })

/** The draft of a stored binding (absent = "No credential"). */
export function credentialDraft(b: Schemas['CredentialBinding'] | undefined): CredentialDraft {
  return {
    use: b !== undefined,
    credential: { credentialRef: b?.credentialRef, secretRef: b?.secretRef },
    adminRelate: b?.adminRelate === true,
    location: b?.in ?? 'header',
    headerName: b?.name ?? 'Authorization',
    format: b?.in === 'query' ? DEFAULT_FORMAT : (b?.format ?? DEFAULT_FORMAT),
    original: b?.credentialRef?.name,
    storedSecret: b?.secretRef !== undefined,
  }
}

export const newOrigin = (): OriginDraft => ({
  key: newId(),
  storedName: undefined,
  name: '',
  origin: undefined,
  rules: [],
  credential: credentialDraft(undefined),
})

/** The binding sent for one origin, or undefined for "No credential". */
export function credentialBinding(c: CredentialDraft): Schemas['CredentialBinding'] | undefined {
  if (!c.use) return undefined
  return {
    ...(c.credential.credentialRef !== undefined ? { credentialRef: c.credential.credentialRef } : {}),
    ...(c.credential.secretRef !== undefined ? { secretRef: c.credential.secretRef } : {}),
    in: c.location,
    name: c.headerName,
    format: c.location === 'query' ? '{{value}}' : c.format,
    ...(c.adminRelate ? { adminRelate: true } : {}),
  }
}

/** Association role of an origin's credential (AllowedActions.protectedAssociations, Violation.association). */
export const originCredentialRole = (originName: string): string => `credential.connection[${originName}]`
