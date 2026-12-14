import { render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { describe, expect, it } from 'vitest'
import App from '../App.tsx'
import { alice, api, bob, config, emptyLists, problem, server, signedIn } from '../test/server.ts'

describe('shell (UI-1)', () => {
  it('shows the seven sections in order and the signed-in identity and role', async () => {
    server.use(...signedIn(alice), ...emptyLists)
    render(<App />)
    const nav = await screen.findByRole('navigation', { name: 'Sections' })
    expect(within(nav).getAllByRole('link').map((a) => a.textContent)).toEqual([
      'Workers',
      'Prompts',
      'Models',
      'Connections',
      'Endpoints',
      'GitRepositories',
      'Credentials',
    ])
    expect(screen.getByTestId('identity').textContent).toBe('Alice')
    expect(screen.getByTestId('role').textContent).toBe('admin')
    expect(screen.getByRole('switch', { name: 'Dark mode' })).toBeDefined()
  })

  it('shows the subject when there is no display name, and the user role', async () => {
    server.use(...signedIn(bob), ...emptyLists)
    render(<App />)
    expect((await screen.findByTestId('identity')).textContent).toBe('bob')
    expect(screen.getByTestId('role').textContent).toBe('user')
  })

  it('navigates between sections by hash', async () => {
    server.use(...signedIn(alice), ...emptyLists)
    render(<App />)
    await screen.findByRole('heading', { name: 'Workers' })
    window.location.hash = '#/Credential'
    window.dispatchEvent(new HashChangeEvent('hashchange'))
    expect(await screen.findByRole('heading', { name: 'Credentials' })).toBeDefined()
    expect(screen.getByRole('link', { name: 'Credentials' }).getAttribute('aria-current')).toBe('page')
  })

  it('shows the sign-in screen with the dark-mode switch when not signed in (401)', async () => {
    server.use(
      http.get(api('/api/v1/me'), () => problem(401, 'unauthenticated')),
      http.get(api('/api/v1/config'), () => problem(401, 'unauthenticated')),
    )
    window.location.hash = '#/Model/opus'
    render(<App />)
    const link = await screen.findByRole('link', { name: 'Sign in' })
    // The login returns to the screen it started from (E36 returnTo).
    expect(link.getAttribute('href')).toBe('auth/login?returnTo=%2F%23%2FModel%2Fopus')
    expect(screen.getByRole('switch', { name: 'Dark mode' })).toBeDefined()
  })

  it('signs out through /auth/logout and shows the sign-in screen', async () => {
    let loggedOut = false
    server.use(
      ...signedIn(alice),
      ...emptyLists,
      http.post(api('/auth/logout'), () => {
        loggedOut = true
        return new HttpResponse(null, { status: 204 })
      }),
    )
    render(<App />)
    await userEvent.click(await screen.findByRole('button', { name: 'Sign out' }))
    expect(await screen.findByRole('link', { name: 'Sign in' })).toBeDefined()
    expect(loggedOut).toBe(true)
  })

  it('shows the global banner while the API is unreachable and recovers on retry', async () => {
    let up = false
    server.use(
      http.get(api('/api/v1/me'), () => (up ? HttpResponse.json(alice) : HttpResponse.error())),
      http.get(api('/api/v1/config'), () => (up ? HttpResponse.json(config()) : HttpResponse.error())),
      ...emptyLists,
    )
    render(<App />)
    expect((await screen.findByRole('status')).textContent).toContain('The console API is unreachable')
    up = true
    await userEvent.click(screen.getByRole('button', { name: 'Retry now' }))
    await screen.findByRole('heading', { name: 'Workers' })
    await waitFor(() => expect(screen.queryByRole('status')).toBeNull())
  })
})
