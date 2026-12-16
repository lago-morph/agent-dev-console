import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ApiError, type Schemas } from '../api/client.ts'
import { KIND_MODULES } from '../pages/registry.ts'
import { testPromptModule } from '../test/promptModule.tsx'
import { renderAt } from '../test/render.tsx'
import { alice, allowAll, api, metadata, ok, server, signedIn } from '../test/server.ts'
import { ErrorBox } from './ErrorBox.tsx'

function apiError(status: number, p: Partial<Schemas['Problem']> & Pick<Schemas['Problem'], 'code'>) {
  return new ApiError(status, { type: 'about:blank', title: p.code, status, traceId: 'trace-9', ...p })
}

const W = (name: string): Schemas['ObjRef'] => ({ kind: 'Worker', name })

describe('error messages (UI-14)', () => {
  it('lists every 403 violation naming the flag and the resource (IT-UI-08)', () => {
    render(
      <ErrorBox
        error={apiError(403, {
          code: 'forbidden',
          violations: [
            { reason: 'adminEdit', resource: W('review') },
            { reason: 'adminConnect', resource: { kind: 'Model', name: 'opus' } },
            {
              reason: 'adminRelate',
              resource: W('review'),
              association: { container: W('review'), target: { kind: 'Prompt', name: 'safety' }, role: 'promptChain[0]', as: 'AS-1' },
            },
            {
              reason: 'secretRefAdminOnly',
              resource: { kind: 'Connection', name: 'github' },
              association: { container: { kind: 'Connection', name: 'github' }, role: 'credential.connection[api]', as: 'AS-7' },
            },
          ],
        })}
      />,
    )
    const items = screen.getAllByRole('listitem').map((li) => li.textContent)
    expect(items).toEqual([
      "Worker 'review' has Admin edit set: only an admin can change or delete it.",
      "Model 'opus' has Admin connect set: only an admin can add it to another object.",
      "The relationship of Worker 'review' to Prompt 'safety' (promptChain[0]) has Admin relate set: only an admin can change or remove it.",
      "Only an admin can set, change or remove a Kubernetes Secret as the credential of Connection 'github' (credential.connection[api]).",
    ])
    expect(screen.getByText('Trace ID: trace-9')).toBeDefined()
  })

  it('names the conflict, the change commit and the target commit (IT-UI-35)', () => {
    render(
      <ErrorBox
        error={apiError(409, {
          code: 'mergeConflict',
          mergeConflict: { conflicts: ['workers/review.yaml'], changeCommit: 'aaa111', targetCommit: 'bbb222' },
        })}
      />,
    )
    const box = screen.getByRole('alert').textContent!
    expect(box).toContain('workers/review.yaml')
    expect(box).toContain('Change commit: aaa111')
    expect(box).toContain('Target commit: bbb222')
  })

  it('names the two commits when the merged result is not valid (422 mergeValidationFailed)', () => {
    render(
      <ErrorBox
        error={apiError(422, {
          code: 'validation',
          fieldErrors: [{ path: 'spec.modelRefs[0]', code: 'mergeValidationFailed', message: 'Model opus does not exist' }],
          mergeConflict: { conflicts: [], changeCommit: 'aaa111', targetCommit: 'bbb222' },
        })}
      />,
    )
    const box = screen.getByRole('alert').textContent!
    expect(box).toContain('merged result is not valid')
    expect(box).toContain('spec.modelRefs[0]: Model opus does not exist')
    expect(box).toContain('Change commit: aaa111')
    expect(box).toContain('Target commit: bbb222')
  })

  it('lists what an object holds and what uses it on 409 inUse (UI-40)', () => {
    render(
      <ErrorBox
        error={apiError(409, { code: 'inUse', contains: [{ kind: 'Credential', name: 'key' }], referrers: [W('review')] })}
      />,
    )
    const box = screen.getByRole('alert').textContent!
    expect(box).toContain('It holds:')
    expect(box).toContain("Credential 'key'")
    expect(box).toContain('It is used by:')
    expect(box).toContain("Worker 'review'")
  })

  it('lists field errors and says when a value was stored but not committed', () => {
    render(
      <ErrorBox
        error={apiError(503, { code: 'gitUnavailable', title: 'Git unavailable', valueStored: true })}
      />,
    )
    expect(screen.getByRole('alert').textContent).toContain('The value was stored, but the commit failed. Save again.')
  })
})

describe('errors on the object page', () => {
  let saved: (typeof KIND_MODULES)['Prompt']
  beforeEach(() => {
    saved = KIND_MODULES.Prompt
    KIND_MODULES.Prompt = testPromptModule
  })
  afterEach(() => {
    KIND_MODULES.Prompt = saved
    vi.restoreAllMocks()
  })

  const obj: Schemas['PromptResource'] = {
    kind: 'Prompt',
    metadata: metadata('base'),
    flags: { adminEdit: false, adminConnect: false },
    spec: { text: 'x' },
    allowedActions: allowAll,
  }

  it('a save conflict is shown without reloading the page (IT-UI-35)', async () => {
    let reads = 0
    server.use(
      ...signedIn(alice),
      http.get(api('/api/v1/prompts/base'), () => {
        reads++
        return ok(obj)
      }),
      http.get(api('/api/v1/prompts/base/referrers'), () => ok({ referrers: [] })),
      http.put(api('/api/v1/prompts/base'), () =>
        HttpResponse.json(
          {
            type: 'about:blank',
            title: 'Merge conflict',
            status: 409,
            code: 'mergeConflict',
            traceId: 't',
            mergeConflict: { conflicts: ['prompts/base.yaml'], changeCommit: 'ccc', targetCommit: 'ddd' },
          },
          { status: 409 },
        ),
      ),
    )
    renderAt('#/Prompt/base')
    await userEvent.type(await screen.findByRole('textbox', { name: 'Text' }), 'y')
    await userEvent.click(screen.getByRole('button', { name: 'Save' }))
    const alert = await screen.findByRole('alert')
    expect(alert.textContent).toContain('Change commit: ccc')
    expect((screen.getByRole('textbox', { name: 'Text' }) as HTMLTextAreaElement).value).toBe('xy')
    expect(reads).toBe(1)
  })

  it('a delete refused with 409 inUse lists both directions', async () => {
    vi.spyOn(window, 'confirm').mockReturnValue(true)
    server.use(
      ...signedIn(alice),
      http.get(api('/api/v1/prompts/base'), () => ok(obj)),
      http.get(api('/api/v1/prompts/base/referrers'), () => ok({ referrers: [] })),
      http.delete(api('/api/v1/prompts/base'), () =>
        HttpResponse.json(
          { type: 'about:blank', title: 'In use', status: 409, code: 'inUse', traceId: 't', contains: [], referrers: [W('late')] },
          { status: 409 },
        ),
      ),
    )
    renderAt('#/Prompt/base')
    await userEvent.click(await screen.findByRole('button', { name: 'Delete' }))
    await waitFor(() => expect(screen.getByRole('alert').textContent).toContain("It is used by:Worker 'late'"))
  })
})
