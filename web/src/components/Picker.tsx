// Picker for a Worker's references to Models, Connections, GitRepositories or
// Endpoints (UI-5, UI-6): one row per object; ticking attaches it; each
// attached object has its own Admin relate. Ported from the prototype's refPicker.
import type { ReactNode } from 'react'
import type { Schemas } from '../api/client.ts'
import type { Kind } from '../api/kinds.ts'
import { hrefObject } from '../app/route.ts'
import { mayConnect } from './flags.ts'
import { Checkbox } from './inputs.tsx'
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

export function Picker({ kind, items, selected, onChange, isAdmin, canEditRelate, original, disabled = false }: PickerProps) {
  if (items.length === 0) return <p className="hint">No {kind} exists yet.</p>
  return (
    <div className="picker" role="group" aria-label={`${kind} picker`}>
      {items.map((o) => {
        const ref = selected.find((r) => r.name === o.name)
        const connectable = mayConnect(isAdmin, o.flags) || original.has(o.name)
        const locked = ref !== undefined && ref.adminRelate === true && !canEditRelate
        const unavailable = ref === undefined && !connectable
        return (
          <div className="picker-row" key={o.name}>
            <Checkbox
              checked={ref !== undefined}
              disabled={disabled || locked || unavailable}
              labelClassName={unavailable ? 'unavailable' : undefined}
              title={unavailable ? `Only an admin can attach ${kind} '${o.name}' (adminConnect).` : undefined}
              aria-label={o.name}
              onChange={(on) => {
                if (on && ref === undefined) onChange([...selected, { name: o.name }])
                if (!on && ref !== undefined) onChange(selected.filter((r) => r.name !== o.name))
              }}
            >
              <a className="mono" href={hrefObject(kind, o.name)}>
                {o.name}
              </a>
              {o.description !== undefined && o.description !== '' && <span className="muted"> — {o.description}</span>}
              {o.extra !== undefined && <> {o.extra}</>}
              {unavailable && (
                <>
                  {' '}
                  <span className="badge">admin connect only</span>
                </>
              )}
            </Checkbox>
            {ref !== undefined && (
              <AdminRelate
                checked={ref.adminRelate === true}
                canEdit={canEditRelate && !disabled}
                onChange={(v) =>
                  onChange(selected.map((r) => (r.name === o.name ? { name: r.name, ...(v ? { adminRelate: true } : {}) } : r)))
                }
              />
            )}
          </div>
        )
      })}
    </div>
  )
}
