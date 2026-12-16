// MSW fixtures of the Worker form tests.
import { http, HttpResponse } from 'msw'
import type { Schemas } from '../api/client.ts'
import { allowAll, api, metadata, ok, server, signedIn } from '../test/server.ts'

const open = { adminEdit: false, adminConnect: false }
const adminConnect = { adminEdit: true, adminConnect: true }

export const prompts: Schemas['PromptResource'][] = [
  { kind: 'Prompt', metadata: metadata('p-safety'), flags: open, spec: { text: 'Be safe.' }, allowedActions: allowAll },
  { kind: 'Prompt', metadata: metadata('p-base'), flags: open, spec: { text: 'Base.' }, allowedActions: allowAll },
  { kind: 'Prompt', metadata: metadata('p-locked'), flags: adminConnect, spec: { text: 'Locked.' }, allowedActions: allowAll },
]

const model = (name: string, baseUrl: string, flags = open): Schemas['ModelResource'] => ({
  kind: 'Model',
  metadata: metadata(name),
  flags,
  spec: { provider: 'anthropic', modelId: 'claude-opus-4', baseUrl, secretRef: { name: 's', key: 'k' } },
  allowedActions: allowAll,
})

export const models: Schemas['ModelResource'][] = [
  model('alpha', 'https://api.anthropic.com/v1'),
  model('beta', 'https://llm.internal.test/anthropic'),
  model('stub-locked', 'https://locked.test', adminConnect),
]

export const endpoints: Schemas['EndpointResource'][] = [
  {
    kind: 'Endpoint',
    metadata: metadata('hooks'),
    flags: open,
    spec: { type: 'webhook', secretRef: { name: 's', key: 'k' }, internal: true, external: true },
    modes: ['async'],
    enabled: true,
    allowedActions: allowAll,
  },
  {
    kind: 'Endpoint',
    metadata: metadata('off'),
    flags: open,
    spec: { type: 'open', internal: false, external: false },
    modes: ['async', 'sync', 'sync-streaming'],
    enabled: false,
    allowedActions: allowAll,
  },
]

export const repos: Schemas['GitRepositoryResource'][] = [
  { kind: 'GitRepository', metadata: metadata('app'), flags: open, spec: { url: 'https://bitbucket.org/acme/app' }, allowedActions: allowAll },
  { kind: 'GitRepository', metadata: metadata('docs'), flags: open, spec: { url: 'https://github.com/acme/docs' }, allowedActions: allowAll },
]

export const platform: Schemas['Platform'] = { harness: 'kagent', harnessImage: 'ghcr.io/kagent-dev/kagent/app:0.7.0', template: 'default' }

export function worker(spec: Schemas['WorkerSpec'], actions: Partial<Schemas['AllowedActions']> = {}): Schemas['WorkerResource'] {
  return { kind: 'Worker', metadata: metadata('review'), flags: open, spec, allowedActions: { ...allowAll, ...actions } }
}

export function serveWorker(me: Schemas['Me'], obj: Schemas['WorkerResource'], urls?: Schemas['WorkerEndpoints']) {
  const bodies: Record<string, unknown>[] = []
  const list = <T extends object>(items: T[]) => () => ok({ items, commit: 'c1' })
  server.use(
    ...signedIn(me),
    http.get(api('/api/v1/prompts'), list(prompts)),
    http.get(api('/api/v1/models'), list(models)),
    http.get(api('/api/v1/connections'), list([])),
    http.get(api('/api/v1/gitrepositories'), list(repos)),
    http.get(api('/api/v1/endpoints'), list(endpoints)),
    http.get(api('/api/v1/runtime/platform'), () => ok(platform)),
    http.get(api('/api/v1/workers'), list([obj])),
    http.get(api('/api/v1/workers/:name'), () => ok(obj)),
    http.get(api('/api/v1/workers/:name/referrers'), () => ok({ referrers: [] })),
    http.get(api('/api/v1/workers/:name/endpoints'), () =>
      ok(
        urls ?? {
          worker: obj.metadata.name,
          protocol: 'a2a' as const,
          requestForms: { async: 'SendMessage', sync: 'SendMessage', 'sync-streaming': 'SendStreamingMessage' },
          runtimeAgents: [],
          modelNote: '',
          hints: ['NoModels'],
        },
      ),
    ),
    http.post(api('/api/v1/workers'), async ({ request }) => {
      bodies.push((await request.json()) as Record<string, unknown>)
      return HttpResponse.json(obj, { status: 201 })
    }),
    http.put(api('/api/v1/workers/:name'), async ({ request }) => {
      bodies.push((await request.json()) as Record<string, unknown>)
      return ok(obj)
    }),
  )
  return bodies
}
