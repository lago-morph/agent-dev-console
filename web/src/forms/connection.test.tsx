import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { describe, expect, it } from 'vitest'
import type { Schemas } from '../api/client.ts'
import { fill, renderAt } from '../test/render.tsx'
import { alice, allowAll, api, bob, metadata, ok, problem, server, signedIn } from '../test/server.ts'
import { SECRET_ADMIN_ONLY, SECRET_HELD_ADMIN_ONLY } from '../components/CredentialSlot.tsx'
import { ORIGIN_CREDENTIAL_HINT, QUERY_HINT, REMOVE_LOCKED_REASON, REMOVE_SECRET_REASON, RULES_NONE_HINT, RULES_SOME_HINT } from './ConnectionForm.tsx'
import { DESCRIPTION_HELP } from './connectionModel.ts'

const credentials: Schemas['CredentialResource'][] = [
  { kind: 'Credential', metadata: metadata('gh-token'), flags: { adminEdit: true, adminConnect: false }, spec: { type: 'bearer-token' }, allowedActions: allowAll },
  { kind: 'Credential', metadata: metadata('hooks-key'), flags: { adminEdit: true, adminConnect: false }, spec: { type: 'api-key' }, allowedActions: allowAll },
  { kind: 'Credential', metadata: metadata('org-secret'), flags: { adminEdit: true, adminConnect: true }, spec: { type: 'api-key' }, allowedActions: allowAll },
]

const headerCred: Schemas['CredentialBinding'] = { credentialRef: { name: 'gh-token' }, in: 'header', name: 'Authorization', format: 'Bearer {{value}}' }
const queryCred: Schemas['CredentialBinding'] = { credentialRef: { name: 'gh-token' }, in: 'query', name: 'api_key', format: '{{value}}' }
const secretCred: Schemas['CredentialBinding'] = { secretRef: { name: 'hooks', key: 'token' }, in: 'header', name: 'X-Hook-Key', format: '{{value}}' }

const apiRules: Schemas['EgressRule'][] = [
  { id: 'r-1', path: '/repos/acme', methods: ['GET', 'HEAD'] },
  { id: 'r-2', path: '/rate_limit', methods: ['GET'] },
]

/** A Connection with two origins: api (credential `api`) and hooks (credential `hooks`, absent = none). */
function stored(
  api: Schemas['CredentialBinding'] | undefined = headerCred,
  hooks: Schemas['CredentialBinding'] | undefined = undefined,
  actions: Partial<Schemas['AllowedActions']> = {},
): Schemas['ConnectionResource'] {
  return {
    kind: 'Connection',
    metadata: metadata('github'),
    flags: { adminEdit: false, adminConnect: false },
    spec: {
      egress: {
        origins: [
          { name: 'api', origin: 'https://api.github.com', rules: apiRules, ...(api !== undefined ? { credential: api } : {}) },
          { name: 'hooks', origin: 'https://hooks.github.com', rules: [], ...(hooks !== undefined ? { credential: hooks } : {}) },
        ],
      },
    },
    allowedActions: { ...allowAll, editRelateFlags: false, changeFlags: false, ...actions },
  }
}

type Reply = (body: Record<string, unknown>) => Response

function serve(me: Schemas['Me'], obj = stored(), reply?: Reply) {
  const bodies: { method: string; body: Record<string, unknown> }[] = []
  const rec = async (request: Request) => {
    const body = (await request.json()) as Record<string, unknown>
    bodies.push({ method: request.method, body })
    return body
  }
  server.use(
    ...signedIn(me),
    http.get(api('/api/v1/credentials'), () => ok({ items: credentials, commit: 'c1' })),
    http.get(api('/api/v1/connections'), () => ok({ items: [obj], commit: 'c1' })),
    http.get(api('/api/v1/connections/:name'), () => ok(obj)),
    http.get(api('/api/v1/connections/:name/referrers'), () => ok({ referrers: [] })),
    http.post(api('/api/v1/connections'), async ({ request }) => {
      const body = await rec(request)
      return reply?.(body) ?? HttpResponse.json(obj, { status: 201 })
    }),
    http.put(api('/api/v1/connections/:name'), async ({ request }) => {
      const body = await rec(request)
      return reply?.(body) ?? ok(obj)
    }),
  )
  return bodies
}

const specOf = (b: { body: Record<string, unknown> }) => b.body.spec as Schemas['ConnectionSpec']

const origin = (n: number) => screen.getByRole('group', { name: `Origin ${n}` })

const credBox = (n: number) => screen.getByRole('group', { name: `Origin ${n} credential` })
const choose = (n: number, label: 'No credential' | 'Inject a credential') =>
  fireEvent.click(within(credBox(n)).getByRole('radio', { name: label }))
const disabled = (el: HTMLElement) => el.matches(':disabled')

describe('Connection form (IT-UI-40)', () => {
  it('origins with optional rules, a credential per origin; rule ids are sent, never shown', async () => {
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
    // Origin 1 credential: "No credential" is the default; a console Credential is chosen.
    expect(within(credBox(1)).getByText(ORIGIN_CREDENTIAL_HINT)).toBeDefined()
    expect((within(credBox(1)).getByRole('radio', { name: 'No credential' }) as HTMLInputElement).checked).toBe(true)
    expect(within(credBox(1)).queryByRole('group', { name: 'Credential' })).toBeNull()
    choose(1, 'Inject a credential')
    fireEvent.change(within(credBox(1)).getByRole('combobox', { name: 'Console Credential' }), { target: { value: 'gh-token' } })
    // Origin 2: hooks, a rule added and removed again, a Kubernetes Secret sent as X-Hook-Key.
    fireEvent.click(screen.getByRole('button', { name: 'Add origin' }))
    const o2 = within(origin(2))
    fill(o2.getByRole('textbox', { name: /^Name/ }), 'hooks')
    fill(o2.getByRole('textbox', { name: /^Origin/ }), 'hooks.example.com')
    fireEvent.click(o2.getByRole('button', { name: 'Add rule' }))
    fireEvent.click(o2.getByRole('button', { name: 'Remove rule' }))
    expect(o2.getByText(RULES_NONE_HINT)).toBeDefined()
    choose(2, 'Inject a credential')
    const c2 = within(credBox(2))
    fireEvent.click(c2.getByRole('radio', { name: 'Kubernetes Secret' }))
    fill(c2.getByRole('textbox', { name: 'Secret name' }), 'hooks')
    fill(c2.getByRole('textbox', { name: 'Secret key' }), 'token')
    fill(c2.getByRole('textbox', { name: 'Header name' }), 'X-Hook-Key')
    fill(c2.getByRole('textbox', { name: 'Format' }), '{{value}}')
    // Origin 3: no credential.
    fireEvent.click(screen.getByRole('button', { name: 'Add origin' }))
    fill(within(origin(3)).getByRole('textbox', { name: /^Name/ }), 'status')
    fill(within(origin(3)).getByRole('textbox', { name: /^Origin/ }), 'status.example.com')
    // No Connection-level credential section any more.
    expect(screen.queryByRole('group', { name: 'Connection credential' })).toBeNull()
    const html = container.innerHTML
    fireEvent.click(screen.getByRole('button', { name: 'Create' }))
    await waitFor(() => expect(bodies).toHaveLength(1))
    const spec = specOf(bodies[0]!)
    const rules = spec.egress.origins[0]!.rules!
    expect(rules).toHaveLength(1)
    expect(rules[0]).toEqual({ id: expect.stringMatching(/^[a-z0-9]([-a-z0-9]*[a-z0-9])?$/) as unknown, path: '/repos/acme', methods: ['GET', 'HEAD'] })
    // No rule id anywhere on screen.
    expect(html).not.toContain(rules[0]!.id!)
    expect(spec).toEqual({
      egress: {
        origins: [
          { name: 'api', origin: 'https://api.example.com', rules, credential: headerCred },
          { name: 'hooks', origin: 'https://hooks.example.com', rules: [], credential: secretCred },
          { name: 'status', origin: 'https://status.example.com', rules: [] },
        ],
      },
    })
  })

  it('two origins with different credentials round-trip; switching one to "No credential" sends none for it', async () => {
    const bodies = serve(alice, stored(headerCred, secretCred))
    renderAt('#/Connection/github')
    await screen.findByRole('group', { name: 'Origin 2 credential' })
    expect((within(credBox(1)).getByRole('combobox', { name: 'Console Credential' }) as HTMLSelectElement).value).toBe('gh-token')
    expect((within(credBox(2)).getByRole('textbox', { name: 'Secret name' }) as HTMLInputElement).value).toBe('hooks')
    await userEvent.type(screen.getByRole('textbox', { name: 'Rule 2 path prefix' }), '/core')
    await userEvent.click(screen.getByRole('button', { name: 'Save' }))
    await waitFor(() => expect(bodies).toHaveLength(1))
    let spec = specOf(bodies[0]!)
    expect(spec.egress.origins.map((o) => o.credential)).toEqual([headerCred, secretCred])
    // Edit rule ids are sent back unchanged.
    expect(spec.egress.origins[0]!.rules).toEqual([apiRules[0], { ...apiRules[1], path: '/rate_limit/core' }])
    // After the save the page reloads the stored object.
    await screen.findByText("Connection 'github' saved.")
    await screen.findByRole('group', { name: 'Origin 2 credential' })
    choose(2, 'No credential')
    expect(within(credBox(2)).queryByRole('group', { name: 'Credential' })).toBeNull()
    await userEvent.click(screen.getByRole('button', { name: 'Save' }))
    await waitFor(() => expect(bodies).toHaveLength(2))
    spec = specOf(bodies[1]!)
    expect(spec.egress.origins[0]!.credential).toEqual(headerCred)
    expect('credential' in spec.egress.origins[1]!).toBe(false)
  })

  it('a locked origin credential is disabled for a user and its origin not removable; other origins and name/URL/rules stay editable (UI-37)', async () => {
    const bodies = serve(bob, stored({ ...headerCred, adminRelate: true }, undefined))
    renderAt('#/Connection/github')
    const c1 = within(await screen.findByRole('group', { name: 'Origin 1 credential' }))
    expect(disabled(c1.getByRole('radio', { name: 'No credential' }))).toBe(true)
    expect(disabled(c1.getByRole('radio', { name: 'Inject a credential' }))).toBe(true)
    expect(disabled(c1.getByRole('combobox', { name: 'Console Credential' }))).toBe(true)
    expect(disabled(c1.getByRole('textbox', { name: 'Header name' }))).toBe(true)
    expect(c1.getByRole('img', { name: 'locked' })).toBeDefined()
    const remove1 = within(origin(1)).getByRole('button', { name: 'Remove origin' })
    expect(disabled(remove1)).toBe(true)
    expect(remove1.getAttribute('title')).toBe(REMOVE_LOCKED_REASON)
    expect(within(origin(1)).getByText(REMOVE_LOCKED_REASON)).toBeDefined()
    // The origin's name, URL and rules stay editable.
    expect(disabled(within(origin(1)).getByRole('textbox', { name: /^Name/ }))).toBe(false)
    expect(disabled(within(origin(1)).getByRole('textbox', { name: /^Origin/ }))).toBe(false)
    expect(disabled(screen.getByRole('textbox', { name: 'Rule 1 path prefix' }))).toBe(false)
    // Origin 2 has no locked credential: removable, credential editable.
    expect(disabled(within(origin(2)).getByRole('button', { name: 'Remove origin' }))).toBe(false)
    expect(within(credBox(2)).queryByRole('img', { name: 'locked' })).toBeNull()
    choose(2, 'Inject a credential')
    const c2 = within(credBox(2))
    expect(disabled(c2.getByRole('combobox', { name: 'Console Credential' }))).toBe(false)
    expect(disabled(c2.getByRole('checkbox', { name: /Admin relate/ }))).toBe(true)
    // An adminConnect Credential is not selectable by a user.
    const orgSecret = c2.getByRole('option', { name: /org-secret/ }) as HTMLOptionElement
    expect(orgSecret.disabled).toBe(true)
    expect(orgSecret.textContent).toContain('admin connect only')
    fireEvent.change(c2.getByRole('combobox', { name: 'Console Credential' }), { target: { value: 'hooks-key' } })
    // Renaming the locked origin keeps its credential.
    fill(within(origin(1)).getByRole('textbox', { name: /^Name/ }), 'rest')
    await userEvent.click(screen.getByRole('button', { name: 'Save' }))
    await waitFor(() => expect(bodies).toHaveLength(1))
    const spec = specOf(bodies[0]!)
    expect(spec.egress.origins[0]).toMatchObject({ name: 'rest', credential: { ...headerCred, adminRelate: true } })
    expect(spec.egress.origins[1]!.credential).toEqual({ credentialRef: { name: 'hooks-key' }, in: 'header', name: 'Authorization', format: 'Bearer {{value}}' })
  })

  it('user: an origin with a Kubernetes Secret keeps it; no new Secret can be chosen (00 §33)', async () => {
    const bodies = serve(bob, stored(headerCred, secretCred))
    renderAt('#/Connection/github')
    const c2 = within(await screen.findByRole('group', { name: 'Origin 2 credential' }))
    // The stored Secret: its reference, the choice and the origin's removal are admin only.
    expect(disabled(c2.getByRole('radio', { name: 'No credential' }))).toBe(true)
    expect(disabled(c2.getByRole('radio', { name: 'Console Credential' }))).toBe(true)
    expect(disabled(c2.getByRole('textbox', { name: 'Secret name' }))).toBe(true)
    expect(c2.getByText(SECRET_HELD_ADMIN_ONLY)).toBeDefined()
    const remove2 = within(origin(2)).getByRole('button', { name: 'Remove origin' })
    expect(disabled(remove2)).toBe(true)
    expect(remove2.getAttribute('title')).toBe(REMOVE_SECRET_REASON)
    // How it is sent and the origin's name, URL and rules stay editable.
    expect(disabled(c2.getByRole('textbox', { name: 'Header name' }))).toBe(false)
    expect(disabled(within(origin(2)).getByRole('textbox', { name: /^Name/ }))).toBe(false)
    // Origin 1 (a console Credential): the Secret option is disabled with the reason.
    const c1 = within(credBox(1))
    expect(disabled(c1.getByRole('radio', { name: 'Kubernetes Secret' }))).toBe(true)
    expect(c1.getByText(SECRET_ADMIN_ONLY)).toBeDefined()
    expect(disabled(within(origin(1)).getByRole('button', { name: 'Remove origin' }))).toBe(false)
    // A save around the unchanged Secret sends it as stored.
    fill(within(origin(2)).getByRole('textbox', { name: /^Name/ }), 'events')
    await userEvent.click(screen.getByRole('button', { name: 'Save' }))
    await waitFor(() => expect(bodies).toHaveLength(1))
    expect(specOf(bodies[0]!).egress.origins[1]).toMatchObject({ name: 'events', credential: secretCred })
  })

  it('protectedAssociations lock the origin they name (credential.connection[<origin>])', async () => {
    const role = (r: string) => ({ container: { kind: 'Connection' as const, name: 'github' }, role: r, as: 'AS-7' })
    serve(bob, stored(headerCred, secretCred, { protectedAssociations: [role('credential.connection[hooks]')] }))
    renderAt('#/Connection/github')
    await screen.findByRole('group', { name: 'Origin 2 credential' })
    expect(disabled(within(origin(1)).getByRole('button', { name: 'Remove origin' }))).toBe(false)
    expect(disabled(within(credBox(1)).getByRole('combobox', { name: 'Console Credential' }))).toBe(false)
    expect(disabled(within(origin(2)).getByRole('button', { name: 'Remove origin' }))).toBe(true)
    expect(disabled(within(credBox(2)).getByRole('textbox', { name: 'Secret name' }))).toBe(true)
  })

  it('an admin ticks Admin relate per origin', async () => {
    const bodies = serve(alice, stored(headerCred, secretCred, { editRelateFlags: true }))
    renderAt('#/Connection/github')
    const c2 = within(await screen.findByRole('group', { name: 'Origin 2 credential' }))
    expect(disabled(within(credBox(1)).getByRole('checkbox', { name: /Admin relate/ }))).toBe(false)
    await userEvent.click(c2.getByRole('checkbox', { name: /Admin relate/ }))
    await userEvent.click(screen.getByRole('button', { name: 'Save' }))
    await waitFor(() => expect(bodies).toHaveLength(1))
    const spec = specOf(bodies[0]!)
    expect(spec.egress.origins[0]!.credential).toEqual(headerCred)
    expect(spec.egress.origins[1]!.credential).toEqual({ ...secretCred, adminRelate: true })
  })

  it('credential sent in a header (with format) or a query parameter (format fixed to {{value}}) (A-56)', async () => {
    const bodies = serve(alice)
    renderAt('#/Connection/github')
    const c1 = within(await screen.findByRole('group', { name: 'Origin 1 credential' }))
    const where = c1.getByRole('combobox', { name: 'Sent in' })
    expect((where as HTMLSelectElement).value).toBe('header')
    expect(c1.getByRole('textbox', { name: 'Format' })).toBeDefined()
    expect(c1.queryByText(QUERY_HINT)).toBeNull()
    await userEvent.selectOptions(where, 'query')
    expect(c1.queryByRole('textbox', { name: 'Format' })).toBeNull()
    expect(c1.getByText(QUERY_HINT)).toBeDefined()
    const name = c1.getByRole('textbox', { name: 'Parameter name' })
    await userEvent.clear(name)
    await userEvent.type(name, 'api_key')
    await userEvent.click(screen.getByRole('button', { name: 'Save' }))
    await waitFor(() => expect(bodies).toHaveLength(1))
    expect(specOf(bodies[0]!).egress.origins[0]!.credential).toEqual(queryCred)
  })

  it('an existing in: query origin credential round-trips unchanged', async () => {
    const bodies = serve(alice, stored(queryCred))
    renderAt('#/Connection/github')
    const c1 = within(await screen.findByRole('group', { name: 'Origin 1 credential' }))
    expect((c1.getByRole('combobox', { name: 'Sent in' }) as HTMLSelectElement).value).toBe('query')
    expect((c1.getByRole('textbox', { name: 'Parameter name' }) as HTMLInputElement).value).toBe('api_key')
    await userEvent.type(screen.getByRole('textbox', { name: 'Rule 2 path prefix' }), '/core')
    await userEvent.click(screen.getByRole('button', { name: 'Save' }))
    await waitFor(() => expect(bodies).toHaveLength(1))
    expect(specOf(bodies[0]!).egress.origins[0]!.credential).toEqual(queryCred)
  })

  it('field errors of an origin credential show on that origin card', async () => {
    serve(alice, stored(headerCred, secretCred), () =>
      problem(422, 'validation', {
        fieldErrors: [
          { path: 'spec.egress.origins[1].credential.format', code: 'InvalidSpec', message: 'must end with {{value}}' },
          { path: 'spec.egress.origins[0].rules[0].path', code: 'InvalidSpec', message: 'bad path' },
        ],
      }),
    )
    renderAt('#/Connection/github')
    await screen.findByRole('group', { name: 'Origin 2 credential' })
    await userEvent.type(screen.getByRole('textbox', { name: 'Rule 2 path prefix' }), '/core')
    await userEvent.click(screen.getByRole('button', { name: 'Save' }))
    const errs = await within(credBox(2)).findByRole('alert', { name: 'Origin 2 credential errors' })
    expect(errs.textContent).toBe('format: must end with {{value}}')
    expect(within(credBox(1)).queryByRole('alert')).toBeNull()
  })

  it('a 403 Admin relate violation shows on the origin its role names', async () => {
    serve(bob, stored(headerCred, secretCred), () =>
      problem(403, 'forbidden', {
        violations: [
          {
            reason: 'adminRelate',
            resource: { kind: 'Connection', name: 'github' },
            association: { container: { kind: 'Connection', name: 'github' }, target: { kind: 'Credential', name: 'gh-token' }, role: 'credential.connection[api]', as: 'AS-7' },
          },
        ],
      }),
    )
    renderAt('#/Connection/github')
    await screen.findByRole('group', { name: 'Origin 2 credential' })
    // The origin was renamed in the form: the role still names it by its stored name.
    fill(within(origin(1)).getByRole('textbox', { name: /^Name/ }), 'rest')
    await userEvent.click(screen.getByRole('button', { name: 'Save' }))
    const errs = await within(credBox(1)).findByRole('alert', { name: 'Origin 1 credential errors' })
    expect(errs.textContent).toMatch(/Admin relate set/)
    expect(within(credBox(2)).queryByRole('alert')).toBeNull()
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
