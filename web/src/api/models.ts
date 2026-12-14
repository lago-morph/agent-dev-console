import { api, call, type Schemas } from './client.ts'

/** The configured providers, model ids and field definitions (E45). */
export async function listProviders(): Promise<Schemas['Provider'][]> {
  return (await call(api.GET('/api/v1/models/providers'))).data
}
