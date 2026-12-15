import { render, screen, within } from '@testing-library/react'
import { http } from 'msw'
import { describe, expect, it } from 'vitest'
import App from '../App.tsx'
import type { Schemas } from '../api/client.ts'
import { alice, allowAll, api, bob, COMMIT, config, emptyLists, metadata, ok, problem, server, signedIn } from '../test/server.ts'

function show(hash: string) {
  window.location.hash = hash
  render(<App />)
}

const endpoints: Schemas['EndpointResource'][] = [
  {
    kind: 'Endpoint',
    metadata: metadata('hooks', 'GitHub hooks'),
    flags: { adminEdit: true, adminConnect: false },
    spec: { type: 'webhook', internal: false, external: true },
    modes: ['async'],
    enabled: true,
    allowedActions: allowAll,
    usedBy: { count: 2 },
  },
  {
    kind: 'Endpoint',
    metadata: metadata('off'),
    flags: { adminEdit: false, adminConnect: true },
    spec: { type: 'open', internal: false, external: false },
    modes: ['async', 'sync', 'sync-streaming'],
    enabled: false,
    allowedActions: allowAll,
  },
]

describe('lists (UI-2)', () => {
  it('lists name, description, details, flags and used-by count', async () => {
    server.use(...signedIn(alice), http.get(api('/api/v1/endpoints'), () => ok({ items: endpoints, commit: COMMIT })))
    show('#/Endpoint')
    const table = await screen.findByRole('table')
    const rows = within(table).getAllByRole('row')
    expect(within(rows[0]).getAllByRole('columnheader').map((h) => h.textContent)).toEqual([
      'Name',
      'Description',
      'Details',
      'Flags',
      'Used by',
    ])
    expect(rows[1].textContent).toBe('hooksGitHub hookswebhook externaladminEdit2')
    expect(within(rows[1]).getByRole('link', { name: 'hooks' }).getAttribute('href')).toBe('#/Endpoint/hooks')
    expect(rows[2].textContent).toBe('offopen DisabledadminConnect0')
  })

  it('Workers show no adminConnect badge: the flag has no effect on a Worker (00 §27)', async () => {
    const w: Schemas['WorkerResource'] = {
      kind: 'Worker',
      metadata: metadata('review'),
      flags: { adminEdit: true, adminConnect: true },
      spec: {},
      allowedActions: allowAll,
    }
    const quiet: Schemas['WorkerResource'] = { ...w, metadata: metadata('quiet'), flags: { adminEdit: false, adminConnect: true } }
    server.use(...signedIn(alice), http.get(api('/api/v1/workers'), () => ok({ items: [w, quiet], commit: COMMIT })))
    show('#/Worker')
    const rows = within(await screen.findByRole('table')).getAllByRole('row')
    const flagsCell = (i: number) => rows[i].querySelectorAll('td')[3]!.textContent
    expect(flagsCell(1)).toBe('adminEdit')
    expect(flagsCell(2)).toBe('—')
  })

  it('offers New to a user only for kinds whose configured adminEdit default is false', async () => {
    server.use(...signedIn(bob), ...emptyLists)
    show('#/Worker')
    expect((await screen.findByRole('link', { name: 'New Worker' })).getAttribute('href')).toBe('#/new/Worker')
    window.location.hash = '#/Model'
    window.dispatchEvent(new HashChangeEvent('hashchange'))
    expect(await screen.findByText('Only an admin can create a Model.')).toBeDefined()
    expect(screen.queryByRole('link', { name: 'New Model' })).toBeNull()
  })

  it('follows the configured defaults, not a fixed list', async () => {
    const cfg = config()
    cfg.kindDefaults.worker = { permissions: { adminEdit: true, adminConnect: false }, adminOnlyCreate: true }
    cfg.kindDefaults.model = { permissions: { adminEdit: false, adminConnect: false }, adminOnlyCreate: false }
    server.use(...signedIn(bob, cfg), ...emptyLists)
    show('#/Model')
    expect(await screen.findByRole('link', { name: 'New Model' })).toBeDefined()
    window.location.hash = '#/Worker'
    window.dispatchEvent(new HashChangeEvent('hashchange'))
    expect(await screen.findByText('Only an admin can create a Worker.')).toBeDefined()
  })

  it('offers New for every kind to an admin', async () => {
    server.use(...signedIn(alice), ...emptyLists)
    show('#/Credential')
    expect(await screen.findByRole('link', { name: 'New Credential' })).toBeDefined()
    expect(await screen.findByText('No Credential yet.')).toBeDefined()
  })

  it('shows a list error with a retry', async () => {
    let fail = true
    server.use(
      ...signedIn(alice),
      http.get(api('/api/v1/prompts'), () =>
        fail ? problem(500, 'internal', { title: 'Internal error' }) : ok({ items: [], commit: COMMIT }),
      ),
    )
    show('#/Prompt')
    expect((await screen.findByRole('alert')).textContent).toContain('Internal error')
    fail = false
    screen.getByRole('button', { name: 'Retry' }).click()
    expect(await screen.findByText('No Prompt yet.')).toBeDefined()
  })
})
