// Typed client of the console API (api/openapi.yaml, docs/04 §4.3) over the
// generated types in schema.gen.ts. Paths are relative to the page, which is
// served under <externalPath>/ (04 §3.1 "Deployment unit").
import createClient from 'openapi-fetch'
import type { components, paths } from './schema.gen.ts'
import { ACT_AS_HEADER, actingAsUser } from '../app/actAs.ts'
import { reportReachable, reportUnreachable } from '../app/apiStatus.ts'

export type Schemas = components['schemas']
export type Problem = Schemas['Problem']
export type Me = Schemas['Me']
export type Config = Schemas['Config']

/** The API answered with an error; `problem` is its Problem body (04 §4.3.3). */
export class ApiError extends Error {
  readonly status: number
  readonly problem: Problem

  constructor(status: number, problem: Problem) {
    super(problem.detail ?? problem.title)
    this.name = 'ApiError'
    this.status = status
    this.problem = problem
  }

  get code(): Problem['code'] {
    return this.problem.code
  }
}

/** The API could not be reached at all (no HTTP response). */
export class NetworkError extends Error {
  constructor(cause: unknown) {
    super('The console API is unreachable.', { cause })
    this.name = 'NetworkError'
  }
}

/** Base URL of the console: the directory the SPA is served from, without a trailing slash. */
export function consoleBaseUrl(): string {
  const u = new URL('.', window.location.href)
  return u.href.replace(/\/$/, '')
}

export const api = createClient<paths>({
  baseUrl: consoleBaseUrl(),
  // Looked up per call so test mocks installed after import are used. An
  // admin acting as user sends X-ADC-Act-As on every call (UI-55).
  fetch: (request) => {
    if (actingAsUser()) request.headers.set(ACT_AS_HEADER, 'user')
    return globalThis.fetch(request)
  },
  credentials: 'same-origin',
})

function isProblem(v: unknown): v is Problem {
  return typeof v === 'object' && v !== null && 'code' in v && 'status' in v
}

/** Statuses that mean the API (or a system behind it) is unavailable. */
const UNAVAILABLE = new Set([502, 503, 504])

/** Result of a successful call: the body and the `X-ADC-Commit` header, if any. */
export interface Ok<T> {
  readonly data: T
  readonly commit: string | null
}

/**
 * Awaits an openapi-fetch call and returns its data, or throws ApiError /
 * NetworkError. Reports reachability to the global banner (04 §3.1 failure modes).
 */
export async function call<T>(
  pending: Promise<{ data?: T; error?: unknown; response: Response }>,
): Promise<Ok<T>> {
  let result: { data?: T; error?: unknown; response: Response }
  try {
    result = await pending
  } catch (e) {
    reportUnreachable()
    throw new NetworkError(e)
  }
  const { data, error, response } = result
  if (UNAVAILABLE.has(response.status)) reportUnreachable()
  else reportReachable()
  if (!response.ok) {
    const problem: Problem = isProblem(error)
      ? error
      : {
          type: 'about:blank',
          title: response.statusText || `HTTP ${response.status}`,
          status: response.status,
          code: response.status === 401 ? 'unauthenticated' : 'internal',
          traceId: '',
        }
    throw new ApiError(response.status, problem)
  }
  return { data: data as T, commit: response.headers.get('X-ADC-Commit') }
}
