import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { describe, expect, it } from 'vitest'
import type { Schemas } from '../api/client.ts'
import { renderAt } from '../test/render.tsx'
import { alice, allowAll, api, metadata, ok, server, signedIn } from '../test/server.ts'

/** The MVP E45 fixture: Anthropic only (00 §21.7, §21.8). */
const providers: Schemas['Provider'][] = [
  {
    name: 'anthropic',
    models: ['claude-opus-4', 'claude-sonnet-4'],
    fields: [
      { name: 'maxTokens', type: 'integer' },
      { name: 'temperature', type: 'decimal', default: '1.0' },
      { name: 'thinking', type: 'boolean', default: false },
      { name: 'anthropicVersion', type: 'string', default: '2023-06-01', required: true },
    ],
  },
]

const credentials: Schemas['CredentialResource'][] = [
  { kind: 'Credential', metadata: metadata('anthropic-key'), flags: { adminEdit: true, adminConnect: false }, spec: { type: 'api-key' }, allowedActions: allowAll },
  { kind: 'Credential', metadata: metadata('hook'), flags: { adminEdit: true, adminConnect: false }, spec: { type: 'webhook-shared-secret' }, allowedActions: allowAll },
]

const stored: Schemas['ModelResource'] = {
  kind: 'Model',
  metadata: metadata('opus'),
  flags: { adminEdit: true, adminConnect: false },
  spec: {
    provider: 'anthropic',
    modelId: 'claude-opus-4',
    baseUrl: 'https://api.anthropic.com',
    credentialRef: { name: 'anthropic-key' },
    fields: { maxTokens: 1024, anthropicVersion: '2023-06-01' },
  },
  allowedActions: allowAll,
}

function serve() {
  const bodies: unknown[] = []
  server.use(
    ...signedIn(alice),
    http.get(api('/api/v1/models/providers'), () => ok(providers)),
    http.get(api('/api/v1/credentials'), () => ok({ items: credentials, commit: 'c1' })),
    http.get(api('/api/v1/models'), () => ok({ items: [stored], commit: 'c1' })),
    http.get(api('/api/v1/models/:name'), () => ok(stored)),
    http.get(api('/api/v1/models/:name/referrers'), () => ok({ referrers: [] })),
    http.post(api('/api/v1/models'), async ({ request }) => {
      bodies.push(await request.json())
      return HttpResponse.json(stored, { status: 201 })
    }),
    http.put(api('/api/v1/models/:name'), async ({ request }) => {
      bodies.push(await request.json())
      return ok(stored)
    }),
  )
  return bodies
}

const field = (name: RegExp | string) => screen.getByLabelText(name) as HTMLInputElement

describe('Model form (IT-UI-19)', () => {
  it('offers exactly Anthropic and its models, and one input per field', async () => {
    serve()
    renderAt('#/new/Model')
    const provider = await screen.findByRole('combobox', { name: 'Provider *' })
    expect(within(provider).getAllByRole('option').map((o) => o.textContent)).toEqual(['anthropic'])
    const model = screen.getByRole('combobox', { name: 'Model *' })
    expect(within(model).getAllByRole('option').map((o) => o.textContent)).toEqual(['claude-opus-4', 'claude-sonnet-4'])
    // maxTokens has no chart default: blank, no placeholder (00 §20.19).
    expect(field('maxTokens').value).toBe('')
    expect(field('maxTokens').placeholder).toBe('')
    expect(field('maxTokens').type).toBe('number')
    expect(field('temperature').placeholder).toBe('1.0')
    expect(field('thinking').tagName).toBe('SELECT')
    // A required field is pre-filled with its default.
    expect(field('anthropicVersion *').value).toBe('2023-06-01')
    expect(screen.getByText('https://')).toBeDefined()
    expect(screen.getByRole('group', { name: 'Credential' })).toBeDefined()
  })

  it('creates a Model; empty fields are not sent', async () => {
    const bodies = serve()
    renderAt('#/new/Model')
    await userEvent.type(await screen.findByRole('textbox', { name: /^Name/ }), 'sonnet')
    await userEvent.selectOptions(screen.getByRole('combobox', { name: 'Model *' }), 'claude-sonnet-4')
    await userEvent.type(field('API endpoint *'), 'api.anthropic.com')
    const cred = screen.getByRole('combobox', { name: 'Console Credential' })
    expect(within(cred).getAllByRole('option').map((o) => o.getAttribute('value'))).toEqual(['', 'anthropic-key'])
    await userEvent.selectOptions(cred, 'anthropic-key')
    await userEvent.type(field('temperature'), '0.5')
    await userEvent.click(screen.getByRole('button', { name: 'Create' }))
    await waitFor(() => expect(bodies).toHaveLength(1))
    expect(bodies[0]).toEqual({
      metadata: { name: 'sonnet' },
      flags: { adminEdit: true, adminConnect: false },
      spec: {
        provider: 'anthropic',
        modelId: 'claude-sonnet-4',
        baseUrl: 'https://api.anthropic.com',
        credentialRef: { name: 'anthropic-key' },
        fields: { temperature: '0.5', anthropicVersion: '2023-06-01' },
      },
    })
  })

  it('edits stored field values with their types; a blank maxTokens is dropped', async () => {
    const bodies = serve()
    renderAt('#/Model/opus')
    await waitFor(() => expect(field('maxTokens').value).toBe('1024'))
    await userEvent.clear(field('maxTokens'))
    await userEvent.selectOptions(field('thinking'), 'true')
    await userEvent.click(screen.getByRole('button', { name: 'Save' }))
    await waitFor(() => expect(bodies).toHaveLength(1))
    expect((bodies[0] as { spec: Schemas['ModelSpec'] }).spec.fields).toEqual({
      thinking: true,
      anthropicVersion: '2023-06-01',
    })
  })

  it('a Model holding a Credential cannot be deleted (UI-40)', async () => {
    serve()
    renderAt('#/Model/opus')
    const del = (await screen.findByRole('button', { name: 'Delete' })) as HTMLButtonElement
    expect(del.disabled).toBe(true)
    expect(screen.getByText("Credential 'anthropic-key'")).toBeDefined()
  })
})
