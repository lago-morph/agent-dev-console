// Endpoint form (UI-21, FR-048, FR-170-FR-175, FR-186, FR-226, 00 §19.6 Q-51,
// §20.18): type with its served modes; credential only for webhook and
// bearer-token (console Credential of the matching type or Secret name + key);
// Internal / External, greyed when the side has no base URL; "Disabled" when
// neither; webhook settings; warning for open + External. Ported from
// prototype/devconsole/src/client/forms/endpoint.ts. Copy of the chosen
// Credential's value: owner decision docs/00 §27 item 3.
import { useId, useState } from 'react'
import { displayCredentialValue } from '../api/credentials.ts'
import { CredentialSlot } from '../components/CredentialSlot.tsx'
import { Checkbox, Row, UrlField } from '../components/inputs.tsx'
import type { KindFormProps } from '../pages/kindModule.ts'
import {
  DISABLED_TEXT,
  ENDPOINT_CREDENTIAL_TYPE,
  ENDPOINT_MODES,
  ENDPOINT_TYPES,
  OPEN_EXTERNAL_WARNING,
  PREAMBLE_HELP,
  sideUnconfigured,
  type EndpointType,
  type Side,
  type State,
} from './endpointModel.ts'

const CLIPBOARD = '\u{1F4CB}'

/**
 * Copies a console Credential's value to the clipboard (E16 value:display,
 * fetched on click) without showing it. Rendered only when the principal may
 * display the value (allowedActions.displayValue, as the Credential page).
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
        className="small icon"
        aria-label={`Copy the value of Credential '${name}'`}
        title={`Copy the value of Credential '${name}' to the clipboard (not shown)`}
        disabled={busy}
        onClick={() => void copy()}
      >
        {CLIPBOARD}
      </button>
      <span className="copy-status small-text" role="status">
        {status}
      </span>
    </span>
  )
}

export function EndpointForm({ state, setState, ctx }: KindFormProps<'Endpoint', State>) {
  const typeId = useId()
  const urlId = useId()
  const headersId = useId()
  const preambleId = useId()
  const config = ctx.session.config
  const locked = state.adminRelate && !ctx.canEditRelate
  const original = ctx.resource?.spec.credentialRef?.name
  const reserved = config.reservedEndpointNames.includes(ctx.name)
  const modes = ENDPOINT_MODES[state.type]
  const credName = state.credential.credentialRef?.name
  const mayCopy =
    credName !== undefined &&
    (ctx.lists.Credential ?? []).some((c) => c.metadata.name === credName && c.allowedActions.displayValue === true)

  const side = (s: Side, label: string) => {
    const base = config.inbound[s]?.baseUrl
    const checked = state[s]
    // An unconfigured side cannot be turned on; a stored one can still be turned off.
    const off = base === undefined && !checked
    return (
      <Checkbox
        checked={checked}
        disabled={off}
        title={base === undefined ? sideUnconfigured(s) : undefined}
        onChange={(v) => setState({ ...state, [s]: v })}
      >
        {label} {base !== undefined ? <code>({base})</code> : <span className="muted small-text">— {sideUnconfigured(s)}</span>}
      </Checkbox>
    )
  }

  return (
    <>
      {reserved && <p className="error">The name &apos;{ctx.name}&apos; is reserved and cannot be used for an Endpoint.</p>}
      <Row label="Type" required htmlFor={typeId}>
        <select
          id={typeId}
          value={state.type}
          disabled={locked}
          title={locked ? 'The credential relationship is locked by an admin (Admin relate), so the type cannot change.' : undefined}
          onChange={(e) => setState({ ...state, type: e.target.value as EndpointType, credential: {} })}
        >
          {ENDPOINT_TYPES.map((t) => (
            <option key={t} value={t}>
              {`${t} — ${ENDPOINT_MODES[t].join(', ')}`}
            </option>
          ))}
        </select>
        <p className="hint">
          Served modes: {modes.join(', ')}
          {state.type === 'webhook' && ' — input only, no result retrieval'}
        </p>
      </Row>
      {state.type === 'open' ? (
        <Row label="Credential">
          <p className="hint">An open Endpoint has no credential.</p>
        </Row>
      ) : (
        <Row label="Credential" required>
          <CredentialSlot
            key={state.type}
            value={state.credential}
            onChange={(credential) => setState({ ...state, credential })}
            adminRelate={state.adminRelate}
            onAdminRelateChange={(adminRelate) => setState({ ...state, adminRelate })}
            canEditRelate={ctx.canEditRelate}
            isAdmin={ctx.isAdmin}
            credentials={ctx.lists.Credential ?? []}
            allowedTypes={[ENDPOINT_CREDENTIAL_TYPE[state.type]]}
            originalName={original}
            disabled={!ctx.editable}
            beside={mayCopy ? <CopyCredentialValue key={credName} name={credName} /> : undefined}
          />
        </Row>
      )}
      <fieldset className="sides">
        <legend>Exposure</legend>
        {side('internal', 'Internal')}
        {side('external', 'External')}
        {!state.internal && !state.external && (
          <p className="inline">
            <span className="badge warn">Disabled</span> <span className="muted">{DISABLED_TEXT}</span>
          </p>
        )}
        {state.type === 'open' && state.external && <p className="warning">{OPEN_EXTERNAL_WARNING}</p>}
      </fieldset>
      {state.type === 'webhook' && (
        <div className="subsection" role="group" aria-label="Webhook">
          <h4>Webhook</h4>
          <Row label="External system config page URL" htmlFor={urlId}>
            <UrlField
              id={urlId}
              className="wide"
              placeholder="github.com/acme/widgets/settings/hooks"
              value={state.externalConfigUrl}
              onChange={(externalConfigUrl) => setState({ ...state, externalConfigUrl })}
            />
          </Row>
          <details>
            <summary>Advanced</summary>
            <Row label="Include headers" htmlFor={headersId}>
              <input
                id={headersId}
                type="text"
                className="wide mono"
                placeholder="X-GitHub-Event, X-GitHub-Delivery"
                value={state.includeHeaders}
                onChange={(e) => setState({ ...state, includeHeaders: e.target.value })}
              />
              <p className="hint">Comma-separated header names passed to the agent with the payload.</p>
            </Row>
            <Row label="Preamble" htmlFor={preambleId}>
              <textarea
                id={preambleId}
                rows={3}
                aria-describedby={`${preambleId}-help`}
                value={state.preamble}
                onChange={(e) => setState({ ...state, preamble: e.target.value })}
              />
              <p className="hint" id={`${preambleId}-help`}>
                {PREAMBLE_HELP}
              </p>
            </Row>
          </details>
        </div>
      )}
    </>
  )
}
