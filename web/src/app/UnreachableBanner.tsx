import { useEffect, useRef } from 'react'
import { backoffMs, retryNow, useApiStatus } from './apiStatus.ts'

/**
 * Global banner while the console API is unreachable (04 §3.1 failure modes),
 * retrying with back-off: each retry reloads the data of the current page.
 */
export function UnreachableBanner() {
  const { unreachable, attempt } = useApiStatus()
  const retries = useRef(0)
  useEffect(() => {
    if (!unreachable) {
      retries.current = 0
      return
    }
    const t = window.setTimeout(() => {
      retries.current += 1
      retryNow()
    }, backoffMs(retries.current))
    return () => window.clearTimeout(t)
  }, [unreachable, attempt])
  if (!unreachable) return null
  return (
    <div className="banner" role="status">
      The console API is unreachable. Retrying automatically…{' '}
      <button type="button" className="small" onClick={retryNow}>
        Retry now
      </button>
    </div>
  )
}
