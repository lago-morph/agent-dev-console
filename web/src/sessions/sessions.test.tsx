import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { Schemas } from '../api/client.ts'
import { serveWorker, worker } from '../forms/workerFixtures.ts'
import { renderAt } from '../test/render.tsx'
import { alice, api, bob, ok, problem, server } from '../test/server.ts'
import { Markdown } from './Markdown.tsx'
import { NOT_EDITABLE_REASON } from './WorkerSessions.tsx'

const summaries: Schemas['WorkerSessionSummary'][] = [
  {
    id: 's-new',
    runtimeAgent: 'review-alpha',
    model: 'alpha',
    endpoint: 'hooks',
    started: '2026-12-15T10:02:00Z',
    lastActivity: '2026-12-15T10:05:00Z',
  },
  {
    id: 's-old',
    runtimeAgent: 'review-beta',
    model: 'beta',
    endpoint: 'off',
    started: '2026-12-14T09:00:00Z',
    lastActivity: '2026-12-14T09:01:00Z',
  },
]

const session: Schemas['WorkerSession'] = {
  ...summaries[0]!,
  events: [
    { time: '2026-12-15T10:02:00Z', kind: 'message', role: 'user', text: 'Review **PR 7** <script>alert(1)</script>' },
    { kind: 'thought', role: 'agent', text: 'Look at the diff first.' },
    { time: '2026-12-15T10:03:00Z', kind: 'toolCall', tool: 'get_pr', callId: 'c1', data: '{"n":7}' },
    { kind: 'toolResult', tool: 'get_pr', callId: 'c1', data: '{"ok":true}' },
    { time: '2026-12-15T10:05:00Z', kind: 'message', role: 'agent', text: 'LGTM:\n\n- tests pass\n- `go vet` clean' },
    { kind: 'status', text: 'completed' },
  ],
}

/** The session handlers; returns the query formats the transcript endpoint was called with. */
function serveSessions(list: Schemas['WorkerSessionSummary'][] = summaries) {
  const formats: string[] = []
  server.use(
    http.get(api('/api/v1/workers/:name/sessions'), () => ok({ worker: 'review', items: list })),
    http.get(api('/api/v1/workers/:name/sessions/:id'), ({ request }) => {
      const format = new URL(request.url).searchParams.get('format') ?? 'json'
      formats.push(format)
      if (format === 'jsonl') {
        return new HttpResponse('{"id":"t1"}\n{"id":"t2"}\n', { headers: { 'Content-Type': 'application/jsonl' } })
      }
      return ok(session)
    }),
  )
  return formats
}

async function openSessions(user: ReturnType<typeof userEvent.setup>) {
  const card = await screen.findByRole('region', { name: 'Sessions' })
  await user.click(within(card).getByRole('button', { name: 'Sessions' }))
  return screen.getByRole('dialog', { name: 'Sessions of review' })
}

afterEach(() => {
  vi.restoreAllMocks()
})

describe('Worker sessions (UI-56)', () => {
  it('lists the sessions newest first; an editor opens a transcript and downloads the JSONL', async () => {
    serveWorker(bob, worker({ modelRefs: [{ name: 'alpha' }] }))
    const formats = serveSessions()
    const user = userEvent.setup()
    renderAt('#/Worker/review')
    const dialog = await openSessions(user)
    const table = await within(dialog).findByRole('table', { name: 'Sessions' })
    const rows = within(table).getAllByRole('row').slice(1)
    expect(rows.map((r) => within(r).getAllByRole('cell').slice(2).map((c) => c.textContent))).toEqual([
      ['review-alpha / alpha', 'hooks'],
      ['review-beta / beta', 'off'],
    ])
    expect(within(dialog).queryByText(NOT_EDITABLE_REASON)).toBeNull()

    await user.click(within(rows[0]!).getByRole('button'))
    const transcript = await within(dialog).findByLabelText('Transcript')
    const userMsg = within(transcript).getByLabelText('User message')
    expect(within(userMsg).getByText('PR 7').tagName).toBe('STRONG')
    // Raw HTML is text, never markup.
    expect(userMsg.textContent).toContain('<script>alert(1)</script>')
    expect(userMsg.querySelector('script')).toBeNull()
    const agentMsg = within(transcript).getByLabelText('Agent message')
    expect(within(agentMsg).getAllByRole('listitem').map((li) => li.textContent)).toEqual(['tests pass', 'go vet clean'])
    expect(within(agentMsg).getByText('go vet').tagName).toBe('CODE')
    const call = within(transcript).getByText('Tool call:').closest('details')!
    expect(call.open).toBe(false)
    expect(call.querySelector('pre')!.textContent).toBe('{\n  "n": 7\n}')
    expect(within(transcript).getByText('Tool result:')).toBeDefined()
    expect(within(transcript).getByText(/Status: completed/)).toBeDefined()

    const created: Blob[] = []
    URL.createObjectURL = vi.fn((b: Blob) => {
      created.push(b)
      return 'blob:x'
    })
    URL.revokeObjectURL = vi.fn()
    const click = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (this: HTMLAnchorElement) {
      expect(this.download).toBe('review-s-new.jsonl')
    })
    await user.click(within(dialog).getByRole('button', { name: 'Download JSONL' }))
    await vi.waitFor(() => expect(click).toHaveBeenCalledTimes(1))
    expect(await created[0]!.text()).toBe('{"id":"t1"}\n{"id":"t2"}\n')
    expect(formats).toEqual(['json', 'jsonl'])

    await user.click(within(dialog).getByRole('button', { name: '← All sessions' }))
    expect(await within(dialog).findByRole('table', { name: 'Sessions' })).toBeDefined()
    await user.keyboard('{Escape}')
    expect(screen.queryByRole('dialog')).toBeNull()
  })

  it('a user who may not edit the Worker sees the list only, rows not selectable, with the reason', async () => {
    serveWorker(bob, worker({ modelRefs: [{ name: 'alpha' }] }, { update: false }))
    const formats = serveSessions()
    const user = userEvent.setup()
    renderAt('#/Worker/review')
    const dialog = await openSessions(user)
    const table = await within(dialog).findByRole('table', { name: 'Sessions' })
    expect(within(dialog).getByText(NOT_EDITABLE_REASON)).toBeDefined()
    expect(within(table).queryAllByRole('button')).toEqual([])
    await user.click(within(table).getAllByRole('row')[1]!)
    expect(within(dialog).queryByLabelText('Transcript')).toBeNull()
    expect(within(dialog).queryByRole('button', { name: 'Download JSONL' })).toBeNull()
    expect(formats).toEqual([])
  })

  it('shows the empty state, and an error with Retry', async () => {
    serveWorker(alice, worker({}))
    serveSessions([])
    const user = userEvent.setup()
    renderAt('#/Worker/review')
    const dialog = await openSessions(user)
    expect(await within(dialog).findByText('No sessions recorded for this Worker.')).toBeDefined()
    await user.click(within(dialog).getByRole('button', { name: 'Close' }))

    let fail = true
    server.use(
      http.get(api('/api/v1/workers/:name/sessions'), () => (fail ? problem(503, 'internal') : ok({ worker: 'review', items: summaries }))),
    )
    const again = await openSessions(user)
    const alert = await within(again).findByRole('alert')
    fail = false
    await user.click(within(alert).getByRole('button', { name: 'Retry' }))
    expect(await within(again).findByRole('table', { name: 'Sessions' })).toBeDefined()
  })
})

describe('Markdown (UI-56: safe, no raw HTML)', () => {
  it('renders headings, code blocks and safe links only', () => {
    const { container } = render(
      <Markdown text={'# Title\n\n```\n<b>x</b>\n```\n\n[ok](https://example.com) [bad](javascript:alert(1)) <img src=x onerror=alert(1)>\n1. one\n2. two'} />,
    )
    expect(container.querySelector('h4')!.textContent).toBe('Title')
    expect(container.querySelector('pre code')!.textContent).toBe('<b>x</b>')
    const links = [...container.querySelectorAll('a')]
    expect(links.map((a) => a.getAttribute('href'))).toEqual(['https://example.com'])
    expect(links[0]!.rel).toBe('noopener noreferrer')
    expect(container.querySelector('img')).toBeNull()
    expect(container.textContent).toContain('[bad](javascript:alert(1))')
    expect([...container.querySelectorAll('ol li')].map((li) => li.textContent)).toEqual(['one', 'two'])
  })
})
