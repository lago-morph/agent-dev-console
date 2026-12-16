// Per-kind list (UI-2): name, description, flags and used-by count; "New"
// only when the role may create the kind (FR-012). Ported from the
// prototype's listPage (prototype/devconsole/src/client/pages.ts).
import { useEffect, useState, type ReactNode } from 'react'
import type { Schemas } from '../api/client.ts'
import { canCreate, KIND_LABELS, listObjects, type AnyResource, type Kind, type ResourceMap } from '../api/kinds.ts'
import { useApiStatus } from '../app/apiStatus.ts'
import { ErrorBox } from '../app/ErrorBox.tsx'
import { useFlash } from '../app/flash.ts'
import { hrefNew, hrefObject } from '../app/route.ts'
import { useSession } from '../app/session.ts'

// adminConnect is not shown for Workers: nothing attaches a Worker, so the
// flag has no effect there (00 §27).
function FlagBadges({ flags, kind }: { flags: Schemas['Flags']; kind: Kind }) {
  const connect = flags.adminConnect && kind !== 'Worker'
  if (!flags.adminEdit && !connect) return <span className="muted">—</span>
  return (
    <span className="flag-badges">
      {flags.adminEdit && <span className="badge flag">adminEdit</span>}
      {connect && <span className="badge flag">adminConnect</span>}
    </span>
  )
}

/** A short kind-specific summary for the Details column. */
function summary(kind: Kind, o: AnyResource): ReactNode {
  switch (kind) {
    case 'Worker': {
      const s = (o as ResourceMap['Worker']).spec
      return `${s.modelRefs?.length ?? 0} model(s), ${s.endpointRefs?.length ?? 0} endpoint(s)`
    }
    case 'Prompt':
      return `${(o as ResourceMap['Prompt']).spec.text.length} characters`
    case 'Model': {
      const s = (o as ResourceMap['Model']).spec
      return <code>{`${s.provider}/${s.modelId}`}</code>
    }
    case 'Connection':
      return <code>{(o as ResourceMap['Connection']).spec.egress.origins.map((x) => x.origin).join(', ')}</code>
    case 'GitRepository':
      return <code>{(o as ResourceMap['GitRepository']).spec.url}</code>
    case 'Endpoint': {
      const e = o as ResourceMap['Endpoint']
      const sides = [e.spec.internal === true ? 'internal' : '', e.spec.external === true ? 'external' : ''].filter(
        (x) => x !== '',
      )
      return (
        <>
          <span className="badge">{e.spec.type}</span>{' '}
          {e.enabled ? sides.join(' + ') : <span className="badge warn">Disabled</span>}
        </>
      )
    }
    case 'Credential':
      return <span className="badge">{(o as ResourceMap['Credential']).spec.type}</span>
  }
}

type Result = { state: 'ok'; items: AnyResource[] } | { state: 'failed'; error: unknown }
type Load = { state: 'loading' } | Result

export function ListPage({ kind }: { kind: Kind }) {
  const { role, config } = useSession()
  const { attempt } = useApiStatus()
  const flash = useFlash()
  const [reload, setReload] = useState(0)
  // The result is kept with the request it answers; a newer request shows "Loading".
  const request = `${kind}/${attempt}/${reload}`
  const [result, setResult] = useState<{ request: string; result: Result } | null>(null)
  const load: Load = result !== null && result.request === request ? result.result : { state: 'loading' }

  useEffect(() => {
    let live = true
    listObjects(kind).then(
      (r) => live && setResult({ request, result: { state: 'ok', items: r.items } }),
      (error: unknown) => live && setResult({ request, result: { state: 'failed', error } }),
    )
    return () => {
      live = false
    }
  }, [kind, request])

  return (
    <div>
      <div className="page-head">
        <h2>{KIND_LABELS[kind]}</h2>
        {canCreate(kind, role, config) ? (
          <a className="button primary" href={hrefNew(kind)}>
            New {kind}
          </a>
        ) : (
          <span className="muted">Only an admin can create a {kind}.</span>
        )}
      </div>
      {flash !== null && <p className="flash">{flash}</p>}
      {load.state === 'loading' && <p className="muted">Loading…</p>}
      {load.state === 'failed' && <ErrorBox error={load.error} onRetry={() => setReload((n) => n + 1)} />}
      {load.state === 'ok' && load.items.length === 0 && <p className="hint">No {kind} yet.</p>}
      {load.state === 'ok' && load.items.length > 0 && (
        <div className="table-scroll">
          <table className="list">
            <thead>
              <tr>
                <th>Name</th>
                <th>Description</th>
                <th>Details</th>
                <th>Flags</th>
                <th>Used by</th>
              </tr>
            </thead>
            <tbody>
              {load.items.map((o) => (
                <tr key={o.metadata.name}>
                  <td>
                    <a className="mono" href={hrefObject(kind, o.metadata.name)}>
                      {o.metadata.name}
                    </a>
                  </td>
                  <td>{o.metadata.description ?? ''}</td>
                  <td>{summary(kind, o)}</td>
                  <td>
                    <FlagBadges flags={o.flags} kind={kind} />
                  </td>
                  <td>{o.usedBy?.count ?? 0}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </div>
  )
}
