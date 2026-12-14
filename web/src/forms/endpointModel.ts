// Form model and fixed texts of the Endpoint form.
import type { Config, Schemas } from '../api/client.ts'
import type { CredentialSlotValue } from '../components/CredentialSlot.tsx'

export type EndpointType = Schemas['EndpointType']
export type Side = Schemas['Side']

export const ENDPOINT_TYPES: readonly EndpointType[] = ['open', 'webhook', 'bearer-token']

/** Modes each type serves (FR-186). */
export const ENDPOINT_MODES: Readonly<Record<EndpointType, readonly Schemas['Mode'][]>> = {
  open: ['async', 'sync', 'sync-streaming'],
  webhook: ['async'],
  'bearer-token': ['async', 'sync', 'sync-streaming'],
}

/** Credential type an Endpoint type accepts (DM-INV-34). */
export const ENDPOINT_CREDENTIAL_TYPE: Readonly<Record<Exclude<EndpointType, 'open'>, Schemas['CredentialType']>> = {
  webhook: 'webhook-shared-secret',
  'bearer-token': 'bearer-token',
}

/** FR-226, 00 §20.18. */
export const PREAMBLE_HELP = 'Text placed before the webhook payload in the message the agent receives.'
export const OPEN_EXTERNAL_WARNING =
  'Warning: anyone on the internet can call subscribed agents (open Endpoint with External enabled).'
export const DISABLED_TEXT = 'Neither side is enabled: subscriptions are kept but no URL is served.'
export const sideUnconfigured = (side: Side) => `No ${side} base URL is configured for this installation.`

export interface State {
  readonly type: EndpointType
  readonly credential: CredentialSlotValue
  readonly adminRelate: boolean
  readonly internal: boolean
  readonly external: boolean
  readonly externalConfigUrl: string | undefined
  /** Comma-separated header names as typed. */
  readonly includeHeaders: string
  readonly preamble: string
}

/** Create-time side defaults (Helm `defaults.endpoint.internal` / `.external`, E2); an unconfigured side starts off. */
export function defaultSides(config: Config): { internal: boolean; external: boolean } {
  const other = config.kindDefaults.endpoint.other as { internal?: boolean; external?: boolean } | undefined
  return {
    internal: other?.internal === true && config.inbound.internal !== undefined,
    external: other?.external === true && config.inbound.external !== undefined,
  }
}
