import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { Schemas } from '../api/client.ts'
import { testPromptModule } from '../test/promptModule.tsx'
import { renderAt } from '../test/render.tsx'
import { alice, allowAll, api, bob, config, metadata, ok, server, signedIn } from '../test/server.ts'
import { DELETE_BLOCKED_TOOLTIP } from './objectPageText.ts'
import { KIND_MODULES } from './registry.ts'

const C1 = 'c1c1c1'
const C2 = 'c2c2c2'

function prompt(over: Partial<Schemas['PromptResource']> = {}): Schemas['PromptResource'] {
  return {
    kind: 'Prompt',
    metadata: metadata('base', 'the base prompt'),
    flags: { adminEdit: false, adminConnect: false },
    spec: { text: 'Be brief.', description: 'the base prompt' },
    allowedActions: allowAll,
    ...over,
  }
}

const readOnly: Schemas['AllowedActions'] = {
  ...allowAll,
  update: false,
  delete: false,
  changeFlags: false,
  changeContainedLists: false,
  editRelateFlags: false,
}

interface Seen {
  method: string
  path: string
  base: string | null
  body: unknown
}

function serve(obj: Schemas['PromptResource'], referrers: Schemas['ObjRef'][] = []) {
  const seen: Seen[] = []
  const record = async (request: Request) => {
    const text = await request.text()
    seen.push({
      method: request.method,
      path: new URL(request.url).pathname,
      base: request.headers.get('X-ADC-Base-Commit'),
      body: text === '' ? null : JSON.parse(text),
    })
  }
  server.use(
    http.get(api('/api/v1/prompts/:name'), ({ params }) =>
      HttpResponse.json(
        { ...obj, metadata: { ...obj.metadata, name: String(params.name) } },
        { headers: { 'X-ADC-Commit': C1 } },
      ),
    ),
    http.get(api('/api/v1/prompts/:name/referrers'), () => ok({ referrers })),
    http.get(api('/api/v1/prompts'), () => ok({ items: [obj], commit: C1 })),
    http.put(api('/api/v1/prompts/:name'), async ({ request }) => {
      await record(request)
      return HttpResponse.json(obj, { headers: { 'X-ADC-Commit': C2 } })
    }),
    http.put(api('/api/v1/prompts/:name/flags'), async ({ request }) => {
      await record(request)
      return HttpResponse.json({ ...obj, affectedWorkers: [] }, { headers: { 'X-ADC-Commit': 'c3' } })
    }),
    http.post(api('/api/v1/prompts'), async ({ request }) => {
      await record(request)
      return HttpResponse.json(prompt({ metadata: metadata('fresh') }), { status: 201, headers: { 'X-ADC-Commit': C2 } })
    }),
    http.delete(api('/api/v1/prompts/:name'), async ({ request }) => {
      await record(request)
      return new HttpResponse(null, { status: 200, headers: { 'X-ADC-Commit': C2 } })
    }),
  )
  return seen
}

let saved: (typeof KIND_MODULES)['Prompt']
beforeEach(() => {
  saved = KIND_MODULES.Prompt
  KIND_MODULES.Prompt = testPromptModule
})
afterEach(() => {
  KIND_MODULES.Prompt = saved
  vi.restoreAllMocks()
})

describe('object page frame', () => {
  it('saves with the commit the page was loaded from and shows the result', async () => {
    server.use(...signedIn(alice))
    const seen = serve(prompt())
    renderAt('#/Prompt/base')
    const text = await screen.findByRole('textbox', { name: 'Text' })
    await userEvent.type(text, ' Very.')
    await userEvent.click(screen.getByRole('button', { name: 'Save' }))
    expect(await screen.findByText("Prompt 'base' saved.")).toBeDefined()
    expect(seen).toEqual([
      {
        method: 'PUT',
        path: '/api/v1/prompts/base',
        base: C1,
        body: { metadata: { name: 'base' }, spec: { text: 'Be brief. Very.', description: 'the base prompt' } },
      },
    ])
  })

  it('renames through metadata.name and changes flags through E11 at the new commit', async () => {
    server.use(...signedIn(alice))
    const seen = serve(prompt())
    renderAt('#/Prompt/base')
    const name = await screen.findByRole('textbox', { name: /^Name/ })
    await userEvent.clear(name)
    await userEvent.type(name, 'renamed')
    await userEvent.click(screen.getByRole('checkbox', { name: 'Admin edit' }))
    await userEvent.click(screen.getByRole('button', { name: 'Save' }))
    await waitFor(() => expect(seen).toHaveLength(2))
    expect(seen[0]).toMatchObject({ method: 'PUT', path: '/api/v1/prompts/base', base: C1 })
    expect((seen[0].body as { metadata: unknown }).metadata).toEqual({ name: 'renamed' })
    // The mock answers with the stored name, so the flags go to that name at the PUT's commit.
    expect(seen[1]).toEqual({
      method: 'PUT',
      path: '/api/v1/prompts/base/flags',
      base: C2,
      body: { adminEdit: true, adminConnect: false },
    })
  })

  it('only flags changed: one E11 call, no replace', async () => {
    server.use(...signedIn(alice))
    const seen = serve(prompt())
    renderAt('#/Prompt/base')
    await userEvent.click(await screen.findByRole('checkbox', { name: 'Admin connect' }))
    await userEvent.click(screen.getByRole('button', { name: 'Save' }))
    await waitFor(() => expect(seen).toHaveLength(1))
    expect(seen[0]).toMatchObject({ path: '/api/v1/prompts/base/flags', base: C1, body: { adminEdit: false, adminConnect: true } })
  })

  it('create: flags preset from kindDefaults, sent with the create at the list commit', async () => {
    const cfg = config()
    cfg.kindDefaults.prompt = { permissions: { adminEdit: true, adminConnect: true }, adminOnlyCreate: true }
    server.use(...signedIn(alice, cfg))
    const seen = serve(prompt())
    renderAt('#/new/Prompt')
    await userEvent.type(await screen.findByRole('textbox', { name: /^Name/ }), 'fresh')
    expect((screen.getByRole('checkbox', { name: 'Admin edit' }) as HTMLInputElement).checked).toBe(true)
    expect((screen.getByRole('checkbox', { name: 'Admin connect' }) as HTMLInputElement).checked).toBe(true)
    await userEvent.type(screen.getByRole('textbox', { name: 'Text' }), 'Hi')
    await userEvent.click(screen.getByRole('button', { name: 'Create' }))
    expect(await screen.findByText("Prompt 'fresh' created.")).toBeDefined()
    expect(seen[0]).toEqual({
      method: 'POST',
      path: '/api/v1/prompts',
      base: C1,
      body: { metadata: { name: 'fresh' }, flags: { adminEdit: true, adminConnect: true }, spec: { text: 'Hi' } },
    })
  })

  it('create is refused up front when the role may not create the kind', async () => {
    const cfg = config()
    cfg.kindDefaults.prompt = { permissions: { adminEdit: true, adminConnect: false }, adminOnlyCreate: true }
    server.use(...signedIn(bob, cfg))
    renderAt('#/new/Prompt')
    expect(await screen.findByText('Only an admin can create a Prompt.')).toBeDefined()
    expect(screen.queryByRole('button', { name: 'Create' })).toBeNull()
  })

  it('read-only rendering for a user on an adminEdit object (UI-4)', async () => {
    server.use(...signedIn(bob))
    serve(prompt({ flags: { adminEdit: true, adminConnect: false }, allowedActions: readOnly }))
    renderAt('#/Prompt/base')
    expect(await screen.findByText('Only an admin can edit this resource')).toBeDefined()
    expect(screen.getByRole('textbox', { name: 'Text' }).matches(':disabled')).toBe(true)
    expect(screen.getByRole('textbox', { name: /^Name/ }).matches(':disabled')).toBe(true)
    expect(screen.queryByRole('button', { name: 'Save' })).toBeNull()
    expect(screen.queryByRole('button', { name: 'Delete' })).toBeNull()
    const edit = screen.getByRole('checkbox', { name: 'Admin edit' }) as HTMLInputElement
    expect(edit.disabled).toBe(true)
    expect(edit.checked).toBe(true)
  })

  it('permission checkboxes sit right before Save, no Admin relate there (IT-UI-01)', async () => {
    server.use(...signedIn(bob))
    serve(prompt())
    renderAt('#/Prompt/base')
    const save = await screen.findByRole('button', { name: 'Save' })
    const actions = save.parentElement!
    const group = within(actions).getByRole('group', { name: 'Permissions' })
    expect(group.nextElementSibling).toBe(save)
    expect(within(group).getAllByRole('checkbox').map((c) => c.closest('label')!.textContent!.trim())).toEqual([
      'Admin edit',
      'Admin connect',
    ])
    expect(within(actions).queryByRole('checkbox', { name: /Admin relate/ })).toBeNull()
  })

  it('delete asks for confirmation, sends the loaded commit and returns to the list (UI-15)', async () => {
    server.use(...signedIn(alice))
    const seen = serve(prompt())
    const confirm = vi.spyOn(window, 'confirm').mockReturnValueOnce(false).mockReturnValueOnce(true)
    renderAt('#/Prompt/base')
    const del = await screen.findByRole('button', { name: 'Delete' })
    await userEvent.click(del)
    expect(confirm).toHaveBeenLastCalledWith("Delete Prompt 'base'? Only this object is removed.")
    expect(seen).toEqual([])
    await userEvent.click(del)
    expect(await screen.findByText("Prompt 'base' deleted.")).toBeDefined()
    expect(seen).toEqual([{ method: 'DELETE', path: '/api/v1/prompts/base', base: C1, body: null }])
    expect(window.location.hash).toBe('#/Prompt')
  })

  it('delete is disabled while the object has relationships, listing them (UI-40)', async () => {
    server.use(...signedIn(alice))
    serve(prompt({ spec: { text: 'x [holds]' } }), [{ kind: 'Worker', name: 'review' }])
    renderAt('#/Prompt/base')
    const del = (await screen.findByRole('button', { name: 'Delete' })) as HTMLButtonElement
    expect(del.disabled).toBe(true)
    expect(del.title).toBe(DELETE_BLOCKED_TOOLTIP)
    expect(screen.getByText('This object cannot be deleted while it has relationships. Remove them first.')).toBeDefined()
    expect(screen.getByText("Credential 'held'")).toBeDefined()
    expect(screen.getByText("Worker 'review'")).toBeDefined()
  })

  it('a missing object shows the not-found problem', async () => {
    server.use(
      ...signedIn(alice),
      http.get(api('/api/v1/prompts/gone'), () =>
        HttpResponse.json(
          { type: 'about:blank', title: 'Not found', status: 404, code: 'notFound', traceId: 't', detail: "Prompt 'gone'" },
          { status: 404 },
        ),
      ),
      http.get(api('/api/v1/prompts/gone/referrers'), () => ok({ referrers: [] })),
    )
    renderAt('#/Prompt/gone')
    expect((await screen.findByRole('alert')).textContent).toContain("Not found: Prompt 'gone'")
  })
})

