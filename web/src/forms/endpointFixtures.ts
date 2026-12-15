// MSW fixtures of the Endpoint form tests.
import { http, HttpResponse } from 'msw'
import type { Schemas } from '../api/client.ts'
import { allowAll, api, config, metadata, ok, server, signedIn } from '../test/server.ts'

export const credentials: Schemas['CredentialResource'][] = [
  { kind: 'Credential', metadata: metadata('hook-secret'), flags: { adminEdit: true, adminConnect: false }, spec: { type: 'webhook-shared-secret' }, allowedActions: allowAll },
  { kind: 'Credential', metadata: metadata('caller-token'), flags: { adminEdit: true, adminConnect: false }, spec: { type: 'bearer-token' }, allowedActions: allowAll },
]

export function endpoint(spec: Partial<Schemas['EndpointSpec']> = {}): Schemas['EndpointResource'] {
  const s = { type: 'open' as const, internal: true, external: false, ...spec }
  return {
    kind: 'Endpoint',
    metadata: metadata('ci-hooks'),
    flags: { adminEdit: true, adminConnect: false },
    spec: s,
    modes: s.type === 'webhook' ? ['async'] : ['async', 'sync', 'sync-streaming'],
    enabled: s.internal || s.external,
    allowedActions: allowAll,
  }
}

/** E2 with both sides configured. */
export const bothSides = config({
  inbound: {
    internal: { baseUrl: 'https://agents.internal.test', ingress: true, dns: true },
    external: { baseUrl: 'https://agents.example.com', ingress: true, dns: true },
  },
  reservedEndpointNames: ['healthz'],
})

export function serveEndpoint(
  me: Schemas['Me'],
  obj: Schemas['EndpointResource'],
  opts: { cfg?: Schemas['Config']; urls?: Schemas['EndpointUrls']; creds?: Schemas['CredentialResource'][] } = {},
) {
  const bodies: Record<string, unknown>[] = []
  server.use(
    ...signedIn(me, opts.cfg),
    http.get(api('/api/v1/credentials'), () => ok({ items: opts.creds ?? credentials, commit: 'c1' })),
    http.get(api('/api/v1/endpoints'), () => ok({ items: [obj], commit: 'c1' })),
    http.get(api('/api/v1/endpoints/:name'), () => ok(obj)),
    http.get(api('/api/v1/endpoints/:name/referrers'), () => ok({ referrers: [] })),
    http.get(api('/api/v1/endpoints/:name/urls'), () =>
      ok(opts.urls ?? { endpoint: obj.metadata.name, type: obj.spec.type, modes: obj.modes, enabled: obj.enabled, sides: [], subscribers: [] }),
    ),
    http.post(api('/api/v1/endpoints'), async ({ request }) => {
      bodies.push((await request.json()) as Record<string, unknown>)
      return HttpResponse.json(obj, { status: 201 })
    }),
    http.put(api('/api/v1/endpoints/:name'), async ({ request }) => {
      bodies.push((await request.json()) as Record<string, unknown>)
      return ok(obj)
    }),
  )
  return bodies
}
