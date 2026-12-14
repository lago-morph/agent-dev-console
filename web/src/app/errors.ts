import { ApiError, NetworkError } from '../api/client.ts'

/** Human-readable text of an error thrown by an API call. */
export function errorText(error: unknown): string {
  if (error instanceof ApiError) {
    const p = error.problem
    return p.detail !== undefined && p.detail !== '' ? `${p.title}: ${p.detail}` : p.title
  }
  if (error instanceof NetworkError) return error.message
  return error instanceof Error ? error.message : String(error)
}
