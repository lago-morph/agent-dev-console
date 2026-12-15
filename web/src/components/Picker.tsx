// Picker for a Worker's references to Models, Connections, GitRepositories or
// Endpoints (UI-5, UI-6, UI-7; owner decision docs/00 §27 item 1): an
// "Add <kind>…" drop-down of the objects not yet attached (choosing one
// attaches it), and below it one row per attached object: its name as a link,
// kind-specific details, its description on one line (full text in the
// tooltip), its own Admin relate and a remove button.
import type { ReactNode } from 'react'
import type { Schemas } from '../api/client.ts'
import type { Kind } from '../api/kinds.ts'
import { hrefObject } from '../app/route.ts'
import { mayConnect } from './flags.ts'
import { AdminRelate } from './permissions.tsx'

export interface PickerItem {
  readonly name: string
  readonly description?: string
  readonly flags: Schemas['Flags']
  /** Kind-specific details shown after the name (e.g. an Endpoint's type and modes). */
  readonly extra?: ReactNode
}

type Ref = Schemas['WorkerRef']

export interface PickerProps {
  readonly kind: Kind
  readonly items: readonly PickerItem[]
  /** Attached references in order. */
  readonly selected: readonly Ref[]
  readonly onChange: (selected: Ref[]) => void
  readonly isAdmin: boolean
  /** AllowedActions.editRelateFlags. */
  readonly canEditRelate: boolean
  /** Names attached when the form was loaded: adminConnect does not block keeping them. */
  readonly original: ReadonlySet<string>
  /** The containing object cannot be changed at all (adminEdit). */
  readonly disabled?: boolean
}

const TRASH = '\u{1F5D1}\u{FE0F}'

/** Tooltip of an option a user may not attach (adminConnect). */
const adminConnectOnly = (kind: Kind, name: string) => `Only an admin can attach ${kind} '${name}' (adminConnect).`

const LOCKED_REMOVE = 'Locked by an admin (Admin relate): only an admin can remove this relationship.'

export function Picker({ kind, items, selected, onChange, isAdmin, canEditRelate, original, disabled = false }: PickerProps) {
  if (items.length === 0 && selected.length === 0) return <p className="hint">No {kind} exists yet.</p>
  const attached = new Set(selected.map((r) => r.name))
  const addable = items.filter((o) => !attached.has(o.name))
  const byName = new Map(items.map((o) => [o.name, o]))
  const addLabel = `Add ${kind}…`
  return (
    <div className="picker" role="group" aria-label={`${kind} picker`}>
      <select
        aria-label={addLabel}
        value=""
        disabled={disabled || addable.length === 0}
        onChange={(e) => {
          const name = e.target.value
          if (name !== '' && !attached.has(name)) onChange([...selected, { name }])
        }}
      >
        <option value="">{addable.length === 0 ? `— every ${kind} is attached —` : addLabel}</option>
        {addable.map((o) => {
          const connectable = mayConnect(isAdmin, o.flags) || original.has(o.name)
          return (
            <option
              key={o.name}
              value={o.name}
              disabled={!connectable}
              aria-disabled={!connectable ? true : undefined}
              title={connectable ? o.description : adminConnectOnly(kind, o.name)}
            >
              {o.name}
              {connectable ? '' : ' — admin connect only'}
            </option>
          )
        })}
      </select>
      {selected.length === 0 ? (
        <p className="hint">No {kind} attached.</p>
      ) : (
        <ul className="picked" aria-label={`Attached ${kind}`}>
          {selected.map((ref) => {
            const o = byName.get(ref.name)
            const locked = ref.adminRelate === true && !canEditRelate
            const description = o?.description ?? ''
            return (
              <li className="picker-row" key={ref.name} aria-label={ref.name}>
                <a className="mono" href={hrefObject(kind, ref.name)}>
                  {ref.name}
                </a>
                {o?.extra !== undefined && <span className="picker-extra">{o.extra}</span>}
                {o === undefined && <span className="badge warn">not found</span>}
                <span className="muted trunc" title={description !== '' ? description : undefined}>
                  {description}
                </span>
                <AdminRelate
                  checked={ref.adminRelate === true}
                  canEdit={canEditRelate && !disabled}
                  onChange={(v) =>
                    onChange(selected.map((r) => (r.name === ref.name ? { name: r.name, ...(v ? { adminRelate: true } : {}) } : r)))
                  }
                />
                {/* The reason sits on a wrapper too: some browsers show no tooltip on a disabled button. */}
                <span title={locked ? LOCKED_REMOVE : undefined}>
                  <button
                    type="button"
                    className="small icon danger"
                    aria-label={`Remove ${ref.name}`}
                    title={locked ? LOCKED_REMOVE : `Remove ${kind} '${ref.name}' from this Worker`}
                    disabled={disabled || locked}
                    onClick={() => onChange(selected.filter((r) => r.name !== ref.name))}
                  >
                    {TRASH}
                  </button>
                </span>
              </li>
            )
          })}
        </ul>
      )}
    </div>
  )
}
