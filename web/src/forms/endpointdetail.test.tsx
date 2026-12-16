import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'
import type { Schemas } from '../api/client.ts'
import { renderAt } from '../test/render.tsx'
import { alice } from '../test/server.ts'
import { bothSides, endpoint, serveEndpoint } from './endpointFixtures.ts'

const urls: Schemas['EndpointUrls'] = {
  endpoint: 'ci-hooks',
  type: 'bearer-token',
  modes: ['async', 'sync', 'sync-streaming'],
  enabled: true,
  sides: [
    { side: 'internal', baseUrl: 'https://agents.internal.test' },
    { side: 'external', baseUrl: 'https://agents.example.com' },
  ],
  subscribers: [
    {
      worker: 'review',
      runtimeAgent: 'review-alpha',
      internal: 'https://agents.internal.test/ci-hooks/review-alpha',
      external: 'https://agents.example.com/ci-hooks/review-alpha',
    },
    { worker: 'review', runtimeAgent: 'review-beta', internal: 'https://agents.internal.test/ci-hooks/review-beta' },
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

describe('Endpoint detail (UI-22)', () => {
  it('shows type, modes, sides, subscribing Workers and URLs with copy buttons', async () => {
    const obj = endpoint({ type: 'bearer-token', secretRef: { name: 's', key: 'k' }, external: true })
    serveEndpoint(alice, obj, { cfg: bothSides, urls })
    const user = userEvent.setup()
    renderAt('#/Endpoint/ci-hooks')
    const card = await screen.findByRole('region', { name: 'Subscribers and URLs' })
    const sides = await within(card).findByRole('list', { name: 'Enabled sides' })
    expect(within(sides).getAllByRole('listitem').map((li) => li.textContent)).toEqual([
      'internal: https://agents.internal.test',
      'external: https://agents.example.com',
    ])
    expect(within(card).getByText(/async, sync, sync-streaming/, { selector: 'p' })).toBeDefined()
    const workers = within(card).getByRole('list', { name: 'Subscribing Workers' })
    expect(within(workers).getByRole('link', { name: 'review' }).getAttribute('href')).toBe('#/Worker/review')
    expect(urlEntries(card)).toEqual([
      ['review', 'review-alpha', 'bearer-token', 'async, sync, sync-streaming', 'internal', 'https://agents.internal.test/ci-hooks/review-alpha Copy'],
      ['review', 'review-alpha', 'bearer-token', 'async, sync, sync-streaming', 'external', 'https://agents.example.com/ci-hooks/review-alpha Copy'],
      ['review', 'review-beta', 'bearer-token', 'async, sync, sync-streaming', 'internal', 'https://agents.internal.test/ci-hooks/review-beta Copy'],
    ])
    expect(within(card).getAllByRole('button', { name: /^Copy / })).toHaveLength(3)
    await user.click(within(card).getByRole('button', { name: 'Copy https://agents.internal.test/ci-hooks/review-beta' }))
    expect(await navigator.clipboard.readText()).toBe('https://agents.internal.test/ci-hooks/review-beta')
  })

  it('a disabled Endpoint lists its subscribers without URLs', async () => {
    const obj = endpoint({ internal: false, external: false })
    serveEndpoint(alice, obj, {
      urls: { endpoint: 'ci-hooks', type: 'open', modes: ['async', 'sync', 'sync-streaming'], enabled: false, sides: [], subscribers: [{ worker: 'review', runtimeAgent: 'review-alpha' }] },
    })
    renderAt('#/Endpoint/ci-hooks')
    const card = await screen.findByRole('region', { name: 'Subscribers and URLs' })
    expect(await within(card).findByText('Disabled')).toBeDefined()
    expect(within(card).queryByRole('button', { name: /^Copy / })).toBeNull()
    expect(within(card).getByText('disabled — no URL')).toBeDefined()
  })
})
