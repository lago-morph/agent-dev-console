// Error box for failed API calls: 403 violations, merge conflicts, in-use
// refusals, validation errors and the rest (UI-14, UI-40, IT-UI-08, IT-UI-35).
import { ApiError } from '../api/client.ts'
import { errorText, refText, violationText } from './errors.ts'

function Commits({ change, target }: { change?: string; target?: string }) {
  return (
    <ul>
      <li>
        Change commit: <code>{change ?? 'unknown'}</code>
      </li>
      <li>
        Target commit: <code>{target ?? 'unknown'}</code>
      </li>
    </ul>
  )
}

function ProblemDetails({ error }: { error: ApiError }) {
  const p = error.problem
  const fieldErrors = p.fieldErrors ?? []
  switch (p.code) {
    case 'forbidden':
      return (
        <>
          <strong>Not allowed:</strong>
          <ul>
            {(p.violations ?? []).map((v, i) => (
              <li key={i}>{violationText(v)}</li>
            ))}
          </ul>
          {(p.violations ?? []).length === 0 && <p>{errorText(error)}</p>}
        </>
      )
    case 'mergeConflict': {
      const m = p.mergeConflict ?? {}
      return (
        <>
          <strong>The change conflicts with a change saved since this page was loaded.</strong>
          <p>Conflict:</p>
          <ul>
            {(m.conflicts ?? []).map((c, i) => (
              <li key={i}>{c}</li>
            ))}
          </ul>
          <Commits change={m.changeCommit} target={m.targetCommit} />
          <p>Nothing was saved. Reload the page to see the current state, then make the change again.</p>
        </>
      )
    }
    case 'inUse':
      return (
        <>
          <strong>Cannot delete: remove its relationships first.</strong>
          {(p.contains ?? []).length > 0 && (
            <>
              <p>It holds:</p>
              <ul>
                {(p.contains ?? []).map((r) => (
                  <li key={`${r.kind}/${r.name}`}>{refText(r)}</li>
                ))}
              </ul>
            </>
          )}
          {(p.referrers ?? []).length > 0 && (
            <>
              <p>It is used by:</p>
              <ul>
                {(p.referrers ?? []).map((r) => (
                  <li key={`${r.kind}/${r.name}`}>{refText(r)}</li>
                ))}
              </ul>
            </>
          )}
        </>
      )
    case 'validation': {
      const merged = p.mergeConflict !== undefined || fieldErrors.some((f) => f.code === 'mergeValidationFailed')
      return (
        <>
          <strong>
            {merged
              ? 'The change merged without conflicts, but the merged result is not valid.'
              : 'The object is not valid:'}
          </strong>
          <ul>
            {fieldErrors.map((f, i) => (
              <li key={i}>
                {f.path !== undefined && f.path !== '' && <code>{f.path}</code>}
                {f.path !== undefined && f.path !== '' && ': '}
                {f.message ?? f.code}
              </li>
            ))}
          </ul>
          {fieldErrors.length === 0 && p.detail !== undefined && <p>{p.detail}</p>}
          {merged && <Commits change={p.mergeConflict?.changeCommit} target={p.mergeConflict?.targetCommit} />}
        </>
      )
    }
    default:
      return <strong>{errorText(error)}</strong>
  }
}

export function ErrorBox({ error, onRetry }: { error: unknown; onRetry?: () => void }) {
  return (
    <div className="error" role="alert">
      {error instanceof ApiError ? <ProblemDetails error={error} /> : <strong>{errorText(error)}</strong>}
      {error instanceof ApiError && error.problem.valueStored === true && (
        <p>The value was stored, but the commit failed. Save again.</p>
      )}
      {error instanceof ApiError && error.problem.traceId !== '' && (
        <p className="mono small-text">Trace ID: {error.problem.traceId}</p>
      )}
      {onRetry !== undefined && (
        <button type="button" className="small" onClick={onRetry}>
          Retry
        </button>
      )}
    </div>
  )
}
