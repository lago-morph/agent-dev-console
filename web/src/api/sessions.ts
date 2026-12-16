// Worker session viewer reads (FR-242, FR-243; api/openapi.yaml
// listWorkerSessions, getWorkerSession).
import { api, call, type Schemas } from './client.ts'

/** The sessions of a Worker, newest first, metadata only (FR-242). */
export async function listWorkerSessions(name: string): Promise<Schemas['WorkerSessionList']> {
  return (await call(api.GET('/api/v1/workers/{name}/sessions', { params: { path: { name } } }))).data
}

/** One session with its read-only transcript (FR-243; editors of the Worker only). */
export async function getWorkerSession(name: string, sessionId: string): Promise<Schemas['WorkerSession']> {
  // The JSON form; the JSONL form (a string) is getWorkerSessionJsonl.
  const pending = api.GET('/api/v1/workers/{name}/sessions/{sessionId}', { params: { path: { name, sessionId } } })
  return (await call(pending)).data as Schemas['WorkerSession']
}

/** The complete session as JSONL (FR-243; editors of the Worker only). */
export async function getWorkerSessionJsonl(name: string, sessionId: string): Promise<Blob> {
  const pending = api.GET('/api/v1/workers/{name}/sessions/{sessionId}', {
    params: { path: { name, sessionId }, query: { format: 'jsonl' } },
    parseAs: 'blob',
  })
  return (await call<Blob>(pending as Promise<{ data?: Blob; error?: unknown; response: Response }>)).data
}
