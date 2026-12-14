import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { describe, expect, it } from 'vitest'
import type { Schemas } from '../api/client.ts'
import { renderAt } from '../test/render.tsx'
import { allowAll, api, bob, metadata, ok, server, signedIn } from '../test/server.ts'

const stored: Schemas['PromptResource'] = {
  kind: 'Prompt',
  metadata: metadata('base'),
  flags: { adminEdit: false, adminConnect: false },
  spec: { text: 'Be brief.' },
  allowedActions: allowAll,
}

function serve() {
  const bodies: unknown[] = []
  server.use(
    ...signedIn(bob),
    http.get(api('/api/v1/prompts'), () => ok({ items: [stored], commit: 'c1' })),
    http.get(api('/api/v1/prompts/:name'), ({ params }) =>
      ok({ ...stored, metadata: metadata(String(params.name)) }),
    ),
    http.get(api('/api/v1/prompts/:name/referrers'), () => ok({ referrers: [] })),
    http.post(api('/api/v1/prompts'), async ({ request }) => {
      bodies.push(await request.json())
      return HttpResponse.json({ ...stored, metadata: metadata('tone') }, { status: 201 })
    }),
    http.put(api('/api/v1/prompts/:name'), async ({ request }) => {
      bodies.push(await request.json())
      return ok(stored)
    }),
  )
  return bodies
}

describe('Prompt form', () => {
  it('creates a Prompt as a user with the shipped defaults', async () => {
    const bodies = serve()
    renderAt('#/new/Prompt')
    await userEvent.type(await screen.findByRole('textbox', { name: /^Name/ }), 'tone')
    await userEvent.type(screen.getByRole('textbox', { name: 'Text *' }), 'Answer in English.')
    expect(screen.getByText('18 / 65536 bytes')).toBeDefined()
    expect(screen.getByText('* required')).toBeDefined()
    await userEvent.click(screen.getByRole('button', { name: 'Create' }))
    await waitFor(() => expect(bodies).toHaveLength(1))
    expect(bodies[0]).toEqual({
      metadata: { name: 'tone' },
      flags: { adminEdit: false, adminConnect: false },
      spec: { text: 'Answer in English.' },
    })
  })

  it('edits the text of a stored Prompt', async () => {
    const bodies = serve()
    renderAt('#/Prompt/base')
    const text = await screen.findByRole('textbox', { name: 'Text *' })
    expect((text as HTMLTextAreaElement).value).toBe('Be brief.')
    expect(screen.getByText('Editing this Prompt changes every Worker that references it.')).toBeDefined()
    await userEvent.clear(text)
    await userEvent.type(text, 'Be kind.')
    await userEvent.click(screen.getByRole('button', { name: 'Save' }))
    await waitFor(() => expect(bodies).toHaveLength(1))
    expect(bodies[0]).toEqual({ metadata: { name: 'base' }, spec: { text: 'Be kind.' } })
  })

  it('marks a text over the configured limit', async () => {
    serve()
    renderAt('#/new/Prompt')
    const text = await screen.findByRole('textbox', { name: 'Text *' })
    await userEvent.click(text)
    await userEvent.paste('é'.repeat(32769))
    expect(screen.getByText('65538 / 65536 bytes').classList.contains('over')).toBe(true)
  })
})
