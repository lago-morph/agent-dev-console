import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { describe, expect, it } from 'vitest'
import type { Schemas } from '../api/client.ts'
import { renderAt } from '../test/render.tsx'
import { alice, allowAll, api, bob, metadata, ok, server, signedIn } from '../test/server.ts'
import { BRANCH_REMINDER, PROVIDER_HINT } from './GitRepositoryForm.tsx'

const credentials: Schemas['CredentialResource'][] = [
  { kind: 'Credential', metadata: metadata('gh-token'), flags: { adminEdit: true, adminConnect: false }, spec: { type: 'bearer-token' }, allowedActions: allowAll },
]

function stored(auth?: Schemas['GitAuth']): Schemas['GitRepositoryResource'] {
  return {
    kind: 'GitRepository',
    metadata: metadata('widgets'),
    flags: { adminEdit: false, adminConnect: false },
    spec: { url: 'https://github.com/acme/widgets.git', ...(auth !== undefined ? { auth } : {}) },
    allowedActions: { ...allowAll, editRelateFlags: false, changeFlags: false },
  }
}

function serve(me: Schemas['Me'], obj = stored()) {
  const bodies: Record<string, unknown>[] = []
  server.use(
    ...signedIn(me),
    http.get(api('/api/v1/credentials'), () => ok({ items: credentials, commit: 'c1' })),
    http.get(api('/api/v1/gitrepositories'), () => ok({ items: [obj], commit: 'c1' })),
    http.get(api('/api/v1/gitrepositories/:name'), () => ok(obj)),
    http.get(api('/api/v1/gitrepositories/:name/referrers'), () => ok({ referrers: [] })),
    http.post(api('/api/v1/gitrepositories'), async ({ request }) => {
      bodies.push((await request.json()) as Record<string, unknown>)
      return HttpResponse.json(obj, { status: 201 })
    }),
    http.put(api('/api/v1/gitrepositories/:name'), async ({ request }) => {
      bodies.push((await request.json()) as Record<string, unknown>)
      return ok(obj)
    }),
  )
  return bodies
}

describe('GitRepository form (UI-18)', () => {
  it('URL, read-only clone directory, reminder; no origins, rules or methods', async () => {
    serve(alice)
    renderAt('#/new/GitRepository')
    await userEvent.type(await screen.findByRole('textbox', { name: /^Name/ }), 'docs-repo')
    expect(screen.getByLabelText('Clone directory').textContent).toBe('/workspace/repos/docs-repo')
    expect(screen.getByText(BRANCH_REMINDER)).toBeDefined()
    expect(screen.queryByRole('button', { name: 'Add origin' })).toBeNull()
    expect(screen.queryByRole('button', { name: 'Add rule' })).toBeNull()
    expect(screen.queryByRole('checkbox', { name: 'GET' })).toBeNull()
    expect(screen.queryByRole('textbox', { name: /Clone directory/ })).toBeNull()
  })

  it('scheme fields: Basic shows Username, Custom header shows header name and format, Bearer neither', async () => {
    const bodies = serve(alice)
    renderAt('#/new/GitRepository')
    await userEvent.type(await screen.findByRole('textbox', { name: /^Name/ }), 'widgets')
    await userEvent.type(screen.getByRole('textbox', { name: /^Remote URL/ }), 'https://github.com/acme/widgets')
    const section = screen.getByRole('group', { name: 'GitRepository credential' })
    await userEvent.click(within(section).getByRole('checkbox', { name: /Send a credential/ }))
    expect(within(section).getByText(PROVIDER_HINT)).toBeDefined()
    const scheme = screen.getByRole('combobox', { name: /^Scheme/ })
    expect(within(scheme).getAllByRole('option').map((o) => o.getAttribute('value'))).toEqual(['bearer', 'basic', 'header'])
    // Nothing is auto-filled from the host (FR-217).
    expect((screen.getByRole('textbox', { name: /^Username/ }) as HTMLInputElement).value).toBe('')
    await userEvent.selectOptions(scheme, 'bearer')
    expect(screen.queryByRole('textbox', { name: /^Username/ })).toBeNull()
    expect(screen.queryByRole('textbox', { name: /^Header name/ })).toBeNull()
    await userEvent.selectOptions(scheme, 'header')
    expect((screen.getByRole('textbox', { name: 'Format' }) as HTMLInputElement).value).toBe('{{value}}')
    await userEvent.type(screen.getByRole('textbox', { name: /^Header name/ }), 'PRIVATE-TOKEN')
    await userEvent.selectOptions(screen.getByRole('combobox', { name: 'Console Credential' }), 'gh-token')
    await userEvent.click(screen.getByRole('button', { name: 'Create' }))
    await waitFor(() => expect(bodies).toHaveLength(1))
    expect(bodies[0]).toEqual({
      metadata: { name: 'widgets' },
      flags: { adminEdit: true, adminConnect: false },
      spec: {
        url: 'https://github.com/acme/widgets',
        auth: { credentialRef: { name: 'gh-token' }, scheme: 'header', headerName: 'PRIVATE-TOKEN', format: '{{value}}' },
      },
    })
  })

  it('Basic with a Secret: the request carries username and secretRef', async () => {
    const bodies = serve(alice)
    renderAt('#/GitRepository/widgets')
    const section = await screen.findByRole('group', { name: 'GitRepository credential' })
    await userEvent.click(within(section).getByRole('checkbox', { name: /Send a credential/ }))
    await userEvent.click(screen.getByRole('radio', { name: 'Kubernetes Secret' }))
    await userEvent.type(screen.getByRole('textbox', { name: 'Secret name' }), 'git-token')
    await userEvent.type(screen.getByRole('textbox', { name: 'Secret key' }), 'token')
    await userEvent.type(screen.getByRole('textbox', { name: /^Username/ }), 'x-access-token')
    await userEvent.click(screen.getByRole('button', { name: 'Save' }))
    await waitFor(() => expect(bodies).toHaveLength(1))
    expect((bodies[0]!.spec as Schemas['GitRepositorySpec']).auth).toEqual({
      secretRef: { name: 'git-token', key: 'token' },
      scheme: 'basic',
      username: 'x-access-token',
    })
  })

  it('Admin relate locks the credential for a user, not the remote URL (UI-37)', async () => {
    serve(bob, stored({ credentialRef: { name: 'gh-token' }, scheme: 'bearer', adminRelate: true }))
    renderAt('#/GitRepository/widgets')
    const scheme = (await screen.findByRole('combobox', { name: /^Scheme/ })) as HTMLSelectElement
    expect(scheme.matches(':disabled')).toBe(true)
    expect(screen.getByRole('combobox', { name: 'Console Credential' }).matches(':disabled')).toBe(true)
    expect(screen.getByRole('textbox', { name: /^Remote URL/ }).matches(':disabled')).toBe(false)
  })
})
