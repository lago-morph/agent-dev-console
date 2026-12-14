// Endpoint detail (UI-22; E44): type, served modes, enabled sides and their
// base URLs, "Disabled" badge, the subscribing Workers and, per subscribed
// Runtime Agent, its Endpoint URL(s) with copy buttons.
import { useEffect, useState } from 'react'
import type { Schemas } from '../api/client.ts'
import { getEndpointUrls } from '../api/endpoints.ts'
import { ErrorBox } from '../app/ErrorBox.tsx'
import { hrefObject } from '../app/route.ts'
import type { FormContext } from '../pages/kindModule.ts'
import { rowsOf } from './urlRows.ts'
import { UrlTable } from './urls.tsx'

function Body({ e, requestForms }: { e: Schemas['EndpointUrls']; requestForms: Schemas['RequestForms'] }) {
  const workers = [...new Set(e.subscribers.map((s) => s.worker))]
  const rows = e.subscribers.flatMap((s) =>
    rowsOf({ worker: s.worker, endpoint: e.endpoint, runtimeAgent: s.runtimeAgent, type: e.type, modes: e.modes }, e.enabled ? s : {}),
  )
  return (
    <>
      <p>
        Type <span className="badge">{e.type}</span> · modes {e.modes.join(', ')} (as saved)
      </p>
      {e.enabled ? (
        <ul aria-label="Enabled sides">
          {e.sides.map((s) => (
            <li key={s.side}>
              {s.side}: <code>{s.baseUrl}</code>
            </li>
          ))}
        </ul>
      ) : (
        <p>
          <span className="badge warn">Disabled</span> <span className="muted">No URL is served; subscriptions are kept.</span>
        </p>
      )}
      <h4>Subscribing Workers</h4>
      {workers.length === 0 ? (
        <p className="hint">No Worker subscribes to this Endpoint.</p>
      ) : (
        <ul aria-label="Subscribing Workers">
          {workers.map((w) => (
            <li key={w}>
              <a className="mono" href={hrefObject('Worker', w)}>
                {w}
              </a>
            </li>
          ))}
        </ul>
      )}
      {rows.length > 0 && <UrlTable rows={rows} byWorker requestForms={requestForms} />}
    </>
  )
}

export function EndpointDetail({ resource, ctx }: { resource: Schemas['EndpointResource']; ctx: FormContext<'Endpoint'> }) {
  const name = resource.metadata.name
  const [loaded, setLoaded] = useState<{ ok: Schemas['EndpointUrls'] } | { error: unknown } | null>(null)
  const [reload, setReload] = useState(0)
  useEffect(() => {
    let live = true
    getEndpointUrls(name).then(
      (ok) => live && setLoaded({ ok }),
      (error: unknown) => live && setLoaded({ error }),
    )
    return () => {
      live = false
    }
  }, [name, reload])
  return (
    <section className="card" aria-label="Subscribers and URLs">
      <h3>Subscribers and URLs</h3>
      {loaded === null ? (
        <p className="muted">Loading…</p>
      ) : 'error' in loaded ? (
        <ErrorBox error={loaded.error} onRetry={() => setReload((n) => n + 1)} />
      ) : (
        <Body e={loaded.ok} requestForms={ctx.session.config.capabilities.requestForms} />
      )}
    </section>
  )
}
