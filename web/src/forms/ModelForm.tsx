// Model form (UI-19, FR-050, FR-056, 00 §19.3 A-30, §19.4, §20.19, §21.7):
// provider and model from E45, API endpoint (https only), credential
// (required, FR-048) and one input per provider field. Ported from
// prototype/devconsole/src/client/forms/model.ts.
import { useId } from 'react'
import type { Schemas } from '../api/client.ts'
import { CredentialSlot, type CredentialSlotValue } from '../components/CredentialSlot.tsx'
import { Row, UrlField } from '../components/inputs.tsx'
import type { KindFormProps } from '../pages/kindModule.ts'
import { defaultText, initialFieldText, MODEL_CREDENTIAL_TYPES, providersOf } from './modelFields.ts'

type Def = Schemas['ModelFieldDef']

export interface State {
  readonly provider: Schemas['ProviderName']
  readonly modelId: string
  readonly baseUrl: string | undefined
  readonly credential: CredentialSlotValue
  readonly credentialAdminRelate: boolean
  /** Field values as typed. */
  readonly fields: Record<string, string>
  /** Field definitions of the provider (E45). */
  readonly defs: readonly Def[]
}

function FieldInput({ def, value, onChange, id }: { def: Def; value: string; onChange: (v: string) => void; id: string }) {
  const unset = `unset${def.default === undefined ? '' : ` (default ${defaultText(def)})`}`
  const placeholder = def.required === true ? undefined : defaultText(def) || undefined
  switch (def.type) {
    case 'boolean':
      return (
        <select id={id} value={value} onChange={(e) => onChange(e.target.value)}>
          {def.required !== true && <option value="">{unset}</option>}
          <option value="true">true</option>
          <option value="false">false</option>
        </select>
      )
    case 'enum':
      return (
        <select id={id} value={value} onChange={(e) => onChange(e.target.value)}>
          {def.required !== true && <option value="">{unset}</option>}
          {(def.values ?? []).map((v) => (
            <option key={v} value={v}>
              {v}
            </option>
          ))}
        </select>
      )
    case 'json':
      return (
        <textarea
          id={id}
          className="mono"
          rows={2}
          placeholder={placeholder ?? '{"key": "value"}'}
          required={def.required === true}
          value={value}
          onChange={(e) => onChange(e.target.value)}
        />
      )
    default:
      return (
        <input
          id={id}
          type={def.type === 'integer' ? 'number' : 'text'}
          step={def.type === 'integer' ? 1 : undefined}
          inputMode={def.type === 'decimal' ? 'decimal' : undefined}
          placeholder={placeholder}
          required={def.required === true}
          value={value}
          onChange={(e) => onChange(e.target.value)}
        />
      )
  }
}

function FieldRow({ def, state, setState }: { def: Def; state: State; setState: (s: State) => void }) {
  const id = useId()
  return (
    <Row label={def.name} required={def.required === true} htmlFor={id}>
      <FieldInput
        id={id}
        def={def}
        value={state.fields[def.name] ?? ''}
        onChange={(v) => setState({ ...state, fields: { ...state.fields, [def.name]: v } })}
      />
      <span className="muted small-text type-note">{def.type}</span>
    </Row>
  )
}

export function ModelForm({ state, setState, ctx }: KindFormProps<'Model', State>) {
  const providerId = useId()
  const modelId = useId()
  const urlId = useId()
  const providers = providersOf(ctx.extra)
  const provider = providers.find((p) => p.name === state.provider)
  const models = provider?.models ?? []
  const ids = models.includes(state.modelId) || state.modelId === '' ? models : [...models, state.modelId]
  const original = (ctx.resource?.spec.credentialRef?.name) ?? undefined
  return (
    <>
      <Row label="Provider" required htmlFor={providerId}>
        <select
          id={providerId}
          value={state.provider}
          onChange={(e) => {
            const next = providers.find((p) => p.name === e.target.value)
            if (next === undefined) return
            setState({
              ...state,
              provider: next.name,
              modelId: next.models[0] ?? '',
              fields: initialFieldText(next.fields, undefined),
              defs: next.fields,
            })
          }}
        >
          {providers.map((p) => (
            <option key={p.name} value={p.name}>
              {p.name}
            </option>
          ))}
          {provider === undefined && <option value={state.provider}>{state.provider} (not available)</option>}
        </select>
      </Row>
      <Row label="Model" required htmlFor={modelId}>
        <select id={modelId} className="mono" value={state.modelId} onChange={(e) => setState({ ...state, modelId: e.target.value })}>
          {ids.map((m) => (
            <option key={m} value={m}>
              {models.includes(m) ? m : `${m} (not available)`}
            </option>
          ))}
        </select>
      </Row>
      <Row label="API endpoint" required htmlFor={urlId}>
        <UrlField
          id={urlId}
          className="wide"
          required
          placeholder="host and path, e.g. api.anthropic.com"
          value={state.baseUrl}
          onChange={(baseUrl) => setState({ ...state, baseUrl })}
        />
      </Row>
      <Row label="Credential" required>
        <CredentialSlot
          value={state.credential}
          onChange={(credential) => setState({ ...state, credential })}
          adminRelate={state.credentialAdminRelate}
          onAdminRelateChange={(credentialAdminRelate) => setState({ ...state, credentialAdminRelate })}
          canEditRelate={ctx.canEditRelate}
          isAdmin={ctx.isAdmin}
          credentials={ctx.lists.Credential ?? []}
          allowedTypes={MODEL_CREDENTIAL_TYPES}
          originalName={original}
          storedSecret={ctx.resource?.spec.secretRef !== undefined}
          disabled={!ctx.editable}
        />
      </Row>
      {provider !== undefined && provider.fields.length > 0 && (
        <div className="provider-fields">
          <h4>{provider.name} settings</h4>
          <p className="hint">Empty fields are not stored; the provider decides. The placeholder shows the default.</p>
          {provider.fields.map((d) => (
            <FieldRow key={d.name} def={d} state={state} setState={setState} />
          ))}
        </div>
      )}
    </>
  )
}
