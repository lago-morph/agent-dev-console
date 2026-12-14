// Endpoint URLs of a saved Worker (UI-17, UC-18; E37): per Runtime Agent and
// subscribed Endpoint, the type, served modes and the URL of each enabled
// side with copy buttons; disabled subscriptions without URLs.
import { useEffect, useState } from 'react'
import type { Schemas } from '../api/client.ts'
import { getWorkerEndpoints } from '../api/endpoints.ts'
import { ErrorBox } from '../app/ErrorBox.tsx'
import type { FormContext } from '../pages/kindModule.ts'
import { rowsOf } from './urlRows.ts'
import { UrlTable } from './urls.tsx'

/** E37 hints; WebhookInputOnly is covered by the caller hints under the table. */
const HINTS: Readonly<Record<string, string | null>> = {
  NoModels: 'This Worker has no Models, so it has no Runtime Agents and no Endpoint URLs.',
  NoEnabledEndpoint: 'This Worker subscribes to no enabled Endpoint, so it has no Endpoint URLs.',
  WebhookInputOnly: null,
}

export function WorkerUrls({ resource }: { resource: Schemas['WorkerResource']; ctx: FormContext<'Worker'> }) {
  const name = resource.metadata.name
  const [loaded, setLoaded] = useState<{ ok: Schemas['WorkerEndpoints'] } | { error: unknown } | null>(null)
  const [reload, setReload] = useState(0)
  useEffect(() => {
    let live = true
    getWorkerEndpoints(name).then(
      (ok) => live && setLoaded({ ok }),
      (error: unknown) => live && setLoaded({ error }),
    )
    return () => {
      live = false
    }
  }, [name, reload])
  let body
  if (loaded === null) body = <p className="muted">Loading…</p>
  else if ('error' in loaded) body = <ErrorBox error={loaded.error} onRetry={() => setReload((n) => n + 1)} />
  else {
    const e = loaded.ok
    const rows = e.runtimeAgents.flatMap((a) =>
      a.endpointUrls.flatMap((u) =>
        rowsOf({ worker: e.worker, endpoint: u.endpoint, runtimeAgent: a.name, type: u.type, modes: u.modes }, u),
      ),
    )
    const hints = e.hints.map((h) => (h in HINTS ? HINTS[h] : h)).filter((h): h is string => h !== null && h !== undefined)
    body = (
      <>
        {hints.map((h) => (
          <p key={h} className="hint">
            {h}
          </p>
        ))}
        {rows.length > 0 && <UrlTable rows={rows} byWorker={false} requestForms={e.requestForms} />}
      </>
    )
  }
  return (
    <section className="card" aria-label="Endpoint URLs">
      <h3>Endpoint URLs (as saved)</h3>
      {body}
    </section>
  )
}
