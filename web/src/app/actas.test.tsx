import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http } from 'msw'
import { describe, expect, it } from 'vitest'
import { ACT_AS_KEY } from './actAs.ts'
import { alice, api, bob, COMMIT, config, ok, server } from '../test/server.ts'
import { renderAt } from '../test/render.tsx'

// The server side of X-ADC-Act-As: an admin's header is honoured in /me;
// every request's header is recorded.
function actAsServer(me: typeof alice) {
  const seen: Array<{ path: string; actAs: string | null }> = []
  const record = (request: Request) =>
    seen.push({ path: new URL(request.url).pathname, actAs: request.headers.get('X-ADC-Act-As') })
  server.use(
    http.get(api('/api/v1/me'), ({ request }) => {
      record(request)
      return ok({ ...me, actingAsUser: me.role === 'admin' && request.headers.get('X-ADC-Act-As') === 'user' })
    }),
    http.get(api('/api/v1/config'), ({ request }) => {
      record(request)
      return ok(config())
    }),
    http.get(api('/api/v1/models'), ({ request }) => {
      record(request)
      return ok({ items: [], commit: COMMIT })
    }),
  )
  return seen
}

describe('act as user (UI-55)', () => {
  it('is not offered to a user', async () => {
    actAsServer(bob)
    renderAt('#/Model')
    await screen.findByRole('heading', { name: 'Models' })
    expect(screen.queryByRole('switch', { name: 'Act as user' })).toBeNull()
    expect(screen.getByTestId('role').textContent).toBe('user')
  })

  it('switches an admin to user permissions: header on every call, badge, re-read screens, remembered', async () => {
    const seen = actAsServer(alice)
    renderAt('#/Model')
    await screen.findByRole('link', { name: 'New Model' })
    await waitFor(() => expect(seen.map((s) => s.path)).toContain('/api/v1/models'))
    expect(screen.getByTestId('role').textContent).toBe('admin')
    expect(seen.every((s) => s.actAs === null)).toBe(true)

    const before = seen.length
    await userEvent.click(screen.getByRole('switch', { name: 'Act as user' }))
    await waitFor(() => expect(screen.getByTestId('role').textContent).toBe('user (acting)'))
    // The page and the session are read again, all with the header.
    const after = seen.slice(before)
    expect(after.map((s) => s.path).sort()).toEqual(['/api/v1/config', '/api/v1/me', '/api/v1/models'])
    expect(after.every((s) => s.actAs === 'user')).toBe(true)
    // Decided as for a user: Models are admin-only to create.
    expect(await screen.findByText('Only an admin can create a Model.')).toBeDefined()
    expect(screen.queryByRole('link', { name: 'New Model' })).toBeNull()
    expect(window.localStorage.getItem(ACT_AS_KEY)).toBe('true')

    // Off again: no header, admin again.
    await userEvent.click(screen.getByRole('switch', { name: 'Act as user' }))
    await waitFor(() => expect(screen.getByTestId('role').textContent).toBe('admin'))
    expect(await screen.findByRole('link', { name: 'New Model' })).toBeDefined()
    expect(seen[seen.length - 1].actAs).toBeNull()
    expect(window.localStorage.getItem(ACT_AS_KEY)).toBeNull()
  })

  it('starts switched on when the browser remembers it', async () => {
    window.localStorage.setItem(ACT_AS_KEY, 'true')
    actAsServer(alice)
    renderAt('#/Model')
    await waitFor(() => expect(screen.getByTestId('role').textContent).toBe('user (acting)'))
    expect((screen.getByRole('switch', { name: 'Act as user' }) as HTMLInputElement).checked).toBe(true)
  })
})
