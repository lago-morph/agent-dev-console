import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { Schemas } from '../api/client.ts'
import { renderAt } from '../test/render.tsx'
import { alice, bob } from '../test/server.ts'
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
    await userEvent.type((await screen.findAllByRole('textbox', { name: /^Name/ }))[0]!, 'review')
    expect(screen.getByText('The system prompt is empty.')).toBeDefined()
    const add = screen.getByRole('combobox', { name: 'Prompt to add' })
    await userEvent.selectOptions(add, 'p-safety')
    await userEvent.click(screen.getByRole('button', { name: 'Add Prompt' }))
    await userEvent.click(screen.getByRole('button', { name: 'Add inline text' }))
    await userEvent.type(screen.getByRole('textbox', { name: 'Inline text' }), 'Review the diff.')
    await userEvent.selectOptions(add, 'p-base')
    await userEvent.click(screen.getByRole('button', { name: 'Add Prompt' }))
    // [p-safety, text, p-base] → move p-base up → [p-safety, p-base, text] → remove entry 1.
    await userEvent.click(screen.getByRole('button', { name: 'Move entry 3 up' }))
    await userEvent.click(screen.getByRole('button', { name: 'Remove entry 1' }))
    expect(entries()).toHaveLength(2)
    await userEvent.click(within(screen.getByRole('group', { name: 'Model picker' })).getByRole('checkbox', { name: 'alpha' }))
    await userEvent.click(screen.getByRole('button', { name: 'Create' }))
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
    const models = screen.getByRole('group', { name: 'Model picker' })
    expect(isDisabled(within(models).getByRole('checkbox', { name: 'beta' }))).toBe(true)
    expect(isDisabled(within(models).getByRole('checkbox', { name: 'alpha' }))).toBe(false)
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
    await userEvent.click(within(models).getByRole('checkbox', { name: 'beta' }))
    const row = within(models).getByRole('checkbox', { name: 'beta' }).closest('.picker-row') as HTMLElement
    await userEvent.click(within(row).getByRole('checkbox', { name: /Admin relate/ }))
    await userEvent.click(screen.getByRole('button', { name: 'Save' }))
    await waitFor(() => expect(bodies).toHaveLength(1))
    expect(specOf(bodies[0]!).modelRefs).toEqual([{ name: 'alpha' }, { name: 'beta', adminRelate: true }])
  })

  it('adminConnect objects are greyed for users in the pickers (IT-UI-03)', async () => {
    serveWorker(bob, worker({}))
    renderAt('#/new/Worker')
    const models = await screen.findByRole('group', { name: 'Model picker' })
    const locked = within(models).getByRole('checkbox', { name: 'stub-locked' })
    expect(isDisabled(locked)).toBe(true)
    expect(locked.getAttribute('aria-disabled')).toBe('true')
    await userEvent.click(locked)
    expect((locked as HTMLInputElement).checked).toBe(false)
    const option = within(screen.getByRole('combobox', { name: 'Prompt to add' })).getByRole('option', { name: /p-locked/ }) as HTMLOptionElement
    expect(option.disabled).toBe(true)
  })

  it('adminConnect objects are selectable for admins (IT-UI-03)', async () => {
    serveWorker(alice, worker({}))
    renderAt('#/new/Worker')
    const models = await screen.findByRole('group', { name: 'Model picker' })
    expect(isDisabled(within(models).getByRole('checkbox', { name: 'stub-locked' }))).toBe(false)
  })

  it('Endpoint picker shows type, modes and sides, disabled marked; harness read-only (UI-7, FR-077)', async () => {
    serveWorker(alice, worker({}))
    renderAt('#/new/Worker')
    const eps = await screen.findByRole('group', { name: 'Endpoint picker' })
    const hooks = within(eps).getByRole('checkbox', { name: 'hooks' }).closest('label') as HTMLElement
    expect(hooks.textContent).toContain('webhook')
    expect(hooks.textContent).toContain('async')
    expect(hooks.textContent).toContain('internal + external')
    const off = within(eps).getByRole('checkbox', { name: 'off' }).closest('label') as HTMLElement
    expect(off.textContent).toContain('async, sync, sync-streaming')
    expect(within(off).getByText('Disabled')).toBeDefined()
    expect(screen.getByLabelText('Harness').textContent).toContain('ghcr.io/kagent-dev/kagent/app:0.7.0')
    expect(screen.queryByRole('combobox', { name: /Harness/ })).toBeNull()
  })
})
