// Console UI (docs/04 §3.1): sign-in state, shell, routing.
import { useCallback, useEffect, useState } from 'react'
import { useApiStatus } from './app/apiStatus.ts'
import { ErrorBox } from './app/ErrorBox.tsx'
import { useRoute, hrefList, type Route } from './app/route.ts'
import { loadSession, SessionContext, signOut, type SessionState } from './app/session.ts'
import { Shell } from './app/Shell.tsx'
import { SignIn } from './app/SignIn.tsx'
import { ThemeSwitch } from './app/ThemeSwitch.tsx'
import { UnreachableBanner } from './app/UnreachableBanner.tsx'
import { KIND_LABELS } from './api/kinds.ts'
import { ListPage } from './pages/ListPage.tsx'

function Page({ route }: { route: Route }) {
  switch (route.page) {
    case 'list':
      return <ListPage kind={route.kind} />
    case 'new':
    case 'object':
      // Object pages arrive with the object page frame (bead adc-pyt.3).
      return (
        <div>
          <p className="notice">This page is not available yet.</p>
          <a href={hrefList(route.kind)}>← {KIND_LABELS[route.kind]}</a>
        </div>
      )
  }
}

export default function App() {
  const route = useRoute()
  const { attempt } = useApiStatus()
  const [session, setSession] = useState<SessionState>({ state: 'loading' })
  const [reload, setReload] = useState(0)

  useEffect(() => {
    let live = true
    void loadSession().then((s) => {
      if (live) setSession(s)
    })
    return () => {
      live = false
    }
  }, [attempt, reload])

  const onSignOut = useCallback(() => {
    signOut().then(
      () => setSession({ state: 'signedOut' }),
      (error: unknown) => setSession({ state: 'failed', error }),
    )
  }, [])

  let body
  switch (session.state) {
    case 'loading':
      body = (
        <>
          <div className="signin-top">
            <ThemeSwitch />
          </div>
          <p className="muted content">Loading…</p>
        </>
      )
      break
    case 'signedOut':
      body = <SignIn />
      break
    case 'failed':
      body = (
        <>
          <div className="signin-top">
            <ThemeSwitch />
          </div>
          <div className="content">
            <ErrorBox error={session.error} onRetry={() => setReload((n) => n + 1)} />
          </div>
        </>
      )
      break
    case 'ready':
      body = (
        <SessionContext.Provider value={session.session}>
          <Shell current={route.kind} onSignOut={onSignOut}>
            <Page route={route} />
          </Shell>
        </SessionContext.Provider>
      )
  }
  return (
    <>
      <UnreachableBanner />
      {body}
    </>
  )
}
