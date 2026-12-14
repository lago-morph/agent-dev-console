// Global reachability of the console API (04 §3.1 failure modes: "API
// unreachable -> global banner, retry with backoff"). Calls report here; the
// banner reads it and asks pages to reload by bumping `attempt`.
import { useSyncExternalStore } from 'react'

export interface ApiStatus {
  /** The last call got no answer, or 502 / 503 / 504. */
  readonly unreachable: boolean
  /** Bumped on every retry; pages reload their data when it changes. */
  readonly attempt: number
}

let status: ApiStatus = { unreachable: false, attempt: 0 }
const listeners = new Set<() => void>()

function set(next: ApiStatus): void {
  if (next.unreachable === status.unreachable && next.attempt === status.attempt) return
  status = next
  for (const l of listeners) l()
}

export function reportUnreachable(): void {
  set({ ...status, unreachable: true })
}

export function reportReachable(): void {
  set({ ...status, unreachable: false })
}

/** Asks every page to load its data again. */
export function retryNow(): void {
  set({ ...status, attempt: status.attempt + 1 })
}

/** Back-off before the n-th automatic retry (n from 0): 1 s, 2 s, 4 s, ... capped at 30 s. */
export function backoffMs(n: number): number {
  return Math.min(30_000, 1000 * 2 ** n)
}

function subscribe(l: () => void): () => void {
  listeners.add(l)
  return () => listeners.delete(l)
}

export function useApiStatus(): ApiStatus {
  return useSyncExternalStore(subscribe, () => status)
}

/** For tests: back to the initial state. */
export function resetApiStatus(): void {
  status = { unreachable: false, attempt: 0 }
  for (const l of listeners) l()
}
