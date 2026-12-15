import { fireEvent, render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { useState } from 'react'
import { describe, expect, it } from 'vitest'
import type { Schemas } from '../api/client.ts'
import { Picker, type PickerItem } from './Picker.tsx'

const LONG = 'A long description that would wrap over several lines in the row. '.repeat(4).trim()

const items: PickerItem[] = [
  { name: 'stub-open', flags: { adminEdit: true, adminConnect: false }, description: LONG },
  { name: 'stub-locked', flags: { adminEdit: true, adminConnect: true }, description: 'admins only' },
  { name: 'fable', flags: { adminEdit: false, adminConnect: false } },
]

type Ref = Schemas['WorkerRef']

function Harness(props: { isAdmin: boolean; initial?: Ref[]; original?: string[]; seen: Ref[][]; disabled?: boolean }) {
  const [sel, setSel] = useState<Ref[]>(props.initial ?? [])
  return (
    <Picker
      kind="Model"
      items={items}
      selected={sel}
      isAdmin={props.isAdmin}
      canEditRelate={props.isAdmin}
      original={new Set(props.original ?? [])}
      disabled={props.disabled}
      onChange={(s) => {
        props.seen.push(s)
        setSel(s)
      }}
    />
  )
}

const add = () => screen.getByRole('combobox', { name: 'Add Model…' }) as HTMLSelectElement
const option = (name: string) => within(add()).getByRole('option', { name: new RegExp(`^${name}`) }) as HTMLOptionElement
const optionNames = () => within(add()).getAllByRole('option').map((o) => (o as HTMLOptionElement).value).filter((v) => v !== '')
const row = (name: string) => within(screen.getByRole('list', { name: 'Attached Model' })).getByRole('listitem', { name })
const trash = (name: string) => screen.getByRole('button', { name: `Remove ${name}` }) as HTMLButtonElement

describe('picker (UI-5, UI-6, owner decision 2026-12-15)', () => {
  it('no checkbox per object: choosing in the Add drop-down attaches it; the drop-down offers only unattached objects', async () => {
    const seen: Ref[][] = []
    render(<Harness isAdmin={false} seen={seen} />)
    expect(screen.queryAllByRole('checkbox')).toHaveLength(0)
    expect(screen.getByText('No Model attached.')).toBeDefined()
    fireEvent.change(add(), { target: { value: 'stub-open' } })
    expect(seen.at(-1)).toEqual([{ name: 'stub-open' }])
    expect(add().value).toBe('')
    expect(optionNames()).toEqual(['stub-locked', 'fable'])
    fireEvent.change(add(), { target: { value: 'fable' } })
    expect(seen.at(-1)).toEqual([{ name: 'stub-open' }, { name: 'fable' }])
    expect(within(screen.getByRole('list', { name: 'Attached Model' })).getAllByRole('listitem').map((li) => li.getAttribute('aria-label'))).toEqual([
      'stub-open',
      'fable',
    ])
  })

  it('attached row: name links to the object page, one-line description with the full text as tooltip', () => {
    render(<Harness isAdmin initial={[{ name: 'stub-open' }]} seen={[]} />)
    const r = row('stub-open')
    expect(within(r).getByRole('link', { name: 'stub-open' }).getAttribute('href')).toBe('#/Model/stub-open')
    const desc = within(r).getByText(LONG)
    expect(desc.classList.contains('trunc')).toBe(true)
    expect(desc.getAttribute('title')).toBe(LONG)
  })

  it('trash removes the object, which is offered again in the drop-down', async () => {
    const seen: Ref[][] = []
    render(<Harness isAdmin={false} initial={[{ name: 'stub-open' }, { name: 'fable' }]} seen={seen} />)
    await userEvent.click(trash('stub-open'))
    expect(seen.at(-1)).toEqual([{ name: 'fable' }])
    expect(optionNames()).toContain('stub-open')
  })

  it('user: adminConnect objects are disabled options with the reason (IT-UI-03)', () => {
    const seen: Ref[][] = []
    render(<Harness isAdmin={false} seen={seen} />)
    const locked = option('stub-locked')
    expect(locked.disabled).toBe(true)
    expect(locked.textContent).toBe('stub-locked — admin connect only')
    expect(locked.getAttribute('title')).toBe("Only an admin can attach Model 'stub-locked' (adminConnect).")
    expect(option('stub-open').disabled).toBe(false)
  })

  it('admin: every object can be attached', () => {
    const seen: Ref[][] = []
    render(<Harness isAdmin seen={seen} />)
    expect(option('stub-locked').disabled).toBe(false)
    fireEvent.change(add(), { target: { value: 'stub-locked' } })
    expect(seen.at(-1)).toEqual([{ name: 'stub-locked' }])
  })

  it('user: an adminConnect object attached when the form loaded can be removed and attached again', async () => {
    const seen: Ref[][] = []
    render(<Harness isAdmin={false} initial={[{ name: 'stub-locked' }]} original={['stub-locked']} seen={seen} />)
    await userEvent.click(trash('stub-locked'))
    expect(seen.at(-1)).toEqual([])
    expect(option('stub-locked').disabled).toBe(false)
  })

  it('user: a relationship with Admin relate shows the lock and cannot be removed, with the reason; others can (UI-6)', async () => {
    const seen: Ref[][] = []
    render(<Harness isAdmin={false} initial={[{ name: 'stub-open', adminRelate: true }, { name: 'fable' }]} seen={seen} />)
    expect(trash('stub-open').disabled).toBe(true)
    expect(trash('stub-open').title).toMatch(/Locked by an admin/)
    expect(within(row('stub-open')).getByRole('img', { name: 'locked' })).toBeDefined()
    expect(within(row('fable')).queryByRole('img', { name: 'locked' })).toBeNull()
    expect((within(row('fable')).getByRole('checkbox', { name: /Admin relate/ }) as HTMLInputElement).disabled).toBe(true)
    await userEvent.click(trash('fable'))
    expect(seen.at(-1)).toEqual([{ name: 'stub-open', adminRelate: true }])
  })

  it('admin: Admin relate is set on that reference only', async () => {
    const seen: Ref[][] = []
    render(<Harness isAdmin initial={[{ name: 'stub-open' }, { name: 'fable' }]} seen={seen} />)
    await userEvent.click(within(row('fable')).getByRole('checkbox', { name: /Admin relate/ }))
    expect(seen.at(-1)).toEqual([{ name: 'stub-open' }, { name: 'fable', adminRelate: true }])
    expect(trash('stub-open').disabled).toBe(false)
  })

  it('a read-only Worker (adminEdit) disables adding and removing', () => {
    render(<Harness isAdmin={false} disabled initial={[{ name: 'fable' }]} seen={[]} />)
    expect(add().disabled).toBe(true)
    expect(trash('fable').disabled).toBe(true)
  })
})
