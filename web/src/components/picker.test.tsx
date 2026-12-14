import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { useState } from 'react'
import { describe, expect, it } from 'vitest'
import type { Schemas } from '../api/client.ts'
import { Picker, type PickerItem } from './Picker.tsx'

const items: PickerItem[] = [
  { name: 'stub-open', flags: { adminEdit: true, adminConnect: false } },
  { name: 'stub-locked', flags: { adminEdit: true, adminConnect: true }, description: 'admins only' },
  { name: 'fable', flags: { adminEdit: false, adminConnect: false } },
]

type Ref = Schemas['WorkerRef']

function Harness(props: { isAdmin: boolean; initial?: Ref[]; original?: string[]; seen: Ref[][] }) {
  const [sel, setSel] = useState<Ref[]>(props.initial ?? [])
  return (
    <Picker
      kind="Model"
      items={items}
      selected={sel}
      isAdmin={props.isAdmin}
      canEditRelate={props.isAdmin}
      original={new Set(props.original ?? [])}
      onChange={(s) => {
        props.seen.push(s)
        setSel(s)
      }}
    />
  )
}

const box = (name: string) => screen.getByRole('checkbox', { name }) as HTMLInputElement

describe('picker (UI-5, IT-UI-03)', () => {
  it('user: adminConnect items greyed, aria-disabled, not selectable by click or keyboard, with the tooltip', async () => {
    const seen: Ref[][] = []
    render(<Harness isAdmin={false} seen={seen} />)
    const locked = box('stub-locked')
    expect(locked.disabled).toBe(true)
    expect(locked.getAttribute('aria-disabled')).toBe('true')
    const label = locked.closest('label')!
    expect(label.classList.contains('unavailable')).toBe(true)
    expect(label.getAttribute('title')).toBe("Only an admin can attach Model 'stub-locked' (adminConnect).")
    await userEvent.click(locked)
    locked.focus()
    await userEvent.keyboard(' ')
    await userEvent.keyboard('{Enter}')
    expect(locked.checked).toBe(false)
    expect(seen).toEqual([])
    await userEvent.click(box('stub-open'))
    await userEvent.click(box('fable'))
    expect(seen.at(-1)).toEqual([{ name: 'stub-open' }, { name: 'fable' }])
  })

  it('admin: every item selectable', async () => {
    const seen: Ref[][] = []
    render(<Harness isAdmin seen={seen} />)
    await userEvent.click(box('stub-locked'))
    expect(seen.at(-1)).toEqual([{ name: 'stub-locked' }])
  })

  it('user: an adminConnect item attached when the form loaded stays attached and can be removed', async () => {
    const seen: Ref[][] = []
    render(<Harness isAdmin={false} initial={[{ name: 'stub-locked' }]} original={['stub-locked']} seen={seen} />)
    expect(box('stub-locked').disabled).toBe(false)
    await userEvent.click(box('stub-locked'))
    expect(seen.at(-1)).toEqual([])
  })

  it('user: a relationship with Admin relate cannot be removed; others can (UI-6)', async () => {
    const seen: Ref[][] = []
    render(
      <Harness isAdmin={false} initial={[{ name: 'stub-open', adminRelate: true }, { name: 'fable' }]} seen={seen} />,
    )
    expect(box('stub-open').disabled).toBe(true)
    expect(screen.getAllByRole('img', { name: 'locked' })).toHaveLength(1)
    await userEvent.click(box('fable'))
    expect(seen.at(-1)).toEqual([{ name: 'stub-open', adminRelate: true }])
  })

  it('admin: Admin relate is set on that reference only', async () => {
    const seen: Ref[][] = []
    render(<Harness isAdmin initial={[{ name: 'stub-open' }, { name: 'fable' }]} seen={seen} />)
    const relates = screen.getAllByRole('checkbox', { name: /Admin relate/ })
    expect(relates).toHaveLength(2)
    await userEvent.click(relates[1])
    expect(seen.at(-1)).toEqual([{ name: 'stub-open' }, { name: 'fable', adminRelate: true }])
  })
})
