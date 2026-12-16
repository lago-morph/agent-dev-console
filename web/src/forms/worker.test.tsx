import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http } from 'msw'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { Schemas } from '../api/client.ts'
import { fill, renderAt } from '../test/render.tsx'
import { alice, api, bob, ok, server } from '../test/server.ts'
import { serveWorker, worker } from './workerFixtures.ts'
import { MODEL_NOTE, NO_MODELS_CONFIRM, NO_MODELS_WARNING } from './workerModel.ts'

afterEach(() => vi.restoreAllMocks())

const specOf = (b: Record<string, unknown>) => b.spec as Schemas['WorkerSpec']
const entries = () => within(screen.getByRole('group', { name: 'System prompt' })).queryAllByRole('listitem')
const isDisabled = (el: HTMLElement) => el.matches(':disabled')

describe('Worker form', () => {
  it('prompt chain: add, reorder, remove; the request order is the screen order (IT-UI-12)', async () => {
    const bodies = serveWorker(alice, worker({}))
    renderAt('#/new/Worker')
    fill((await screen.findAllByRole('textbox', { name: /^Name/ }))[0]!, 'review')
    expect(screen.getByText('The system prompt is empty.')).toBeDefined()
    const add = screen.getByRole('combobox', { name: 'Prompt to add' })
    fireEvent.change(add, { target: { value: 'p-safety' } })
    fireEvent.click(screen.getByRole('button', { name: 'Add Prompt' }))
    fireEvent.click(screen.getByRole('button', { name: 'Add inline text' }))
    fill(screen.getByRole('textbox', { name: 'Inline text' }), 'Review the diff.')
    fireEvent.change(add, { target: { value: 'p-base' } })
    fireEvent.click(screen.getByRole('button', { name: 'Add Prompt' }))
    // [p-safety, text, p-base] → move p-base up → [p-safety, p-base, text] → remove entry 1.
    fireEvent.click(screen.getByRole('button', { name: 'Move entry 3 up' }))
    fireEvent.click(screen.getByRole('button', { name: 'Remove entry 1' }))
    expect(entries()).toHaveLength(2)
    fireEvent.change(screen.getByRole('combobox', { name: 'Add Model…' }), { target: { value: 'alpha' } })
    fireEvent.click(screen.getByRole('button', { name: 'Create' }))
    await waitFor(() => expect(bodies).toHaveLength(1))
    expect(specOf(bodies[0]!)).toEqual({
      systemPrompt: [{ promptRef: { name: 'p-base' } }, { text: 'Review the diff.' }],
      modelRefs: [{ name: 'alpha' }],
      connectionRefs: [],
      gitRepositoryRefs: [],
      endpointRefs: [],
    })
  })

  it('Runtime Agents with each Model API and the note (IT-UI-33, FR-058)', async () => {
    serveWorker(alice, worker({ modelRefs: [{ name: 'alpha' }, { name: 'beta' }] }))
    renderAt('#/Worker/review')
    const agents = await screen.findByRole('list', { name: 'Runtime Agents' })
    const items = within(agents).getAllByRole('listitem').map((li) => li.textContent)
    expect(items).toEqual([
      `review-alpha — API https://api.anthropic.com/v1: ${MODEL_NOTE}`,
      `review-beta — API https://llm.internal.test/anthropic: ${MODEL_NOTE}`,
    ])
  })

  it('saving without Models asks first and warns (UC-8, UI-8)', async () => {
    const bodies = serveWorker(alice, worker({ systemPrompt: [{ text: 'x' }] }))
    const confirm = vi.spyOn(window, 'confirm').mockReturnValueOnce(false).mockReturnValueOnce(true)
    renderAt('#/Worker/review')
    expect(await screen.findByText(NO_MODELS_WARNING)).toBeDefined()
    await userEvent.type(screen.getByRole('textbox', { name: 'Inline text' }), 'y')
    await userEvent.click(screen.getByRole('button', { name: 'Save' }))
    expect(confirm).toHaveBeenCalledWith(NO_MODELS_CONFIRM)
    expect(bodies).toHaveLength(0)
    await userEvent.click(screen.getByRole('button', { name: 'Save' }))
    await waitFor(() => expect(bodies).toHaveLength(1))
  })

  it('locked entries: lock shown, not editable or removable, but movable (IT-UI-07, UI-36)', async () => {
    const bodies = serveWorker(
      bob,
      worker(
        {
          systemPrompt: [{ promptRef: { name: 'p-safety' }, adminRelate: true }, { text: 'inline', adminRelate: true }, { promptRef: { name: 'p-base' } }],
          modelRefs: [{ name: 'alpha' }, { name: 'beta', adminRelate: true }],
        },
        { editRelateFlags: false, changeFlags: false },
      ),
    )
    renderAt('#/Worker/review')
    await screen.findByRole('group', { name: 'System prompt' })
    const [e1, e2, e3] = entries()
    expect(within(e1!).getByRole('img', { name: 'locked' })).toBeDefined()
    expect(within(e2!).getByRole('img', { name: 'locked' })).toBeDefined()
    expect(within(e3!).queryByRole('img', { name: 'locked' })).toBeNull()
    expect(isDisabled(within(e1!).getByRole('combobox'))).toBe(true)
    expect(isDisabled(within(e2!).getByRole('textbox'))).toBe(true)
    expect(isDisabled(screen.getByRole('button', { name: 'Remove entry 1' }))).toBe(true)
    expect(isDisabled(screen.getByRole('button', { name: 'Remove entry 2' }))).toBe(true)
    expect(isDisabled(screen.getByRole('button', { name: 'Remove entry 3' }))).toBe(false)
    expect(isDisabled(within(e3!).getByRole('checkbox', { name: /Admin relate/ }))).toBe(true)
    expect(isDisabled(screen.getByRole('button', { name: 'Remove beta' }))).toBe(true)
    expect(isDisabled(screen.getByRole('button', { name: 'Remove alpha' }))).toBe(false)
    // Moving a locked entry is allowed and saved.
    await userEvent.click(screen.getByRole('button', { name: 'Move entry 1 down' }))
    await userEvent.click(screen.getByRole('button', { name: 'Save' }))
    await waitFor(() => expect(bodies).toHaveLength(1))
    expect(specOf(bodies[0]!).systemPrompt).toEqual([
      { text: 'inline', adminRelate: true },
      { promptRef: { name: 'p-safety' }, adminRelate: true },
      { promptRef: { name: 'p-base' } },
    ])
  })

  it('admin ticks Admin relate on one new entry only (IT-UI-07)', async () => {
    const bodies = serveWorker(alice, worker({ modelRefs: [{ name: 'alpha' }] }))
    renderAt('#/Worker/review')
    const models = await screen.findByRole('group', { name: 'Model picker' })
    fireEvent.change(within(models).getByRole('combobox', { name: 'Add Model…' }), { target: { value: 'beta' } })
    const row = within(models).getByRole('listitem', { name: 'beta' })
    await userEvent.click(within(row).getByRole('checkbox', { name: /Admin relate/ }))
    await userEvent.click(screen.getByRole('button', { name: 'Save' }))
    await waitFor(() => expect(bodies).toHaveLength(1))
    expect(specOf(bodies[0]!).modelRefs).toEqual([{ name: 'alpha' }, { name: 'beta', adminRelate: true }])
  })

  it('adminConnect objects are greyed for users in the pickers (IT-UI-03)', async () => {
    serveWorker(bob, worker({}))
    renderAt('#/new/Worker')
    const models = await screen.findByRole('group', { name: 'Model picker' })
    const locked = within(within(models).getByRole('combobox', { name: 'Add Model…' })).getByRole('option', { name: /stub-locked/ }) as HTMLOptionElement
    expect(locked.disabled).toBe(true)
    expect(locked.getAttribute('aria-disabled')).toBe('true')
    expect(within(models).queryAllByRole('checkbox')).toHaveLength(0)
    const option = within(screen.getByRole('combobox', { name: 'Prompt to add' })).getByRole('option', { name: /p-locked/ }) as HTMLOptionElement
    expect(option.disabled).toBe(true)
  })

  it('adminConnect objects are selectable for admins (IT-UI-03)', async () => {
    serveWorker(alice, worker({}))
    renderAt('#/new/Worker')
    const models = await screen.findByRole('group', { name: 'Model picker' })
    const opt = within(within(models).getByRole('combobox', { name: 'Add Model…' })).getByRole('option', { name: /stub-locked/ }) as HTMLOptionElement
    expect(opt.disabled).toBe(false)
  })

  it('Endpoint picker shows type, modes and sides, disabled marked; harness read-only (UI-7, FR-077)', async () => {
    serveWorker(alice, worker({ endpointRefs: [{ name: 'hooks' }, { name: 'off' }] }))
    renderAt('#/Worker/review')
    const eps = await screen.findByRole('group', { name: 'Endpoint picker' })
    const hooks = within(eps).getByRole('listitem', { name: 'hooks' })
    expect(hooks.textContent).toContain('webhook')
    expect(hooks.textContent).toContain('async')
    expect(hooks.textContent).toContain('internal + external')
    const off = within(eps).getByRole('listitem', { name: 'off' })
    expect(off.textContent).toContain('async, sync, sync-streaming')
    expect(within(off).getByText('Disabled')).toBeDefined()
    expect(screen.getByLabelText('Harness').textContent).toContain('ghcr.io/kagent-dev/kagent/app:0.7.0')
    expect(screen.queryByRole('combobox', { name: /Harness/ })).toBeNull()
  })

  it('no Admin connect on a Worker; the stored adminConnect is sent back unchanged (00 §27)', async () => {
    const obj = { ...worker({ modelRefs: [{ name: 'alpha' }] }), flags: { adminEdit: false, adminConnect: true } }
    serveWorker(alice, obj)
    const flagBodies: unknown[] = []
    server.use(
      http.put(api('/api/v1/workers/:name/flags'), async ({ request }) => {
        flagBodies.push(await request.json())
        return ok(obj)
      }),
    )
    renderAt('#/Worker/review')
    const group = await screen.findByRole('group', { name: 'Permissions' })
    expect(within(group).getAllByRole('checkbox').map((c) => c.closest('label')!.textContent!.trim())).toEqual(['Admin edit'])
    expect(screen.queryByRole('checkbox', { name: 'Admin connect' })).toBeNull()
    await userEvent.click(within(group).getByRole('checkbox', { name: 'Admin edit' }))
    await userEvent.click(screen.getByRole('button', { name: 'Save' }))
    await waitFor(() => expect(flagBodies).toHaveLength(1))
    expect(flagBodies[0]).toEqual({ adminEdit: true, adminConnect: true })
  })

  it('filter to: a path next to each GitRepository, sent trimmed; locked for users (adc-eye.1)', async () => {
    const bodies = serveWorker(alice, worker({ modelRefs: [{ name: 'alpha' }], gitRepositoryRefs: [{ name: 'docs', filterTo: 'guides' }] }))
    renderAt('#/Worker/review')
    const docs = await screen.findByRole('textbox', { name: 'Filter to (docs)' })
    expect((docs as HTMLInputElement).value).toBe('guides')
    fireEvent.change(screen.getByRole('combobox', { name: 'Add GitRepository…' }), { target: { value: 'app' } })
    fill(screen.getByRole('textbox', { name: 'Filter to (app)' }), ' /services/billing/ ')
    fill(docs, '')
    await userEvent.click(screen.getByRole('button', { name: 'Save' }))
    await waitFor(() => expect(bodies).toHaveLength(1))
    expect(specOf(bodies[0]!).gitRepositoryRefs).toEqual([{ name: 'docs' }, { name: 'app', filterTo: 'services/billing' }])
  })

  it('filter to on a locked GitRepository entry cannot be changed by a user (adc-eye.1)', async () => {
    serveWorker(alice, worker({ gitRepositoryRefs: [{ name: 'app', filterTo: 'src', adminRelate: true }] }, { editRelateFlags: false }))
    renderAt('#/Worker/review')
    const f = await screen.findByRole('textbox', { name: 'Filter to (app)' })
    expect(isDisabled(f)).toBe(true)
  })
})
