// Computed reads for Endpoint URLs and the platform harness (E37, E38, E44).
import { api, call, type Schemas } from './client.ts'

/** Endpoint URLs of a Worker per Runtime Agent and subscribed Endpoint (E37). */
export async function getWorkerEndpoints(name: string): Promise<Schemas['WorkerEndpoints']> {
  return (await call(api.GET('/api/v1/workers/{name}/endpoints', { params: { path: { name } } }))).data
}

/** Endpoint URLs of an Endpoint per subscribed Runtime Agent and enabled side (E44). */
export async function getEndpointUrls(name: string): Promise<Schemas['EndpointUrls']> {
  return (await call(api.GET('/api/v1/endpoints/{name}/urls', { params: { path: { name } } }))).data
}

/** The platform harness, read-only (E38, FR-077). */
export async function getPlatform(): Promise<Schemas['Platform']> {
  return (await call(api.GET('/api/v1/runtime/platform'))).data
}
