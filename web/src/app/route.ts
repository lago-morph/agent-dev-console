// Hash routes: #/<Kind>, #/<Kind>/<name> and #/new/<Kind> (create; outside
// the kind's segment so that an object named `new` stays reachable). Hash routing keeps
// every screen under <externalPath>/ without server-side fallback routes.
import { useEffect, useState } from 'react'
import { isKind, type Kind } from '../api/kinds.ts'

export type Route =
  | { readonly page: 'list'; readonly kind: Kind }
  | { readonly page: 'new'; readonly kind: Kind }
  | { readonly page: 'object'; readonly kind: Kind; readonly name: string }

/** Parses a location hash; anything unknown shows the Workers list. */
export function parseRoute(hash: string): Route {
  const parts = hash
    .replace(/^#\/?/, '')
    .split('/')
    .filter((p) => p !== '')
    .map((p) => {
      try {
        return decodeURIComponent(p)
      } catch {
        return p
      }
    })
  const [first, second] = parts
  if (first === 'new' && second !== undefined && isKind(second)) return { page: 'new', kind: second }
  if (first === undefined || !isKind(first)) return { page: 'list', kind: 'Worker' }
  if (second === undefined) return { page: 'list', kind: first }
  return { page: 'object', kind: first, name: second }
}

export const hrefList = (kind: Kind): string => `#/${kind}`
export const hrefNew = (kind: Kind): string => `#/new/${kind}`
export const hrefObject = (kind: Kind, name: string): string => `#/${kind}/${encodeURIComponent(name)}`

/** The current route, updated on hashchange. */
export function useRoute(): Route {
  const [route, setRoute] = useState(() => parseRoute(window.location.hash))
  useEffect(() => {
    const on = () => setRoute(parseRoute(window.location.hash))
    window.addEventListener('hashchange', on)
    return () => window.removeEventListener('hashchange', on)
  }, [])
  return route
}
