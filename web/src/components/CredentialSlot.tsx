// Credential slot (UI-5, UI-37, FR-047, FR-048, 00 §19.2): a console
// Credential (picker of existing Credentials) or a Kubernetes Secret name +
// key, exactly one; no inline Credential creation. Ported from the prototype's
// credentialSlot (prototype/devconsole/src/client/widgets.ts).
import { useId, useState, type ReactNode } from 'react'
import type { Schemas } from '../api/client.ts'
import { mayConnect } from './flags.ts'
import { RestrictedInput } from './inputs.tsx'
import { AdminRelate } from './permissions.tsx'

export interface CredentialSlotValue {
  readonly credentialRef?: Schemas['NameRef']
  readonly secretRef?: Schemas['SecretKeyRef']
}

type Mode = 'credential' | 'secret'

export interface CredentialSlotProps {
  readonly value: CredentialSlotValue
  readonly onChange: (value: CredentialSlotValue) => void
  /** Admin relate on this credential relationship. */
  readonly adminRelate: boolean
  readonly onAdminRelateChange: (v: boolean) => void
  /** AllowedActions.editRelateFlags. */
  readonly canEditRelate: boolean
  readonly isAdmin: boolean
  /** Existing console Credentials (E3 credentials). */
  readonly credentials: readonly Schemas['CredentialResource'][]
  /** Credential types the slot accepts; null = any. */
  readonly allowedTypes: readonly Schemas['CredentialType'][] | null
  /** The Credential attached when the form was loaded (stays selectable with adminConnect). */
  readonly originalName?: string
  /** The containing object cannot be changed at all (adminEdit). */
  readonly disabled?: boolean
  /** Controls shown right of Admin relate while a console Credential is chosen (e.g. copy its value). */
  readonly beside?: ReactNode
  /** Extra how-it-is-sent fields, locked together with the slot (UI-37). */
  readonly children?: ReactNode
}

export function CredentialSlot(props: CredentialSlotProps) {
  const { value, onChange, adminRelate, canEditRelate, isAdmin, credentials, allowedTypes, originalName } = props
  const [mode, setMode] = useState<Mode>(
    value.secretRef !== undefined && value.credentialRef === undefined ? 'secret' : 'credential',
  )
  const group = useId()
  const locked = adminRelate && !canEditRelate
  const off = props.disabled === true || locked
  const current = value.credentialRef?.name ?? ''
  const shown = credentials.filter(
    (c) => allowedTypes === null || allowedTypes.includes(c.spec.type) || c.metadata.name === current,
  )
  const secret = value.secretRef ?? { name: '', key: '' }
  const setSecret = (s: { name: string; key: string }) =>
    onChange(s.name === '' && s.key === '' ? {} : { secretRef: s })

  const radio = (m: Mode, label: string) => (
    <label className={`check${off ? ' disabled' : ''}`}>
      <input
        type="radio"
        name={group}
        checked={mode === m}
        disabled={off}
        onChange={() => {
          // Switching clears the other choice (IT-UI-30).
          setMode(m)
          onChange({})
        }}
      />{' '}
      {label}
    </label>
  )

  return (
    <div className="slot" role="group" aria-label="Credential">
      <div className="slot-modes">
        {radio('credential', 'Console Credential')}
        {radio('secret', 'Kubernetes Secret')}
        <AdminRelate
          checked={adminRelate}
          canEdit={canEditRelate && props.disabled !== true}
          onChange={props.onAdminRelateChange}
        />
        {mode === 'credential' && props.beside}
      </div>
      {mode === 'credential' && (
        <div className="slot-part">
          <select
            aria-label="Console Credential"
            value={current}
            disabled={off}
            onChange={(e) => onChange(e.target.value === '' ? {} : { credentialRef: { name: e.target.value } })}
          >
            <option value="">— choose a Credential —</option>
            {shown.map((c) => {
              const name = c.metadata.name
              const connectable = mayConnect(isAdmin, c.flags) || name === originalName
              const wrongType = allowedTypes !== null && !allowedTypes.includes(c.spec.type)
              return (
                <option
                  key={name}
                  value={name}
                  disabled={!connectable}
                  aria-disabled={!connectable ? true : undefined}
                  title={connectable ? undefined : `Only an admin can attach Credential '${name}' (adminConnect).`}
                >
                  {`${name} (${c.spec.type})${connectable ? '' : ' — admin connect only'}${wrongType ? ' — wrong type' : ''}`}
                </option>
              )
            })}
          </select>
          {allowedTypes !== null && <p className="hint">Accepted types: {allowedTypes.join(', ')}</p>}
          {shown.length === 0 && (
            <p className="hint">No matching Credential exists yet; create one in the Credentials section.</p>
          )}
        </div>
      )}
      {mode === 'secret' && (
        <div className="slot-part">
          <RestrictedInput
            aria-label="Secret name"
            placeholder="Secret name"
            value={secret.name}
            allowed={/[a-z0-9.-]/}
            lowercase
            maxLength={253}
            disabled={off}
            onChange={(name) => setSecret({ ...secret, name })}
          />{' '}
          <RestrictedInput
            aria-label="Secret key"
            placeholder="key"
            value={secret.key}
            allowed={/[-._a-zA-Z0-9]/}
            maxLength={253}
            disabled={off}
            onChange={(key) => setSecret({ ...secret, key })}
          />
          <p className="hint">
            Secret name: lowercase letters, digits, &apos;-&apos; and &apos;.&apos;. Key: letters, digits, &apos;-&apos;,
            &apos;_&apos; and &apos;.&apos;. Not checked or looked up; the Secret must exist in the cluster.
          </p>
        </div>
      )}
      {props.children !== undefined && (
        <fieldset className="slot-part" disabled={off}>
          {props.children}
        </fieldset>
      )}
    </div>
  )
}
