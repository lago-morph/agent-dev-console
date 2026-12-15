// "Copy" push button for a console Credential's value (docs/00 §27 items 3,
// 4, 5): fetches the value with E16 value:display on click and writes it to
// the clipboard without rendering it, with "Copied" feedback.
import { useState } from 'react'
import { displayCredentialValue } from '../api/credentials.ts'

/**
 * Render only when the principal may display the value
 * (allowedActions.displayValue, the same rule as Display).
 */
export function CopyCredentialValue({ name }: { name: string }) {
  const [status, setStatus] = useState('')
  const [busy, setBusy] = useState(false)
  const copy = async () => {
    setBusy(true)
    setStatus('')
    try {
      await navigator.clipboard.writeText(await displayCredentialValue(name))
      setStatus('Copied')
    } catch {
      setStatus('Copy failed')
    } finally {
      setBusy(false)
    }
  }
  return (
    <span className="copy-credential">
      <button
        type="button"
        title={`Copy the value of Credential '${name}' to the clipboard (not shown)`}
        disabled={busy}
        onClick={() => void copy()}
      >
        Copy
      </button>
      <span className="copy-status small-text" role="status">
        {status}
      </span>
    </span>
  )
}
