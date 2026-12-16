// Worker sessions (UI-56; FR-242, FR-243; docs/00-inputs.md §29): the
// "Sessions" button of the Worker page opens a popup listing the sessions
// the runtime recorded for the Worker (metadata, newest first). A user who
// may edit the Worker opens a session's read-only transcript and downloads
// it as JSONL; for anyone else the rows are not selectable and there is no
// Download, with the reason. The console only reads sessions.
import { useEffect, useRef, useState } from 'react'
import type { Schemas } from '../api/client.ts'
import { getWorkerSession, getWorkerSessionJsonl, listWorkerSessions } from '../api/sessions.ts'
import { ErrorBox } from '../app/ErrorBox.tsx'
import { saveFile, when } from './format.ts'
import { Markdown } from './Markdown.tsx'

type Summary = Schemas['WorkerSessionSummary']
type Event = Schemas['SessionEvent']

export const NOT_EDITABLE_REASON =
  'Only users who may edit this Worker can open a session transcript or download it; an admin has set Admin edit on it.'

type Loaded<T> = { ok: T } | { error: unknown } | null

/** Settles a load into state; returns the cleanup of the effect. */
function settle<T>(p: Promise<T>, set: (l: Loaded<T>) => void): () => void {
  let live = true
  p.then(
    (ok) => live && set({ ok }),
    (error: unknown) => live && set({ error }),
  )
  return () => {
    live = false
  }
}

function SessionList({ worker, canOpen, onOpen }: { worker: string; canOpen: boolean; onOpen: (s: Summary) => void }) {
  const [loaded, setLoaded] = useState<Loaded<Schemas['WorkerSessionList']>>(null)
  const [reload, setReload] = useState(0)
  useEffect(() => settle(listWorkerSessions(worker), setLoaded), [worker, reload])
  const retry = () => setReload((n) => n + 1)
  if (loaded === null) return <p className="muted">Loading…</p>
  if ('error' in loaded) return <ErrorBox error={loaded.error} onRetry={retry} />
  const items = loaded.ok.items
  return (
    <>
      {!canOpen && <p className="notice">{NOT_EDITABLE_REASON}</p>}
      {items.length === 0 ? (
        <p className="hint">No sessions recorded for this Worker.</p>
      ) : (
        <div className="table-scroll">
          <table aria-label="Sessions">
            <thead>
              <tr>
                <th>Started</th>
                <th>Last activity</th>
                <th>Runtime Agent / Model</th>
                <th>Endpoint</th>
              </tr>
            </thead>
            <tbody>
              {items.map((s) => (
                <tr key={`${s.runtimeAgent}/${s.endpoint}/${s.id}`} className={canOpen ? 'clickable' : undefined} onClick={canOpen ? () => onOpen(s) : undefined}>
                  <td>
                    {canOpen ? (
                      <button type="button" className="link" aria-label={`Open session started ${when(s.started)}`}
                        onClick={(e) => {
                          e.stopPropagation()
                          onOpen(s)
                        }}
                      >
                        {when(s.started)}
                      </button>
                    ) : (
                      when(s.started)
                    )}
                  </td>
                  <td>{when(s.lastActivity)}</td>
                  <td>
                    <code>{s.runtimeAgent}</code> <span className="muted">/ {s.model}</span>
                  </td>
                  <td>{s.endpoint}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </>
  )
}

function pretty(data: string | undefined): string {
  if (data === undefined) return ''
  try {
    return JSON.stringify(JSON.parse(data), null, 2)
  } catch {
    return data
  }
}

function Stamp({ time }: { time: string | undefined }) {
  return time === undefined ? null : <time className="stamp" dateTime={time}>{when(time)}</time>
}

function EventView({ e }: { e: Event }) {
  switch (e.kind) {
    case 'message': {
      const role = e.role ?? 'agent'
      return (
        <div className={`bubble ${role}`} aria-label={role === 'user' ? 'User message' : 'Agent message'}>
          <div className="bubble-head">
            <strong>{role === 'user' ? 'User' : 'Agent'}</strong> <Stamp time={e.time} />
          </div>
          <Markdown text={e.text ?? ''} />
        </div>
      )
    }
    case 'thought':
      return (
        <details className="event">
          <summary>
            Thinking <Stamp time={e.time} />
          </summary>
          <Markdown text={e.text ?? ''} />
        </details>
      )
    case 'toolCall':
    case 'toolResult':
      return (
        <details className="event tool">
          <summary>
            {e.kind === 'toolCall' ? 'Tool call' : 'Tool result'}: <code>{e.tool}</code> <Stamp time={e.time} />
          </summary>
          <pre>
            <code>{pretty(e.data)}</code>
          </pre>
        </details>
      )
    case 'status':
      return (
        <p className="event status muted">
          Status: {e.text} <Stamp time={e.time} />
        </p>
      )
  }
}

function Transcript({ worker, summary, onBack }: { worker: string; summary: Summary; onBack: () => void }) {
  const [loaded, setLoaded] = useState<Loaded<Schemas['WorkerSession']>>(null)
  const [reload, setReload] = useState(0)
  useEffect(() => settle(getWorkerSession(worker, summary.id), setLoaded), [worker, summary.id, reload])
  const retry = () => setReload((n) => n + 1)
  const [downloadError, setDownloadError] = useState<unknown>(null)
  const [downloading, setDownloading] = useState(false)
  const download = async () => {
    setDownloading(true)
    setDownloadError(null)
    try {
      saveFile(await getWorkerSessionJsonl(worker, summary.id), `${worker}-${summary.id}.jsonl`)
    } catch (e) {
      setDownloadError(e)
    } finally {
      setDownloading(false)
    }
  }
  return (
    <>
      <div className="inline transcript-bar">
        <button type="button" className="small" onClick={onBack}>
          ← All sessions
        </button>
        <span className="muted">
          Started {when(summary.started)} · <code>{summary.runtimeAgent}</code> / {summary.model} · Endpoint {summary.endpoint}
        </span>
        <button type="button" className="small" disabled={downloading} onClick={() => void download()}>
          Download JSONL
        </button>
      </div>
      {downloadError !== null && <ErrorBox error={downloadError} />}
      {loaded === null ? (
        <p className="muted">Loading…</p>
      ) : 'error' in loaded ? (
        <ErrorBox error={loaded.error} onRetry={retry} />
      ) : loaded.ok.events.length === 0 ? (
        <p className="hint">This session has no messages.</p>
      ) : (
        <div className="transcript" aria-label="Transcript">
          {loaded.ok.events.map((e, i) => (
            <EventView key={i} e={e} />
          ))}
        </div>
      )}
    </>
  )
}

/** The Sessions button and popup of a stored Worker (UI-56). */
export function WorkerSessions({ worker, canOpen }: { worker: string; canOpen: boolean }) {
  const [open, setOpen] = useState(false)
  const [selected, setSelected] = useState<Summary | null>(null)
  const dialog = useRef<HTMLDivElement>(null)
  const close = () => {
    setOpen(false)
    setSelected(null)
  }
  useEffect(() => {
    if (!open) return
    dialog.current?.focus()
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') close()
    }
    document.addEventListener('keydown', onKey)
    return () => document.removeEventListener('keydown', onKey)
  }, [open])
  return (
    <section className="card" aria-label="Sessions">
      <h3>Sessions</h3>
      <p className="hint">The conversations the runtime recorded for this Worker's Runtime Agents (read-only).</p>
      <button type="button" onClick={() => setOpen(true)}>
        Sessions
      </button>
      {open && (
        <div className="modal-backdrop" onClick={close}>
          <div
            ref={dialog}
            className="modal"
            role="dialog"
            aria-modal="true"
            aria-label={`Sessions of ${worker}`}
            tabIndex={-1}
            onClick={(e) => e.stopPropagation()}
          >
            <div className="modal-head">
              <h3>Sessions of {worker}</h3>
              <button type="button" className="small" aria-label="Close" onClick={close}>
                ×
              </button>
            </div>
            {selected === null || !canOpen ? (
              <SessionList worker={worker} canOpen={canOpen} onOpen={setSelected} />
            ) : (
              <Transcript key={selected.id} worker={worker} summary={selected} onBack={() => setSelected(null)} />
            )}
          </div>
        </div>
      )}
    </section>
  )
}
