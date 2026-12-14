// Connection form (UI-43, FR-090, FR-092, FR-094, FR-206, 00 §20.5): origins
// (name + https:// URL), each with optional path-prefix rules (path + methods;
// the rule id is kept in the form model only, never shown), and one
// credential sent on every request to every origin. Admin relate locks the
// credential block only, never the origins or rules (UI-37). Ported from
// prototype/devconsole/src/client/forms/egress.ts.
import { useId } from 'react'
import { CredentialSlot } from '../components/CredentialSlot.tsx'
import { Checkbox, DnsLabelInput, Row, UrlField } from '../components/inputs.tsx'
import type { KindFormProps } from '../pages/kindModule.ts'
import { HTTP_METHODS, newOrigin, newRule, type Location, type OriginDraft, type RuleDraft, type State } from './connectionModel.ts'

export const QUERY_HINT =
  "Sent as the query parameter value, with no prefix. The gateway re-encodes the request's whole query string, and the value may show in traces."

export const RULES_NONE_HINT =
  'No rules: every method on every path of this origin is allowed. Add a rule to allow only some paths and methods; everything else is then denied.'
export const RULES_SOME_HINT =
  'Only requests matching a rule are allowed. Each rule allows its path and anything after it. Removing the last rule allows everything again.'

function RuleRow({
  rule,
  index,
  onChange,
  onRemove,
}: {
  rule: RuleDraft
  index: number
  onChange: (r: RuleDraft) => void
  onRemove: () => void
}) {
  const pathId = useId()
  return (
    <div className="rule">
      <Row label="Path prefix" htmlFor={pathId}>
        <input
          id={pathId}
          type="text"
          className="mono wide"
          placeholder="/path"
          aria-label={`Rule ${index + 1} path prefix`}
          value={rule.path}
          onChange={(e) => onChange({ ...rule, path: e.target.value })}
        />{' '}
        <button type="button" className="small danger" onClick={onRemove}>
          Remove rule
        </button>
      </Row>
      <Row label="Methods">
        <div className="methods" role="group" aria-label={`Rule ${index + 1} methods`}>
          {HTTP_METHODS.map((m) => (
            <Checkbox
              key={m}
              checked={rule.methods.includes(m)}
              onChange={(on) =>
                onChange({ ...rule, methods: on ? [...rule.methods, m] : rule.methods.filter((x) => x !== m) })
              }
            >
              {m}
            </Checkbox>
          ))}
        </div>
      </Row>
    </div>
  )
}

function OriginBox({
  origin,
  index,
  canRemove,
  onChange,
  onRemove,
}: {
  origin: OriginDraft
  index: number
  canRemove: boolean
  onChange: (o: OriginDraft) => void
  onRemove: () => void
}) {
  const nameId = useId()
  const urlId = useId()
  const setRule = (i: number, r: RuleDraft) => onChange({ ...origin, rules: origin.rules.map((x, j) => (j === i ? r : x)) })
  return (
    <div className="origin" role="group" aria-label={`Origin ${index + 1}`}>
      <div className="origin-head">
        <strong>Origin {index + 1}</strong>{' '}
        <button type="button" className="small danger" disabled={!canRemove} onClick={onRemove}>
          Remove origin
        </button>
      </div>
      <Row label="Name" required htmlFor={nameId}>
        <DnsLabelInput id={nameId} value={origin.name} placeholder="e.g. api" required onChange={(name) => onChange({ ...origin, name })} />
      </Row>
      <Row label="Origin" required htmlFor={urlId}>
        <UrlField
          id={urlId}
          className="wide"
          required
          placeholder="api.example.com"
          value={origin.origin}
          onChange={(v) => onChange({ ...origin, origin: v })}
        />
        <span className="muted small-text type-note">host name and optional :port, no path</span>
      </Row>
      <div className="rules">
        <h5>Rules</h5>
        <p className="hint">{origin.rules.length === 0 ? RULES_NONE_HINT : RULES_SOME_HINT}</p>
        {origin.rules.map((r, i) => (
          <RuleRow
            key={r.key}
            rule={r}
            index={i}
            onChange={(nr) => setRule(i, nr)}
            onRemove={() => onChange({ ...origin, rules: origin.rules.filter((_, j) => j !== i) })}
          />
        ))}
        <button type="button" className="small" onClick={() => onChange({ ...origin, rules: [...origin.rules, newRule()] })}>
          Add rule
        </button>
      </div>
    </div>
  )
}

export function ConnectionForm({ state, setState, ctx }: KindFormProps<'Connection', State>) {
  const inId = useId()
  const headerId = useId()
  const formatId = useId()
  const locked = state.adminRelate && !ctx.canEditRelate
  const original = ctx.resource?.spec.credential?.credentialRef?.name
  const setOrigin = (i: number, o: OriginDraft) =>
    setState({ ...state, origins: state.origins.map((x, j) => (j === i ? o : x)) })
  return (
    <>
      <h4>Egress (outbound only)</h4>
      <div className="egress">
        {state.origins.map((o, i) => (
          <OriginBox
            key={o.key}
            origin={o}
            index={i}
            canRemove={state.origins.length > 1}
            onChange={(no) => setOrigin(i, no)}
            onRemove={() => setState({ ...state, origins: state.origins.filter((_, j) => j !== i) })}
          />
        ))}
        <button type="button" className="small" onClick={() => setState({ ...state, origins: [...state.origins, newOrigin()] })}>
          Add origin
        </button>
      </div>
      <div className="subsection" role="group" aria-label="Connection credential">
        <h4>Credential</h4>
        <p className="hint">Sent on every request to every origin of this Connection.</p>
        <Checkbox
          checked={state.useCredential}
          disabled={locked}
          onChange={(useCredential) => setState({ ...state, useCredential })}
        >
          Inject a credential
        </Checkbox>
        {state.useCredential && (
          <Row label="Credential" required>
            <CredentialSlot
              value={state.credential}
              onChange={(credential) => setState({ ...state, credential })}
              adminRelate={state.adminRelate}
              onAdminRelateChange={(adminRelate) => setState({ ...state, adminRelate })}
              canEditRelate={ctx.canEditRelate}
              isAdmin={ctx.isAdmin}
              credentials={ctx.lists.Credential ?? []}
              allowedTypes={null}
              originalName={original}
              disabled={!ctx.editable}
            >
              <Row label="Sent in" htmlFor={inId}>
                <select id={inId} value={state.location} onChange={(e) => setState({ ...state, location: e.target.value as Location })}>
                  <option value="header">Request header</option>
                  <option value="query">Query parameter</option>
                </select>
              </Row>
              <Row label={state.location === 'query' ? 'Parameter name' : 'Header name'} htmlFor={headerId}>
                <input
                  id={headerId}
                  type="text"
                  className="mono"
                  placeholder={state.location === 'query' ? 'api_key' : 'Authorization'}
                  value={state.headerName}
                  onChange={(e) => setState({ ...state, headerName: e.target.value })}
                />
                {state.location === 'query' && <p className="hint">{QUERY_HINT}</p>}
              </Row>
              {state.location === 'header' && (
                <Row label="Format" htmlFor={formatId}>
                  <input
                    id={formatId}
                    type="text"
                    className="mono"
                    placeholder="Bearer {{value}}"
                    value={state.format}
                    onChange={(e) => setState({ ...state, format: e.target.value })}
                  />
                  <p className="hint">Sent as a request header. The format must end with exactly one {'{{value}}'}.</p>
                </Row>
              )}
            </CredentialSlot>
          </Row>
        )}
      </div>
    </>
  )
}
