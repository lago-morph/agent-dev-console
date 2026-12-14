// Endpoint URL tables with copy buttons (UI-17, UI-22, UC-18). On a Worker
// page the rows name the Endpoint; on an Endpoint page they name the
// subscribing Worker. Ported from prototype/devconsole/src/client/forms/urls.ts.
import { useState } from 'react'
import type { Schemas } from '../api/client.ts'
import type { UrlRow } from './urlRows.ts'

type Mode = Schemas['Mode']

/** A value with a Copy button. */
export function Copyable({ value }: { value: string }) {
  const [status, setStatus] = useState('')
  return (
    <span className="copyable">
      <code>{value}</code>{' '}
      <button
        type="button"
        className="small"
        aria-label={`Copy ${value}`}
        onClick={() => {
          navigator.clipboard.writeText(value).then(
            () => setStatus('copied'),
            () => setStatus('copy failed'),
          )
        }}
      >
        Copy
      </button>
      <span className="copy-status" role="status">
        {status}
      </span>
    </span>
  )
}

const MODES: readonly Mode[] = ['async', 'sync', 'sync-streaming']

/** How a caller uses each served mode (A2A 1.0, 06 §7), shown once under a URL table. */
function CallerHints({ rows, requestForms }: { rows: readonly UrlRow[]; requestForms: Schemas['RequestForms'] }) {
  const used = new Set(rows.flatMap((r) => (r.type === 'webhook' ? [] : r.modes)))
  return (
    <div className="hint">
      Callers use A2A 1.0 with header A2A-Version: 1.0.
      <ul className="mode-hints">
        {MODES.filter((m) => used.has(m)).map((m) => (
          <li key={m}>
            <strong>{m}</strong>: {requestForms[m]}
          </li>
        ))}
        {rows.some((r) => r.type === 'webhook') && (
          <li>
            <strong>webhook</strong>: async only — input only, no result retrieval
          </li>
        )}
      </ul>
    </div>
  )
}

export function UrlTable({
  rows,
  byWorker,
  requestForms,
}: {
  rows: readonly UrlRow[]
  byWorker: boolean
  requestForms: Schemas['RequestForms']
}) {
  if (rows.length === 0) return <p className="hint">No Endpoint URLs.</p>
  return (
    <div>
      <div className="table-scroll">
        <table className="urls">
          <thead>
            <tr>
              <th>{byWorker ? 'Worker' : 'Endpoint'}</th>
              <th>Runtime Agent</th>
              <th>Type</th>
              <th>Modes</th>
              <th>Side</th>
              <th>URL</th>
            </tr>
          </thead>
          <tbody>
            {rows.map((r) => (
              <tr key={`${r.endpoint}/${r.runtimeAgent}/${r.side ?? '-'}`}>
                <td className="mono nowrap">{byWorker ? r.worker : r.endpoint}</td>
                <td className="mono nowrap">{r.runtimeAgent}</td>
                <td className="nowrap">
                  <span className="badge">{r.type}</span>
                </td>
                <td className="muted small-text">
                  {r.modes.join(', ')}
                  {r.type === 'webhook' && ' (input only)'}
                </td>
                <td className="nowrap">{r.side ?? '—'}</td>
                <td>{r.url === null ? <span className="muted">disabled — no URL</span> : <Copyable value={r.url} />}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      <CallerHints rows={rows} requestForms={requestForms} />
    </div>
  )
}
