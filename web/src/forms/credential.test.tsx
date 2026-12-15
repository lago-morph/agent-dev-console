import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { Schemas } from '../api/client.ts'
import { renderAt } from '../test/render.tsx'
import { alice, allowAll, api, bob, metadata, ok, server, signedIn } from '../test/server.ts'

const SECRET = 'stored-secret-value'

function cred(actions: Partial<Schemas['AllowedActions']> = {}): Schemas['CredentialResource'] {
  return {
    kind: 'Credential',
    metadata: metadata('gh-token'),
    flags: { adminEdit: true, adminConnect: false },
    spec: { type: 'bearer-token', valueVersion: 3 },
    allowedActions: { ...allowAll, displayValue: true, writeValue: true, ...actions },
  }
}

interface Call {
  method: string
  path: string
  base: string | null
  body: unknown
}

function serve(me: Schemas['Me'], obj: Schemas['CredentialResource']) {
  const calls: Call[] = []
  const rec = async (request: Request) => {
    const t = await request.text()
    calls.push({
      method: request.method,
      path: new URL(request.url).pathname,
      base: request.headers.get('X-ADC-Base-Commit'),
      body: t === '' ? null : JSON.parse(t),
    })
  }
  server.use(
    ...signedIn(me),
    http.get(api('/api/v1/credentials'), () => ok({ items: [obj], commit: 'c1' })),
    http.get(api('/api/v1/credentials/:name'), () => HttpResponse.json(obj, { headers: { 'X-ADC-Commit': 'c1' } })),
    http.get(api('/api/v1/credentials/:name/referrers'), () => ok({ referrers: [] })),
    http.post(api('/api/v1/credentials/:name/value\\:display'), async ({ request }) => {
      await rec(request)
      return ok({ value: SECRET })
    }),
    http.put(api('/api/v1/credentials/:name/value'), async ({ request }) => {
      await rec(request)
      return HttpResponse.json({ valueVersion: 4 }, { headers: { 'X-ADC-Commit': 'c9' } })
    }),
    http.post(api('/api/v1/credentials'), async ({ request }) => {
      await rec(request)
      return HttpResponse.json(obj, { status: 201 })
    }),
    http.delete(api('/api/v1/credentials/:name'), async ({ request }) => {
      await rec(request)
      return new HttpResponse(null, { status: 200 })
    }),
  )
  return calls
}

afterEach(() => vi.restoreAllMocks())

const valueBox = () => screen.getByRole('textbox', { name: /^Value/ }) as HTMLInputElement

describe('Credential form', () => {
  it('Generate fills whsec_ + base64 of 32 bytes in the browser, editable, no request (IT-UI-31)', async () => {
    const calls = serve(alice, cred())
    let requests = 0
    renderAt('#/new/Credential')
    await screen.findByRole('textbox', { name: /^Value/ })
    server.events.on('request:start', () => {
      requests++
    })
    await userEvent.click(screen.getByRole('button', { name: 'Generate' }))
    expect(valueBox().value).toMatch(/^whsec_[A-Za-z0-9+/]{43}=$/)
    expect(atob(valueBox().value.slice(6))).toHaveLength(32)
    expect(requests).toBe(0)
    server.events.removeAllListeners()
    await userEvent.type(valueBox(), 'x')
    expect(valueBox().value).toMatch(/x$/)
    expect(calls).toEqual([])
  })

  it('creates with the typed value in the create request', async () => {
    const calls = serve(alice, cred())
    renderAt('#/new/Credential')
    await userEvent.type(await screen.findByRole('textbox', { name: /^Name/ }), 'gh-token')
    await userEvent.selectOptions(screen.getByRole('combobox', { name: 'Type *' }), 'bearer-token')
    await userEvent.type(valueBox(), 'typed-value')
    await userEvent.click(screen.getByRole('button', { name: 'Create' }))
    await waitFor(() => expect(calls).toHaveLength(1))
    expect(calls[0]).toEqual({
      method: 'POST',
      path: '/api/v1/credentials',
      base: 'c1',
      body: {
        metadata: { name: 'gh-token' },
        flags: { adminEdit: true, adminConnect: false },
        spec: { type: 'bearer-token' },
        value: { data: 'typed-value' },
      },
    })
  })

  it('a permitted user displays the stored value at any time and sets a new one (IT-UI-10)', async () => {
    const calls = serve(alice, cred())
    renderAt('#/Credential/gh-token')
    await screen.findByRole('textbox', { name: /^Value/ })
    expect(valueBox().value).toBe('')
    expect((screen.getByRole('combobox', { name: 'Type *' }) as HTMLSelectElement).disabled).toBe(true)
    await userEvent.click(screen.getByRole('button', { name: 'Display' }))
    await waitFor(() => expect(valueBox().value).toBe(SECRET))
    await userEvent.clear(valueBox())
    await userEvent.type(valueBox(), 'new-value')
    await userEvent.click(screen.getByRole('button', { name: 'Save' }))
    expect(await screen.findByText("Credential 'gh-token' saved.")).toBeDefined()
    expect(calls.map((c) => [c.method, c.path, c.base, c.body])).toEqual([
      ['POST', '/api/v1/credentials/gh-token/value:display', null, null],
      ['PUT', '/api/v1/credentials/gh-token/value', 'c1', { data: 'new-value' }],
    ])
    // The value is gone after navigating and never shown on the list.
    expect(document.body.textContent).not.toContain('new-value')
    window.location.hash = '#/Credential'
    window.dispatchEvent(new HashChangeEvent('hashchange'))
    await screen.findByRole('table')
    expect(document.body.textContent).not.toContain(SECRET)
  })

  it('masks the value and offers no display or generate to a user not permitted to set it (IT-UI-10)', async () => {
    serve(bob, cred({ update: false, delete: false, changeFlags: false, editRelateFlags: false, displayValue: false, writeValue: false }))
    renderAt('#/Credential/gh-token')
    const v = await screen.findByRole('textbox', { name: 'Value' })
    expect((v as HTMLInputElement).value).toBe('••••••••')
    expect(screen.queryByRole('button', { name: 'Display' })).toBeNull()
    expect(screen.queryByRole('button', { name: 'Generate' })).toBeNull()
  })

  it('the delete confirmation says the value is deleted (IT-UI-34)', async () => {
    serve(alice, cred())
    const confirm = vi.spyOn(window, 'confirm').mockReturnValue(false)
    renderAt('#/Credential/gh-token')
    await userEvent.click(await screen.findByRole('button', { name: 'Delete' }))
    expect(confirm).toHaveBeenCalledWith("Delete Credential 'gh-token'? Only this object is removed. Its value is deleted as well.")
  })

  describe('Copy button (docs/00 §27 item 5)', () => {
    it('copies the stored value without showing it, with Copied feedback', async () => {
      const user = userEvent.setup()
      const calls = serve(alice, cred())
      const { container } = renderAt('#/Credential/gh-token')
      const button = await screen.findByRole('button', { name: 'Copy' })
      expect(button.title).toBe("Copy the value of Credential 'gh-token' to the clipboard (not shown)")
      expect(calls).toEqual([])
      await user.click(button)
      expect(await screen.findByText('Copied')).toBeDefined()
      expect(calls.map((c) => [c.method, c.path])).toEqual([['POST', '/api/v1/credentials/gh-token/value:display']])
      expect(await navigator.clipboard.readText()).toBe(SECRET)
      expect(valueBox().value).toBe('')
      expect(container.innerHTML).not.toContain(SECRET)
    })

    it('follows the Display rule: not offered without displayValue, nor on create', async () => {
      serve(alice, cred({ displayValue: false }))
      const { unmount } = renderAt('#/Credential/gh-token')
      await screen.findByRole('textbox', { name: /^Value/ })
      expect(screen.queryByRole('button', { name: 'Display' })).toBeNull()
      expect(screen.queryByRole('button', { name: 'Copy' })).toBeNull()
      unmount()
      renderAt('#/new/Credential')
      await screen.findByRole('textbox', { name: /^Value/ })
      expect(screen.queryByRole('button', { name: 'Copy' })).toBeNull()
    })
  })

  describe('Generate confirmation (docs/00 §27 item 6)', () => {
    it('asks before replacing a typed value; cancel leaves it unchanged, confirm replaces it', async () => {
      serve(alice, cred())
      const confirm = vi.spyOn(window, 'confirm').mockReturnValue(false)
      renderAt('#/new/Credential')
      await userEvent.type(await screen.findByRole('textbox', { name: /^Value/ }), 'typed')
      await userEvent.click(screen.getByRole('button', { name: 'Generate' }))
      expect(confirm).toHaveBeenCalledWith('Replace the current value with a generated one?')
      expect(valueBox().value).toBe('typed')
      confirm.mockReturnValue(true)
      await userEvent.click(screen.getByRole('button', { name: 'Generate' }))
      expect(confirm).toHaveBeenCalledTimes(2)
      expect(valueBox().value).toMatch(/^whsec_/)
    })

    it('does not ask on create while the field is empty', async () => {
      serve(alice, cred())
      const confirm = vi.spyOn(window, 'confirm')
      renderAt('#/new/Credential')
      await screen.findByRole('textbox', { name: /^Value/ })
      await userEvent.click(screen.getByRole('button', { name: 'Generate' }))
      expect(confirm).not.toHaveBeenCalled()
      expect(valueBox().value).toMatch(/^whsec_/)
    })

    it('counts the stored value of an existing Credential; cancel changes nothing', async () => {
      const calls = serve(alice, cred())
      const confirm = vi.spyOn(window, 'confirm').mockReturnValue(false)
      renderAt('#/Credential/gh-token')
      await screen.findByRole('textbox', { name: /^Value/ })
      expect(valueBox().value).toBe('')
      await userEvent.click(screen.getByRole('button', { name: 'Generate' }))
      expect(confirm).toHaveBeenCalledWith('Replace the current value with a generated one?')
      expect(valueBox().value).toBe('')
      expect(calls).toEqual([])
      confirm.mockReturnValue(true)
      await userEvent.click(screen.getByRole('button', { name: 'Generate' }))
      expect(valueBox().value).toMatch(/^whsec_/)
    })
  })

  it('has no Admin relate checkbox (UI-6)', async () => {
    serve(alice, cred())
    renderAt('#/Credential/gh-token')
    await screen.findByRole('textbox', { name: /^Value/ })
    expect(screen.queryByRole('checkbox', { name: /Admin relate/ })).toBeNull()
  })
})
