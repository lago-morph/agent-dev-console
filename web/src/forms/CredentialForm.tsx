// Credential form (UI-12, UI-15, FR-016, FR-043, 00 §19.2): type, and the
// value as a text field with a Generate button that runs in the browser only.
// Users permitted to set the value can display it at any time (E16); for
// others it is masked. The value lives only in this form's state, so it is
// gone on navigation (NFR-001). Ported from the prototype's credential form.
// Copy button and the Generate confirmation: owner decisions docs/00 §27
// items 5 and 6.
import { useId, useState } from 'react'
import type { Schemas } from '../api/client.ts'
import { displayCredentialValue } from '../api/credentials.ts'
import { ErrorBox } from '../app/ErrorBox.tsx'
import { CopyCredentialValue } from '../components/CopyCredentialValue.tsx'
import { Row } from '../components/inputs.tsx'
import type { KindFormProps } from '../pages/kindModule.ts'
import { generateSecret } from './secret.ts'

export const GENERATE_CONFIRM = 'Replace the current value with a generated one?'

type CredentialType = Schemas['CredentialType']
const TYPES: readonly CredentialType[] = ['api-key', 'bearer-token', 'webhook-shared-secret', 'generic']

export interface State {
  readonly type: CredentialType
  readonly value: string
  /** The value was typed or generated (and is sent on save). */
  readonly changed: boolean
}

export function CredentialForm({ state, setState, ctx }: KindFormProps<'Credential', State>) {
  const typeId = useId()
  const valueId = useId()
  const [error, setError] = useState<unknown>(null)
  const [busy, setBusy] = useState(false)
  const r = ctx.resource
  const mayWrite = r === null || r.allowedActions.writeValue === true
  const mayDisplay = r !== null && r.allowedActions.displayValue === true

  // An existing Credential always has a stored value (it is required on create).
  const generate = () => {
    if ((state.value !== '' || r !== null) && !window.confirm(GENERATE_CONFIRM)) return
    setState({ ...state, value: generateSecret(), changed: true })
  }

  const display = async () => {
    if (r === null) return
    setError(null)
    setBusy(true)
    try {
      const value = await displayCredentialValue(r.metadata.name)
      setState({ ...state, value, changed: false })
    } catch (e) {
      setError(e)
    } finally {
      setBusy(false)
    }
  }

  return (
    <>
      <Row label="Type" required htmlFor={typeId}>
        <select
          id={typeId}
          value={state.type}
          disabled={!ctx.creating}
          onChange={(e) => setState({ ...state, type: e.target.value as CredentialType })}
        >
          {TYPES.map((t) => (
            <option key={t} value={t}>
              {t}
            </option>
          ))}
        </select>
        {!ctx.creating && <p className="hint">The type cannot be changed after the Credential is created.</p>}
      </Row>
      {mayWrite ? (
        <Row label="Value" required={ctx.creating} htmlFor={valueId}>
          <div className="inline">
            <input
              id={valueId}
              type="text"
              className="mono wide"
              autoComplete="off"
              autoCapitalize="off"
              autoCorrect="off"
              spellCheck={false}
              required={ctx.creating}
              placeholder={ctx.creating ? 'the secret value' : 'unchanged — Display shows the stored value; type to replace it'}
              value={state.value}
              onChange={(e) => setState({ ...state, value: e.target.value, changed: true })}
            />{' '}
            {mayDisplay && (
              <button type="button" disabled={busy} onClick={() => void display()}>
                Display
              </button>
            )}{' '}
            {mayDisplay && <CopyCredentialValue name={r.metadata.name} />}{' '}
            <button
              type="button"
              title="whsec_ + base64 of 32 random bytes, generated in this browser"
              onClick={generate}
            >
              Generate
            </button>
          </div>
          {error !== null && <ErrorBox error={error} />}
          <p className="hint">
            {ctx.creating ? 'Never shown in lists.' : 'Sent only when changed. Never shown in lists.'}
            {r?.spec.valueVersion !== undefined && ` Value version ${r.spec.valueVersion}.`}
          </p>
        </Row>
      ) : (
        <Row label="Value" htmlFor={valueId}>
          <input id={valueId} type="text" value="••••••••" disabled readOnly />
          <p className="hint">Only a principal who may edit this Credential can display or set its value.</p>
        </Row>
      )}
    </>
  )
}
