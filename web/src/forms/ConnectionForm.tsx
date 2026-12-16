// Connection form (UI-43, FR-090, FR-092, FR-094, FR-206, 00 §20.5, §31):
// origins (name + https:// URL), each with optional path-prefix rules (path +
// methods; the rule id is kept in the form model only, never shown) and its
// own optional credential, sent only on requests to that origin (00 §31).
// Admin relate on an origin's credential locks that credential and the
// removal of the origin, never the origin's name, URL or rules (UI-37).
// Ported from prototype/devconsole/src/client/forms/egress.ts.
import { useId } from 'react'
import { ApiError } from '../api/client.ts'
import { violationText } from '../app/errors.ts'
import { CredentialSlot } from '../components/CredentialSlot.tsx'
import { Checkbox, DnsLabelInput, Row, UrlField } from '../components/inputs.tsx'
import type { FormContext, KindFormProps } from '../pages/kindModule.ts'
import {
  HTTP_METHODS,
  newOrigin,
  newRule,
  originCredentialRole,
  type CredentialDraft,
  type Location,
  type OriginDraft,
  type RuleDraft,
  type State,
} from './connectionModel.ts'

export const QUERY_HINT =
  "Sent as the query parameter value, with no prefix. The gateway re-encodes the request's whole query string, and the value may show in traces."

export const RULES_NONE_HINT =
  'No rules: every method on every path of this origin is allowed. Add a rule to allow only some paths and methods; everything else is then denied.'
export const RULES_SOME_HINT =
  'Only requests matching a rule are allowed. Each rule allows its path and anything after it. Removing the last rule allows everything again.'

export const ORIGIN_CREDENTIAL_HINT = 'Sent only on requests to this origin.'
export const REMOVE_LOCKED_REASON =
  "This origin's credential has Admin relate set: only an admin can remove the origin. You may still rename it and change its URL and rules."
export const REMOVE_SECRET_REASON =
  "This origin's credential is a Kubernetes Secret: only an admin can remove it or the origin. You may still rename the origin and change its URL and rules."

/** The origin's stored Kubernetes Secret stays as it is for this principal (00 §33). */
const secretHeld = (o: OriginDraft, ctx: Ctx): boolean => !ctx.isAdmin && o.credential.storedSecret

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

type Ctx = FormContext<'Connection'>

/** Messages of the last save error that belong to the origin at `index` (field errors and 403 violations). */
function originErrors(error: unknown, origins: readonly OriginDraft[], index: number): string[] {
  if (!(error instanceof ApiError)) return []
  const p = error.problem
  const o = origins[index]!
  const out: string[] = []
  const prefix = `spec.egress.origins[${index}].credential`
  for (const f of p.fieldErrors ?? []) {
    const path = f.path ?? ''
    if (path === prefix || path.startsWith(`${prefix}.`)) {
      const field = path.slice(prefix.length + 1)
      out.push(`${field !== '' ? `${field}: ` : ''}${f.message ?? f.code ?? 'invalid'}`)
    }
  }
  for (const v of p.violations ?? []) {
    const role = v.association?.role
    if (role === undefined) continue
    if (ownsRole(o, origins, role)) out.push(violationText(v))
  }
  return out
}

/** The role `credential.connection[<name>]` names this origin: by its stored name, else by its current name. */
function ownsRole(o: OriginDraft, origins: readonly OriginDraft[], role: string): boolean {
  if (o.storedName !== undefined && role === originCredentialRole(o.storedName)) return true
  const byStored = origins.some((x) => x.storedName !== undefined && role === originCredentialRole(x.storedName))
  return !byStored && role === originCredentialRole(o.name)
}

/** The origin's credential is locked for this principal (Admin relate, UI-37). */
function isLocked(o: OriginDraft, ctx: Ctx): boolean {
  if (ctx.canEditRelate) return false
  if (o.credential.adminRelate) return true
  const roles = (ctx.resource?.allowedActions.protectedAssociations ?? []).map((a) => a.role)
  return o.storedName !== undefined && roles.includes(originCredentialRole(o.storedName))
}

function OriginCredential({
  index,
  cred,
  locked,
  errors,
  ctx,
  onChange,
}: {
  index: number
  cred: CredentialDraft
  locked: boolean
  errors: readonly string[]
  ctx: Ctx
  onChange: (c: CredentialDraft) => void
}) {
  const group = useId()
  const inId = useId()
  const headerId = useId()
  const formatId = useId()
  const off = locked || !ctx.editable || (!ctx.isAdmin && cred.storedSecret)
  const choice = (use: boolean, label: string) => (
    <label className={`check${off ? ' disabled' : ''}`}>
      <input type="radio" name={group} checked={cred.use === use} disabled={off} onChange={() => onChange({ ...cred, use })} />{' '}
      {label}
    </label>
  )
  return (
    <div className="origin-credential" role="group" aria-label={`Origin ${index + 1} credential`}>
      <h5>Credential</h5>
      <p className="hint">{ORIGIN_CREDENTIAL_HINT}</p>
      <div className="slot-modes" role="radiogroup" aria-label={`Origin ${index + 1} credential choice`}>
        {choice(false, 'No credential')}
        {choice(true, 'Inject a credential')}
      </div>
      {cred.use && (
        <CredentialSlot
          value={cred.credential}
          onChange={(credential) => onChange({ ...cred, credential })}
          adminRelate={cred.adminRelate || locked}
          onAdminRelateChange={(adminRelate) => onChange({ ...cred, adminRelate })}
          canEditRelate={ctx.canEditRelate}
          isAdmin={ctx.isAdmin}
          credentials={ctx.lists.Credential ?? []}
          allowedTypes={null}
          originalName={cred.original}
          storedSecret={cred.storedSecret}
          disabled={!ctx.editable}
        >
          <Row label="Sent in" htmlFor={inId}>
            <select id={inId} value={cred.location} onChange={(e) => onChange({ ...cred, location: e.target.value as Location })}>
              <option value="header">Request header</option>
              <option value="query">Query parameter</option>
            </select>
          </Row>
          <Row label={cred.location === 'query' ? 'Parameter name' : 'Header name'} htmlFor={headerId}>
            <input
              id={headerId}
              type="text"
              className="mono"
              placeholder={cred.location === 'query' ? 'api_key' : 'Authorization'}
              value={cred.headerName}
              onChange={(e) => onChange({ ...cred, headerName: e.target.value })}
            />
            {cred.location === 'query' && <p className="hint">{QUERY_HINT}</p>}
          </Row>
          {cred.location === 'header' && (
            <Row label="Format" htmlFor={formatId}>
              <input
                id={formatId}
                type="text"
                className="mono"
                placeholder="Bearer {{value}}"
                value={cred.format}
                onChange={(e) => onChange({ ...cred, format: e.target.value })}
              />
              <p className="hint">Sent as a request header. The format must end with exactly one {'{{value}}'}.</p>
            </Row>
          )}
        </CredentialSlot>
      )}
      {errors.length > 0 && (
        <div className="error" role="alert" aria-label={`Origin ${index + 1} credential errors`}>
          <ul>
            {errors.map((m, i) => (
              <li key={i}>{m}</li>
            ))}
          </ul>
        </div>
      )}
    </div>
  )
}

function OriginBox({
  origin,
  index,
  canRemove,
  locked,
  errors,
  ctx,
  onChange,
  onRemove,
}: {
  origin: OriginDraft
  index: number
  canRemove: boolean
  locked: boolean
  errors: readonly string[]
  ctx: Ctx
  onChange: (o: OriginDraft) => void
  onRemove: () => void
}) {
  const nameId = useId()
  const urlId = useId()
  const setRule = (i: number, r: RuleDraft) => onChange({ ...origin, rules: origin.rules.map((x, j) => (j === i ? r : x)) })
  const removeReason = locked ? REMOVE_LOCKED_REASON : secretHeld(origin, ctx) ? REMOVE_SECRET_REASON : undefined
  return (
    <div className="origin" role="group" aria-label={`Origin ${index + 1}`}>
      <div className="origin-head">
        <strong>Origin {index + 1}</strong>{' '}
        <button
          type="button"
          className="small danger"
          disabled={!canRemove || removeReason !== undefined}
          title={removeReason}
          onClick={onRemove}
        >
          Remove origin
        </button>
      </div>
      {(locked || (removeReason !== undefined && ctx.editable)) && <p className="hint">{removeReason}</p>}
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
      <OriginCredential
        index={index}
        cred={origin.credential}
        locked={locked}
        errors={errors}
        ctx={ctx}
        onChange={(credential) => onChange({ ...origin, credential })}
      />
    </div>
  )
}

export function ConnectionForm({ state, setState, ctx }: KindFormProps<'Connection', State>) {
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
            locked={isLocked(o, ctx)}
            errors={originErrors(ctx.error, state.origins, i)}
            ctx={ctx}
            onChange={(no) => setOrigin(i, no)}
            onRemove={() => setState({ ...state, origins: state.origins.filter((_, j) => j !== i) })}
          />
        ))}
        <button type="button" className="small" onClick={() => setState({ ...state, origins: [...state.origins, newOrigin()] })}>
          Add origin
        </button>
      </div>
    </>
  )
}
