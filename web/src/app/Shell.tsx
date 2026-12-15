// Page frame of every signed-in screen: header with identity, role and the
// dark-mode switch; navigation (UI-1); content. Ported from the prototype's
// header/nav (prototype/devconsole/src/client/main.ts) without its simulation controls.
import { useState, type ReactNode } from 'react'
import { KIND_LABELS, NAV_KINDS, type Kind } from '../api/kinds.ts'
import { actingAsUser, setActingAsUser } from './actAs.ts'
import { hrefList } from './route.ts'
import { useSession } from './session.ts'
import { ThemeSwitch } from './ThemeSwitch.tsx'

/**
 * The "Act as user" switch (UI-55), shown to admins only. Changing it
 * remembers the choice and calls onChange, which re-reads the session and
 * the page so that everything is decided with the new role.
 */
function ActAsSwitch({ onChange }: { onChange: () => void }) {
  const [on, setOn] = useState(actingAsUser)
  return (
    <label className="theme-switch">
      <input
        type="checkbox"
        role="switch"
        checked={on}
        onChange={(e) => {
          setOn(e.target.checked)
          setActingAsUser(e.target.checked)
          onChange()
        }}
      />
      Act as user
    </label>
  )
}

export function Header({ onSignOut, onActAsChange }: { onSignOut: () => void; onActAsChange: () => void }) {
  const { me } = useSession()
  const who = me.displayName !== undefined && me.displayName !== '' ? me.displayName : me.subject
  return (
    <header className="top">
      <div className="brand">
        <strong>Agent Developer Console</strong>
      </div>
      <div className="account">
        <ThemeSwitch />
        <span className="muted">
          Signed in as <span data-testid="identity">{who}</span>
        </span>
        {me.role === 'admin' && <ActAsSwitch onChange={onActAsChange} />}
        <span className="badge" data-testid="role">
          {me.actingAsUser ? 'user (acting)' : me.role}
        </span>
        <button type="button" className="small" onClick={onSignOut}>
          Sign out
        </button>
      </div>
    </header>
  )
}

export function Nav({ current }: { current: Kind }) {
  return (
    <nav className="side" aria-label="Sections">
      {NAV_KINDS.map((k) => (
        <a
          key={k}
          href={hrefList(k)}
          className={k === current ? 'active' : undefined}
          aria-current={k === current ? 'page' : undefined}
        >
          {KIND_LABELS[k]}
        </a>
      ))}
    </nav>
  )
}

export function Shell({
  current,
  onSignOut,
  onActAsChange,
  children,
}: {
  current: Kind
  onSignOut: () => void
  onActAsChange: () => void
  children: ReactNode
}) {
  return (
    <>
      <Header onSignOut={onSignOut} onActAsChange={onActAsChange} />
      <div className="layout">
        <Nav current={current} />
        <main className="content">{children}</main>
      </div>
    </>
  )
}
