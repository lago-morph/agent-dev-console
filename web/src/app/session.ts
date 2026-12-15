// Sign-in state: the principal (E1) and the installation configuration (E2).
import { createContext, useContext } from 'react'
import { api, ApiError, call, type Config, type Me } from '../api/client.ts'

export interface Session {
  readonly me: Me
  readonly config: Config
  /** The role that decides what the UI offers: user while an admin acts as user (UI-55); me.role is the real role. */
  readonly role: Me['role']
}

export type SessionState =
  | { readonly state: 'loading' }
  | { readonly state: 'signedOut' }
  | { readonly state: 'ready'; readonly session: Session }
  | { readonly state: 'failed'; readonly error: unknown }

/** Loads /api/v1/me and /api/v1/config; a 401 means not signed in. */
export async function loadSession(): Promise<SessionState> {
  try {
    const [me, config] = await Promise.all([call(api.GET('/api/v1/me')), call(api.GET('/api/v1/config'))])
    const role = me.data.actingAsUser ? 'user' : me.data.role
    return { state: 'ready', session: { me: me.data, config: config.data, role } }
  } catch (error) {
    if (error instanceof ApiError && error.status === 401) return { state: 'signedOut' }
    return { state: 'failed', error }
  }
}

export const SessionContext = createContext<Session | null>(null)

export function useSession(): Session {
  const s = useContext(SessionContext)
  if (s === null) throw new Error('useSession outside a signed-in session')
  return s
}

/** URL that starts the OIDC login (E36), relative to the console. */
export const LOGIN_HREF = 'auth/login'

/** The login URL that returns to the current screen afterwards (E36 `returnTo`: path and hash route). */
export function loginHref(): string {
  const { pathname, hash } = window.location
  return `${LOGIN_HREF}?returnTo=${encodeURIComponent(pathname + hash)}`
}

/** Logs out (E36). */
export async function signOut(): Promise<void> {
  await call(api.POST('/auth/logout'))
}
