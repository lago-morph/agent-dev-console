import { errorText } from './errors.ts'

export function ErrorBox({ error, onRetry }: { error: unknown; onRetry?: () => void }) {
  return (
    <div className="error" role="alert">
      <span>{errorText(error)}</span>
      {onRetry !== undefined && (
        <>
          {' '}
          <button type="button" className="small" onClick={onRetry}>
            Retry
          </button>
        </>
      )}
    </div>
  )
}
