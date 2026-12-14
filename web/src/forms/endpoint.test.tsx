import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'
import type { Schemas } from '../api/client.ts'
import { renderAt } from '../test/render.tsx'
import { alice, bob } from '../test/server.ts'
import { bothSides, endpoint, serveEndpoint } from './endpointFixtures.ts'
import { DISABLED_TEXT, OPEN_EXTERNAL_WARNING, PREAMBLE_HELP, sideUnconfigured } from './endpointModel.ts'

const typeSelect = () => screen.getByRole('combobox', { name: /^Type/ })
const sideBox = (name: RegExp) => screen.getByRole('checkbox', { name }) as HTMLInputElement
const nameBox = async () => (await screen.findAllByRole('textbox', { name: /^Name/ }))[0]!

describe('Endpoint form (IT-UI-22)', () => {
  it('type selector with served modes; open has no credential and sends neither', async () => {
    const bodies = serveEndpoint(alice, endpoint())
    renderAt('#/new/Endpoint')
    await userEvent.type(await nameBox(), 'public')
    expect(within(typeSelect()).getAllByRole('option').map((o) => o.textContent)).toEqual([
      'open — async, sync, sync-streaming',
      'webhook — async',
      'bearer-token — async, sync, sync-streaming',
    ])
    expect(screen.getByText('An open Endpoint has no credential.')).toBeDefined()
    expect(screen.queryByRole('group', { name: 'Credential' })).toBeNull()
    // No inline Credential creation, no signature / limit / rate settings.
    expect(screen.queryByRole('button', { name: /Generate/ })).toBeNull()
    expect(screen.queryByText(/signature|rate limit|payload limit/i)).toBeNull()
    await userEvent.click(screen.getByRole('button', { name: 'Create' }))
    await waitFor(() => expect(bodies).toHaveLength(1))
    expect(bodies[0]!.spec).toEqual({ type: 'open', internal: true, external: false })
  })

  it('sides preset from the configured defaults; an unconfigured side is greyed with a reason (Q-51)', async () => {
    serveEndpoint(alice, endpoint())
    renderAt('#/new/Endpoint')
    await nameBox()
    expect(sideBox(/^Internal/).checked).toBe(true)
    expect(sideBox(/^External/).checked).toBe(false)
    expect(sideBox(/^External/).disabled).toBe(true)
    expect(screen.getByText(new RegExp(sideUnconfigured('external')))).toBeDefined()
    await userEvent.click(sideBox(/^Internal/))
    expect(screen.getByText('Disabled')).toBeDefined()
    expect(screen.getByText(DISABLED_TEXT)).toBeDefined()
  })

  it('warns for open + External', async () => {
    serveEndpoint(alice, endpoint(), { cfg: bothSides })
    renderAt('#/new/Endpoint')
    await nameBox()
    expect(screen.queryByText(OPEN_EXTERNAL_WARNING)).toBeNull()
    await userEvent.click(sideBox(/^External/))
    expect(screen.getByText(OPEN_EXTERNAL_WARNING)).toBeDefined()
    await userEvent.selectOptions(typeSelect(), 'bearer-token')
    expect(screen.queryByText(OPEN_EXTERNAL_WARNING)).toBeNull()
  })

  it('a reserved name is flagged as typed (FR-171)', async () => {
    serveEndpoint(alice, endpoint(), { cfg: bothSides })
    renderAt('#/new/Endpoint')
    await userEvent.type(await nameBox(), 'healthz')
    expect(screen.getByText(/'healthz' is reserved/)).toBeDefined()
  })

  it('webhook: Credential of the matching type or a Secret, config URL, preamble helper text', async () => {
    const bodies = serveEndpoint(alice, endpoint())
    renderAt('#/new/Endpoint')
    await userEvent.type(await nameBox(), 'gh-hooks')
    await userEvent.selectOptions(typeSelect(), 'webhook')
    expect(screen.getByText(/input only, no result retrieval/)).toBeDefined()
    const cred = screen.getByRole('combobox', { name: 'Console Credential' })
    expect(within(cred).getAllByRole('option').map((o) => o.getAttribute('value'))).toEqual(['', 'hook-secret'])
    expect(screen.getByRole('radio', { name: 'Kubernetes Secret' })).toBeDefined()
    await userEvent.selectOptions(cred, 'hook-secret')
    await userEvent.type(screen.getByRole('textbox', { name: /config page URL/ }), 'https://github.com/acme/w/settings/hooks')
    const preamble = screen.getByRole('textbox', { name: 'Preamble' })
    expect(preamble.getAttribute('aria-describedby')).not.toBeNull()
    expect(document.getElementById(preamble.getAttribute('aria-describedby')!)!.textContent).toBe(PREAMBLE_HELP)
    await userEvent.type(preamble, 'A GitHub event.')
    await userEvent.type(screen.getByRole('textbox', { name: 'Include headers' }), 'X-GitHub-Event, X-GitHub-Delivery')
    await userEvent.click(screen.getByRole('button', { name: 'Create' }))
    await waitFor(() => expect(bodies).toHaveLength(1))
    expect(bodies[0]!.spec).toEqual({
      type: 'webhook',
      credentialRef: { name: 'hook-secret' },
      internal: true,
      external: false,
      webhook: {
        externalConfigUrl: 'https://github.com/acme/w/settings/hooks',
        payload: { includeHeaders: ['X-GitHub-Event', 'X-GitHub-Delivery'], preamble: 'A GitHub event.' },
      },
    })
  })

  it('bearer-token offers only bearer-token Credentials; a Secret is sent as secretRef', async () => {
    const bodies = serveEndpoint(alice, endpoint())
    renderAt('#/new/Endpoint')
    await userEvent.type(await nameBox(), 'callers')
    await userEvent.selectOptions(typeSelect(), 'bearer-token')
    const cred = screen.getByRole('combobox', { name: 'Console Credential' })
    expect(within(cred).getAllByRole('option').map((o) => o.getAttribute('value'))).toEqual(['', 'caller-token'])
    await userEvent.click(screen.getByRole('radio', { name: 'Kubernetes Secret' }))
    await userEvent.type(screen.getByRole('textbox', { name: 'Secret name' }), 'callers')
    await userEvent.type(screen.getByRole('textbox', { name: 'Secret key' }), 'token')
    await userEvent.click(screen.getByRole('button', { name: 'Create' }))
    await waitFor(() => expect(bodies).toHaveLength(1))
    expect((bodies[0]!.spec as Schemas['EndpointSpec']).secretRef).toEqual({ name: 'callers', key: 'token' })
    expect((bodies[0]!.spec as Schemas['EndpointSpec']).credentialRef).toBeUndefined()
  })

  it('Admin relate locks the credential and type for a user, not the sides (UI-37)', async () => {
    const obj = endpoint({ type: 'bearer-token', credentialRef: { name: 'caller-token' }, credentialAdminRelate: true })
    obj.allowedActions = { ...obj.allowedActions, editRelateFlags: false, changeFlags: false }
    serveEndpoint(bob, obj, { cfg: bothSides })
    renderAt('#/Endpoint/ci-hooks')
    await screen.findByRole('group', { name: 'Credential' })
    expect(typeSelect().matches(':disabled')).toBe(true)
    expect(screen.getByRole('combobox', { name: 'Console Credential' }).matches(':disabled')).toBe(true)
    expect(sideBox(/^External/).matches(':disabled')).toBe(false)
  })
})
