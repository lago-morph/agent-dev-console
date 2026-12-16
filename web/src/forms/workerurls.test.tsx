import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'
import type { Schemas } from '../api/client.ts'
import { renderAt } from '../test/render.tsx'
import { alice } from '../test/server.ts'
import { serveWorker, worker } from './workerFixtures.ts'

const urls: Schemas['WorkerEndpoints'] = {
  worker: 'review',
  protocol: 'a2a',
  requestForms: { async: 'SendMessage', sync: 'SendMessage', 'sync-streaming': 'SendStreamingMessage' },
  modelNote: '',
  hints: ['WebhookInputOnly'],
  runtimeAgents: [
    {
      name: 'review-alpha',
      model: 'alpha',
      modelBaseUrl: 'https://api.anthropic.com/v1',
      endpointUrls: [
        {
          endpoint: 'hooks',
          type: 'webhook',
          modes: ['async'],
          internal: 'https://agents.internal.test/hooks/review-alpha',
          external: 'https://agents.example.com/hooks/review-alpha',
        },
        { endpoint: 'off', type: 'open', modes: ['async', 'sync', 'sync-streaming'], disabled: true },
      ],
    },
  ],
}


/** One URL entry as [name, Runtime Agent, type, modes, side, URL] (urls.tsx list layout). */
function urlEntries(card: HTMLElement): string[][] {
  const list = within(card).getByRole('list', { name: 'URLs' })
  return within(list)
    .getAllByRole('listitem')
    .map((li) => {
      const head = [...li.querySelectorAll('.url-head > span:not([aria-hidden])')].map((s) => s.textContent ?? '')
      if (head.length === 4) head.push('—')
      return [...head, li.querySelector('.url-value')?.textContent ?? '']
    })
}

describe('Worker Endpoint URLs (UI-17)', () => {
  it('lists per Runtime Agent and Endpoint the URL of each side with copy buttons; disabled without URL', async () => {
    serveWorker(alice, worker({ modelRefs: [{ name: 'alpha' }], endpointRefs: [{ name: 'hooks' }, { name: 'off' }] }), urls)
    const user = userEvent.setup()
    renderAt('#/Worker/review')
    const card = await screen.findByRole('region', { name: 'Endpoint URLs' })
    await within(card).findByRole('list', { name: 'URLs' })
    const rows = within(card).getAllByRole('listitem')
    expect(urlEntries(card)).toEqual([
      ['hooks', 'review-alpha', 'webhook', 'async (input only)', 'internal', 'https://agents.internal.test/hooks/review-alpha Copy'],
      ['hooks', 'review-alpha', 'webhook', 'async (input only)', 'external', 'https://agents.example.com/hooks/review-alpha Copy'],
      ['off', 'review-alpha', 'open', 'async, sync, sync-streaming', '—', 'disabled — no URL'],
    ])
    expect(within(card).getByText(/A2A-Version: 1.0/)).toBeDefined()
    expect(within(card).getByText(/input only, no result retrieval/)).toBeDefined()
    await user.click(within(card).getByRole('button', { name: 'Copy https://agents.example.com/hooks/review-alpha' }))
    expect(await navigator.clipboard.readText()).toBe('https://agents.example.com/hooks/review-alpha')
    expect(within(rows[1]!).getByRole('status').textContent).toBe('copied')
  })

  it('a Worker without Models has no URLs and says why', async () => {
    serveWorker(alice, worker({}))
    renderAt('#/Worker/review')
    const card = await screen.findByRole('region', { name: 'Endpoint URLs' })
    expect(await within(card).findByText(/has no Models, so it has no Runtime Agents/)).toBeDefined()
    expect(within(card).queryByRole('list', { name: 'URLs' })).toBeNull()
  })
})
