// The seven console kinds (docs/05 §3), their labels and list calls.
import { api, call, type Ok, type Schemas } from './client.ts'

export type Kind = Schemas['Kind']

/** Navigation order (UI-1). */
export const NAV_KINDS: readonly Kind[] = [
  'Worker',
  'Prompt',
  'Model',
  'Connection',
  'Endpoint',
  'GitRepository',
  'Credential',
]

export const KIND_LABELS: Readonly<Record<Kind, string>> = {
  Worker: 'Workers',
  Prompt: 'Prompts',
  Model: 'Models',
  Connection: 'Connections',
  Endpoint: 'Endpoints',
  GitRepository: 'GitRepositories',
  Credential: 'Credentials',
}

/** Key of the kind in Config.kindDefaults (lowercase kind). */
export type KindDefaultsKey = keyof Schemas['KindDefaults']

export function defaultsKey(kind: Kind): KindDefaultsKey {
  return kind.toLowerCase() as KindDefaultsKey
}

export function isKind(v: string): v is Kind {
  return (NAV_KINDS as readonly string[]).includes(v)
}

export interface ResourceMap {
  Worker: Schemas['WorkerResource']
  Prompt: Schemas['PromptResource']
  Model: Schemas['ModelResource']
  Connection: Schemas['ConnectionResource']
  Endpoint: Schemas['EndpointResource']
  GitRepository: Schemas['GitRepositoryResource']
  Credential: Schemas['CredentialResource']
}

export type AnyResource = ResourceMap[Kind]

export interface ListResult<K extends Kind> {
  readonly items: ResourceMap[K][]
  readonly commit: string
}

async function list(kind: Kind): Promise<Ok<{ items: AnyResource[]; commit: string }>> {
  switch (kind) {
    case 'Worker':
      return call(api.GET('/api/v1/workers'))
    case 'Prompt':
      return call(api.GET('/api/v1/prompts'))
    case 'Model':
      return call(api.GET('/api/v1/models'))
    case 'Connection':
      return call(api.GET('/api/v1/connections'))
    case 'Endpoint':
      return call(api.GET('/api/v1/endpoints'))
    case 'GitRepository':
      return call(api.GET('/api/v1/gitrepositories'))
    case 'Credential':
      return call(api.GET('/api/v1/credentials'))
  }
}

/** Lists the objects of a kind (E3 per kind). */
export async function listObjects<K extends Kind>(kind: K): Promise<ListResult<K>> {
  const { data } = await list(kind)
  return { items: data.items as ResourceMap[K][], commit: data.commit }
}

/** Whether the principal may create objects of the kind (UI-2, FR-012, E2 kindDefaults). */
export function canCreate(kind: Kind, role: Schemas['Me']['role'], config: Schemas['Config']): boolean {
  return role === 'admin' || !config.kindDefaults[defaultsKey(kind)].adminOnlyCreate
}
