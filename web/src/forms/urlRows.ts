// Rows of the Endpoint URL tables (urls.tsx).
import type { Schemas } from '../api/client.ts'

type Mode = Schemas['Mode']

export interface UrlRow {
  readonly worker: string
  readonly endpoint: string
  readonly runtimeAgent: string
  readonly type: Schemas['EndpointType']
  readonly modes: readonly Mode[]
  readonly side: Schemas['Side'] | null
  /** null: the Endpoint is disabled (no URL). */
  readonly url: string | null
}

/** Rows of one Runtime Agent through one Endpoint: one per enabled side, or one "disabled" row. */
export function rowsOf(
  base: Omit<UrlRow, 'side' | 'url'>,
  urls: { internal?: string; external?: string },
): UrlRow[] {
  const rows: UrlRow[] = []
  if (urls.internal !== undefined) rows.push({ ...base, side: 'internal', url: urls.internal })
  if (urls.external !== undefined) rows.push({ ...base, side: 'external', url: urls.external })
  return rows.length > 0 ? rows : [{ ...base, side: null, url: null }]
}

