// Mock console API for unit tests (MSW). Bodies are typed with the generated
// OpenAPI types, so a fixture that no longer matches api/openapi.yaml fails tsc.
import { http, HttpResponse } from 'msw'
import { setupServer } from 'msw/node'
import type { Schemas } from '../api/client.ts'

export const BASE = 'http://console.test'
export const api = (path: string): string => `${BASE}${path}`

export const server = setupServer()

export const COMMIT = 'c0ffee0000000000000000000000000000000000'

export function ok<T extends object>(body: T, status = 200): Response {
  return HttpResponse.json(body, { status, headers: { 'X-ADC-Commit': COMMIT } })
}

export function problem(status: number, code: Schemas['Problem']['code'], extra: Partial<Schemas['Problem']> = {}) {
  const body: Schemas['Problem'] = { type: 'about:blank', title: code, status, code, traceId: 't-1', ...extra }
  return HttpResponse.json(body, { status, headers: { 'Content-Type': 'application/problem+json' } })
}

export const alice: Schemas['Me'] = { subject: 'alice', issuer: 'https://idp.test', displayName: 'Alice', role: 'admin', actingAsUser: false }
export const bob: Schemas['Me'] = { subject: 'bob', issuer: 'https://idp.test', role: 'user', actingAsUser: false }

const flags = (adminEdit: boolean, adminConnect = false): Schemas['Flags'] => ({ adminEdit, adminConnect })
const kindDefault = (adminEdit: boolean): Schemas['KindDefault'] => ({
  permissions: flags(adminEdit),
  adminOnlyCreate: adminEdit,
})

/** E2 with the shipped per-kind defaults (Worker and Prompt open to users). */
export function config(overrides: Partial<Schemas['Config']> = {}): Schemas['Config'] {
  return {
    limits: { promptBytes: 65536 },
    consoleUrl: 'https://console.test',
    inbound: { internal: { baseUrl: 'https://agents.internal.test', ingress: true, dns: true } },
    harness: 'kagent',
    capabilities: { providers: ['anthropic'], requestForms: { async: 'SendMessage', sync: 'SendMessage', 'sync-streaming': 'SendStreamingMessage' } },
    reservedEndpointNames: [],
    kindDefaults: {
      worker: kindDefault(false),
      prompt: kindDefault(false),
      model: kindDefault(true),
      connection: kindDefault(true),
      gitrepository: kindDefault(true),
      credential: kindDefault(true),
      endpoint: { ...kindDefault(true), other: { internal: true, external: false } },
    },
    gitCloneRoot: '/data/adc/repos',
    ...overrides,
  }
}

export const allowAll: Schemas['AllowedActions'] = {
  update: true,
  delete: true,
  changeFlags: true,
  changeContainedLists: true,
  protectedAssociations: [],
  editRelateFlags: true,
  denialHints: [],
}

export function metadata(name: string, description?: string): Schemas['Metadata'] {
  return { name, description, commit: COMMIT, schemaVersion: 'v1alpha1' }
}

/** Handlers for a signed-in session as `me` with the given configuration. */
export function signedIn(me: Schemas['Me'], cfg: Schemas['Config'] = config()) {
  return [http.get(api('/api/v1/me'), () => ok(me)), http.get(api('/api/v1/config'), () => ok(cfg))]
}

/** Empty lists for every kind. */
export const emptyLists = [
  'workers',
  'prompts',
  'models',
  'connections',
  'endpoints',
  'gitrepositories',
  'credentials',
].map((seg) => http.get(api(`/api/v1/${seg}`), () => ok({ items: [], commit: COMMIT })))
