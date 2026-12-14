// Per-object calls (E4–E9, E11) for every kind. The seven kinds share one
// path shape (/api/v1/<plural>/{name}); the Worker paths stand in for the
// type of the call and the caller's kind decides the body and result types.
import { api, call, type Ok, type Schemas } from './client.ts'
import type { Kind, ResourceMap } from './kinds.ts'

export interface SpecMap {
  Worker: Schemas['WorkerSpec']
  Prompt: Schemas['PromptSpec']
  Model: Schemas['ModelSpec']
  Connection: Schemas['ConnectionSpec']
  Endpoint: Schemas['EndpointSpec']
  GitRepository: Schemas['GitRepositorySpec']
  Credential: Schemas['CredentialSpec']
}

export const KIND_PATH: Readonly<Record<Kind, string>> = {
  Worker: 'workers',
  Prompt: 'prompts',
  Model: 'models',
  Connection: 'connections',
  Endpoint: 'endpoints',
  GitRepository: 'gitrepositories',
  Credential: 'credentials',
}

/** A write request (WorkerWriteRequest etc.; CredentialCreateRequest adds `value`). */
export interface WriteRequest<K extends Kind> {
  readonly metadata: Schemas['WriteMetadata']
  readonly flags?: Schemas['Flags']
  readonly spec: SpecMap[K]
  readonly [extra: string]: unknown
}

// The Worker paths type the calls; the real path is built per kind.
const ONE = '/api/v1/workers/{name}' as const
const LIST = '/api/v1/workers' as const
const REFERRERS = '/api/v1/workers/{name}/referrers' as const
const FLAGS = '/api/v1/workers/{name}/flags' as const

function path(kind: Kind, suffix = ''): string {
  return `/api/v1/${KIND_PATH[kind]}${suffix}`
}

// openapi-fetch fills {name} from params.path; each call below passes the
// kind's real path template instead of the Worker one.
type P = typeof ONE

export async function getObject<K extends Kind>(kind: K, name: string): Promise<Ok<ResourceMap[K]>> {
  return (await call(api.GET(path(kind, '/{name}') as P, { params: { path: { name } } }))) as Ok<ResourceMap[K]>
}

export async function createObject<K extends Kind>(
  kind: K,
  body: WriteRequest<K>,
  baseCommit: string,
): Promise<Ok<ResourceMap[K]>> {
  return (await call(
    api.POST(path(kind) as typeof LIST, {
      params: { header: { 'X-ADC-Base-Commit': baseCommit } },
      body: body as unknown as Schemas['WorkerWriteRequest'],
    }),
  )) as Ok<ResourceMap[K]>
}

export async function updateObject<K extends Kind>(
  kind: K,
  name: string,
  body: WriteRequest<K>,
  baseCommit: string,
): Promise<Ok<ResourceMap[K]>> {
  return (await call(
    api.PUT(path(kind, '/{name}') as P, {
      params: { path: { name }, header: { 'X-ADC-Base-Commit': baseCommit } },
      body: body as unknown as Schemas['WorkerWriteRequest'],
    }),
  )) as Ok<ResourceMap[K]>
}

/** Deletes the object (E8: 200 + X-ADC-Commit). */
export async function deleteObject(kind: Kind, name: string, baseCommit: string): Promise<Ok<unknown>> {
  return call(
    api.DELETE(path(kind, '/{name}') as P, {
      params: { path: { name }, header: { 'X-ADC-Base-Commit': baseCommit } },
    }),
  )
}

/** Containing objects that reference the object (E9). */
export async function getReferrers(kind: Kind, name: string): Promise<Schemas['ObjRef'][]> {
  const { data } = await call(
    api.GET(path(kind, '/{name}/referrers') as typeof REFERRERS, { params: { path: { name } } }),
  )
  return data.referrers
}

/** Changes the permission flags (E11). */
export async function setFlags(
  kind: Kind,
  name: string,
  flags: Schemas['Flags'],
  baseCommit: string,
): Promise<Ok<unknown>> {
  return call(
    api.PUT(path(kind, '/{name}/flags') as typeof FLAGS, {
      params: { path: { name }, header: { 'X-ADC-Base-Commit': baseCommit } },
      body: flags,
    }),
  )
}
