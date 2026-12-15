import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { describe, expect, it } from 'vitest'
import type { Schemas } from '../api/client.ts'
import { fill, renderAt } from '../test/render.tsx'
import { alice, allowAll, api, bob, metadata, ok, server, signedIn } from '../test/server.ts'
import { QUERY_HINT, RULES_NONE_HINT, RULES_SOME_HINT } from './ConnectionForm.tsx'
import { DESCRIPTION_HELP } from './connectionModel.ts'

const credentials: Schemas['CredentialResource'][] = [
  { kind: 'Credential', metadata: metadata('gh-token'), flags: { adminEdit: true, adminConnect: false }, spec: { type: 'bearer-token' }, allowedActions: allowAll },
]

const headerCred: Schemas['CredentialBinding'] = { credentialRef: { name: 'gh-token' }, in: 'header', name: 'Authorization', format: 'Bearer {{value}}' }
const queryCred: Schemas['CredentialBinding'] = { credentialRef: { name: 'gh-token' }, in: 'query', name: 'api_key', format: '{{value}}' }

function stored(adminRelate = false, credential = headerCred): Schemas['ConnectionResource'] {
  return {
    kind: 'Connection',
    metadata: metadata('github'),
    flags: { adminEdit: false, adminConnect: false },
    spec: {
      egress: {
        origins: [
          {
            name: 'api',
            origin: 'https://api.github.com',
            rules: [
              { id: 'r-1', path: '/repos/acme', methods: ['GET', 'HEAD'] },
              { id: 'r-2', path: '/rate_limit', methods: ['GET'] },
            ],
          },
        ],
      },
      credential: { ...credential, ...(adminRelate ? { adminRelate } : {}) },
    },
    allowedActions: { ...allowAll, editRelateFlags: false, changeFlags: false },
  }
}

function serve(me: Schemas['Me'], obj = stored()) {
  const bodies: { method: string; body: Record<string, unknown> }[] = []
  const rec = async (request: Request) => {
    bodies.push({ method: request.method, body: (await request.json()) as Record<string, unknown> })
  }
  server.use(
    ...signedIn(me),
    http.get(api('/api/v1/credentials'), () => ok({ items: credentials, commit: 'c1' })),
    http.get(api('/api/v1/connections'), () => ok({ items: [obj], commit: 'c1' })),
    http.get(api('/api/v1/connections/:name'), () => ok(obj)),
    http.get(api('/api/v1/connections/:name/referrers'), () => ok({ referrers: [] })),
    http.post(api('/api/v1/connections'), async ({ request }) => {
      await rec(request)
      return HttpResponse.json(obj, { status: 201 })
    }),
    http.put(api('/api/v1/connections/:name'), async ({ request }) => {
      await rec(request)
      return ok(obj)
    }),
  )
  return bodies
}

const origin = (n: number) => screen.getByRole('group', { name: `Origin ${n}` })

describe('Connection form (IT-UI-40)', () => {
  it('origins with optional rules and one credential; rule ids are sent, never shown', async () => {
    const bodies = serve(alice)
    const { container } = renderAt('#/new/Connection')
    fill((await screen.findAllByRole('textbox', { name: /^Name/ }))[0]!, 'echo')
    // Origin 1: api, two rules, the second removed.
    const o1 = within(origin(1))
    fill(o1.getByRole('textbox', { name: /^Name/ }), 'api')
    fill(o1.getByRole('textbox', { name: /^Origin/ }), 'https://api.example.com')
    expect(o1.getByText(RULES_NONE_HINT)).toBeDefined()
    fireEvent.click(o1.getByRole('button', { name: 'Add rule' }))
    expect(o1.getByText(RULES_SOME_HINT)).toBeDefined()
    const path1 = o1.getByRole('textbox', { name: 'Rule 1 path prefix' })
    fill(path1, '/repos/acme')
    fireEvent.click(within(o1.getByRole('group', { name: 'Rule 1 methods' })).getByRole('checkbox', { name: 'HEAD' }))
    fireEvent.click(o1.getByRole('button', { name: 'Add rule' }))
    const path2 = o1.getByRole('textbox', { name: 'Rule 2 path prefix' })
    fill(path2, '/rate_limit')
    fireEvent.click(o1.getAllByRole('button', { name: 'Remove rule' })[1]!)
    // A rule row has a path input and method checkboxes only.
    const ruleBox = o1.getByRole('group', { name: 'Rule 1 methods' }).closest('.rule') as HTMLElement
    expect(within(ruleBox).getAllByRole('textbox')).toHaveLength(1)
    expect(within(ruleBox).queryByRole('combobox')).toBeNull()
    expect(within(ruleBox).getAllByRole('checkbox')).toHaveLength(9)
    // Origin 2: hooks, a rule added and removed again.
    fireEvent.click(screen.getByRole('button', { name: 'Add origin' }))
    const o2 = within(origin(2))
    fill(o2.getByRole('textbox', { name: /^Name/ }), 'hooks')
    fill(o2.getByRole('textbox', { name: /^Origin/ }), 'hooks.example.com')
    fireEvent.click(o2.getByRole('button', { name: 'Add rule' }))
    fireEvent.click(o2.getByRole('button', { name: 'Remove rule' }))
    expect(o2.getByText(RULES_NONE_HINT)).toBeDefined()
    // Exactly one credential section, sent to every origin.
    const credSection = screen.getByRole('group', { name: 'Connection credential' })
    expect(screen.queryAllByRole('group', { name: 'Credential' })).toHaveLength(0)
    expect(within(credSection).getByText(/Sent on every request to every origin/)).toBeDefined()
    fireEvent.click(within(credSection).getByRole('checkbox', { name: 'Inject a credential' }))
    expect(screen.getAllByRole('group', { name: 'Credential' })).toHaveLength(1)
    fireEvent.change(screen.getByRole('combobox', { name: 'Console Credential' }), { target: { value: 'gh-token' } })
    const html = container.innerHTML
    fireEvent.click(screen.getByRole('button', { name: 'Create' }))
    await waitFor(() => expect(bodies).toHaveLength(1))
    const spec = bodies[0]!.body.spec as Schemas['ConnectionSpec']
    const rules = spec.egress.origins[0]!.rules!
    expect(rules).toHaveLength(1)
    expect(rules[0]).toEqual({ id: expect.stringMatching(/^[a-z0-9]([-a-z0-9]*[a-z0-9])?$/) as unknown, path: '/repos/acme', methods: ['GET', 'HEAD'] })
    // No rule id anywhere on screen.
    expect(html).not.toContain(rules[0]!.id!)
    expect(spec).toEqual({
      egress: {
        origins: [
          { name: 'api', origin: 'https://api.example.com', rules },
          { name: 'hooks', origin: 'https://hooks.example.com', rules: [] },
        ],
      },
      credential: { credentialRef: { name: 'gh-token' }, in: 'header', name: 'Authorization', format: 'Bearer {{value}}' },
    })
  })

  it('an edit sends the stored rule ids back unchanged', async () => {
    const bodies = serve(alice)
    const { container } = renderAt('#/Connection/github')
    const path = await screen.findByRole('textbox', { name: 'Rule 2 path prefix' })
    expect(container.innerHTML).not.toContain('r-1')
    expect(container.innerHTML).not.toContain('r-2')
    await userEvent.type(path, '/core')
    await userEvent.click(screen.getByRole('button', { name: 'Save' }))
    await waitFor(() => expect(bodies).toHaveLength(1))
    const spec = bodies[0]!.body.spec as Schemas['ConnectionSpec']
    expect(spec.egress.origins[0]!.rules).toEqual([
      { id: 'r-1', path: '/repos/acme', methods: ['GET', 'HEAD'] },
      { id: 'r-2', path: '/rate_limit/core', methods: ['GET'] },
    ])
  })

  it('Admin relate locks the credential block for a user, not the origins or rules (UI-37)', async () => {
    serve(bob, stored(true))
    renderAt('#/Connection/github')
    const credSection = await screen.findByRole('group', { name: 'Connection credential' })
    expect((within(credSection).getByRole('checkbox', { name: 'Inject a credential' }) as HTMLInputElement).disabled).toBe(true)
    expect(screen.getByRole('combobox', { name: 'Console Credential' }).matches(':disabled')).toBe(true)
    expect(screen.getByRole('textbox', { name: 'Header name' }).matches(':disabled')).toBe(true)
    expect(within(credSection).getByRole('img', { name: 'locked' })).toBeDefined()
    expect(screen.getByRole('textbox', { name: 'Rule 1 path prefix' }).matches(':disabled')).toBe(false)
    expect((within(origin(1)).getByRole('textbox', { name: /^Origin/ }) as HTMLInputElement).disabled).toBe(false)
    expect(screen.getByRole('button', { name: 'Add origin' }).matches(':disabled')).toBe(false)
  })

  it('credential sent in a header (with format) or a query parameter (format fixed to {{value}}) (A-56)', async () => {
    const bodies = serve(alice)
    renderAt('#/Connection/github')
    const where = await screen.findByRole('combobox', { name: 'Sent in' })
    expect((where as HTMLSelectElement).value).toBe('header')
    expect(screen.getByRole('textbox', { name: 'Format' })).toBeDefined()
    expect(screen.queryByText(QUERY_HINT)).toBeNull()
    await userEvent.selectOptions(where, 'query')
    expect(screen.queryByRole('textbox', { name: 'Format' })).toBeNull()
    expect(screen.getByText(QUERY_HINT)).toBeDefined()
    const name = screen.getByRole('textbox', { name: 'Parameter name' })
    await userEvent.clear(name)
    await userEvent.type(name, 'api_key')
    await userEvent.click(screen.getByRole('button', { name: 'Save' }))
    await waitFor(() => expect(bodies).toHaveLength(1))
    expect((bodies[0]!.body.spec as Schemas['ConnectionSpec']).credential).toEqual(queryCred)
  })

  it('an existing in: query Connection round-trips unchanged', async () => {
    const bodies = serve(alice, stored(false, queryCred))
    renderAt('#/Connection/github')
    const where = await screen.findByRole('combobox', { name: 'Sent in' })
    expect((where as HTMLSelectElement).value).toBe('query')
    expect((screen.getByRole('textbox', { name: 'Parameter name' }) as HTMLInputElement).value).toBe('api_key')
    await userEvent.type(screen.getByRole('textbox', { name: 'Rule 2 path prefix' }), '/core')
    await userEvent.click(screen.getByRole('button', { name: 'Save' }))
    await waitFor(() => expect(bodies).toHaveLength(1))
    expect((bodies[0]!.body.spec as Schemas['ConnectionSpec']).credential).toEqual(queryCred)
  })

  it('Description has the helper text: it goes into the agent system prompt, no credentials (owner decision 2026-12-15)', async () => {
    serve(alice)
    renderAt('#/new/Connection')
    const desc = await screen.findByRole('textbox', { name: 'Description' })
    expect(DESCRIPTION_HELP).toMatch(/system prompt/)
    expect(DESCRIPTION_HELP).toMatch(/Do not put credentials here/)
    expect(desc.getAttribute('aria-describedby')).not.toBeNull()
    expect(document.getElementById(desc.getAttribute('aria-describedby')!)!.textContent).toBe(DESCRIPTION_HELP)
  })
})
