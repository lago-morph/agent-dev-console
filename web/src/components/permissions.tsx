// Permission controls (UI-3, UI-6, 00 §20.1): the two object flags next to
// Save and the per-relationship "Admin relate" checkbox. Ported from
// prototype/devconsole/src/client/widgets.ts.
import type { Schemas } from '../api/client.ts'
import { Checkbox } from './inputs.tsx'

export const LOCK = '\u{1F512}'

type Flags = Schemas['Flags']

export interface PermissionCheckboxesProps {
  readonly flags: Flags
  readonly onChange: (flags: Flags) => void
  /** Only an admin may change the flags (AllowedActions.changeFlags; on create: role admin). */
  readonly canChange: boolean
  /**
   * Show "Admin connect" (default true). Hidden on Workers: nothing attaches
   * a Worker, so the flag has no effect (00 §27). The stored value is kept.
   */
  readonly showConnect?: boolean
}

/**
 * "Admin edit" and "Admin connect" (UI-3): enabled for admins; for users
 * greyed out, showing the current state and the reason as text (IT-UI-01).
 */
export function PermissionCheckboxes({ flags, onChange, canChange, showConnect = true }: PermissionCheckboxesProps) {
  const reason = 'Only an admin can change the permission flags.'
  return (
    <div className="flags" role="group" aria-label="Permissions">
      <Checkbox
        checked={flags.adminEdit}
        disabled={!canChange}
        title={canChange ? 'Only an admin can edit or delete the object.' : reason}
        onChange={(v) => onChange({ ...flags, adminEdit: v })}
      >
        Admin edit
      </Checkbox>
      {showConnect && (
        <Checkbox
          checked={flags.adminConnect}
          disabled={!canChange}
          title={canChange ? 'Only an admin can add the object to a containing object.' : reason}
          onChange={(v) => onChange({ ...flags, adminConnect: v })}
        >
          Admin connect
        </Checkbox>
      )}
      {!canChange && <span className="hint flags-reason">{reason}</span>}
    </div>
  )
}

export interface AdminRelateProps {
  readonly checked: boolean
  readonly onChange: (checked: boolean) => void
  /** The principal may set and clear Admin relate (AllowedActions.editRelateFlags; admins). */
  readonly canEdit: boolean
}

/**
 * The "Admin relate" checkbox of one relationship (UI-6): admins tick or
 * clear it; users see it greyed out, with a lock when it is set.
 */
export function AdminRelate({ checked, onChange, canEdit }: AdminRelateProps) {
  const locked = checked && !canEdit
  const title = canEdit
    ? 'When set, a user cannot change or remove this relationship.'
    : locked
      ? 'Set by an admin: only an admin can change or remove this relationship.'
      : 'Only an admin can set Admin relate.'
  return (
    <Checkbox checked={checked} disabled={!canEdit} onChange={onChange} labelClassName="relate" title={title}>
      {locked && (
        <span className="lock" role="img" aria-label="locked">
          {LOCK}
        </span>
      )}
      {locked && ' '}
      Admin relate
    </Checkbox>
  )
}
