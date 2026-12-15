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
import { ObjectPage } from './pages/ObjectPage.tsx'
import { KIND_MODULES } from './pages/registry.ts'
import { setFlash } from './app/flash.ts'

function Page({ route, go }: { route: Route; go: (hash: string, flash: string) => void }) {
  switch (route.page) {
    case 'list':
      return <ListPage kind={route.kind} />
    case 'new':
    case 'object': {
      const module = KIND_MODULES[route.kind]
      if (module !== undefined) {
        return (
          <ObjectPage kind={route.kind} name={route.page === 'new' ? null : route.name} module={module} go={go} />
        )
      }
      // The kind's form arrives with its own bead (adc-pyt.4 … adc-pyt.8).
      return (
        <div>
          <p className="notice">This page is not available yet.</p>
          <a href={hrefList(route.kind)}>← {KIND_LABELS[route.kind]}</a>
        </div>
      )
    }
  }
}

export default function App() {
  const route = useRoute()
  const { attempt } = useApiStatus()
  const [session, setSession] = useState<SessionState>({ state: 'loading' })
  const [reload, setReload] = useState(0)
  // Bumped to remount the page when a save returns to the same route.
  const [pageKey, setPageKey] = useState(0)
  const go = useCallback((hash: string, flash: string) => {
    setFlash(flash)
    if (window.location.hash === hash) setPageKey((n) => n + 1)
    else window.location.hash = hash
  }, [])

  useEffect(() => {
    let live = true
    void loadSession().then((s) => {
      if (live) setSession(s)
    })
    return () => {
      live = false
    }
  }, [attempt, reload])

  // UI-55: re-read the session (/me) and remount the page so that every
  // screen fetches again with or without X-ADC-Act-As.
  const onActAsChange = useCallback(() => {
    setReload((n) => n + 1)
    setPageKey((n) => n + 1)
  }, [])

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
          <Shell current={route.kind} onSignOut={onSignOut} onActAsChange={onActAsChange}>
            <Page key={`${JSON.stringify(route)}/${pageKey}`} route={route} go={go} />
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
