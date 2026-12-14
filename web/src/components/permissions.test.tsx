import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'
import { config } from '../test/server.ts'
import { NAV_KINDS } from '../api/kinds.ts'
import { defaultFlags } from './flags.ts'
import { AdminRelate, PermissionCheckboxes } from './permissions.tsx'

const combos = [
  { adminEdit: false, adminConnect: false },
  { adminEdit: true, adminConnect: false },
  { adminEdit: false, adminConnect: true },
  { adminEdit: true, adminConnect: true },
]

describe('permission checkboxes (UI-3)', () => {
  it.each(combos)('user: greyed, showing the flags %o and the reason (IT-UI-01)', (flags) => {
    render(<PermissionCheckboxes flags={flags} canChange={false} onChange={() => {}} />)
    const edit = screen.getByRole('checkbox', { name: 'Admin edit' }) as HTMLInputElement
    const connect = screen.getByRole('checkbox', { name: 'Admin connect' }) as HTMLInputElement
    for (const box of [edit, connect]) {
      expect(box.disabled).toBe(true)
      expect(box.getAttribute('aria-disabled')).toBe('true')
    }
    expect(edit.checked).toBe(flags.adminEdit)
    expect(connect.checked).toBe(flags.adminConnect)
    expect(screen.getByText('Only an admin can change the permission flags.')).toBeDefined()
    expect(screen.queryByRole('checkbox', { name: /Admin relate/ })).toBeNull()
  })

  it('admin: enabled and toggling reports the new flags (IT-UI-02)', async () => {
    const onChange = vi.fn()
    render(<PermissionCheckboxes flags={combos[0]} canChange onChange={onChange} />)
    const edit = screen.getByRole('checkbox', { name: 'Admin edit' }) as HTMLInputElement
    expect(edit.disabled).toBe(false)
    await userEvent.click(edit)
    expect(onChange).toHaveBeenLastCalledWith({ adminEdit: true, adminConnect: false })
    await userEvent.click(screen.getByRole('checkbox', { name: 'Admin connect' }))
    expect(onChange).toHaveBeenLastCalledWith({ adminEdit: false, adminConnect: true })
    expect(screen.queryByText('Only an admin can change the permission flags.')).toBeNull()
  })

  it('create forms start from the configured kind defaults (IT-UI-02, shipped and variant K)', () => {
    const shipped = config()
    expect(NAV_KINDS.map((k) => [k, defaultFlags(k, shipped).adminEdit])).toEqual([
      ['Worker', false],
      ['Prompt', false],
      ['Model', true],
      ['Connection', true],
      ['Endpoint', true],
      ['GitRepository', true],
      ['Credential', true],
    ])
    const k = config()
    k.kindDefaults.endpoint = { permissions: { adminEdit: false, adminConnect: false }, adminOnlyCreate: false }
    k.kindDefaults.credential = { permissions: { adminEdit: false, adminConnect: false }, adminOnlyCreate: false }
    expect(defaultFlags('Endpoint', k).adminEdit).toBe(false)
    expect(defaultFlags('Credential', k).adminEdit).toBe(false)
  })
})

describe('Admin relate (UI-6, IT-UI-07 component part)', () => {
  it('admin: enabled, no lock', async () => {
    const onChange = vi.fn()
    render(<AdminRelate checked canEdit onChange={onChange} />)
    const box = screen.getByRole('checkbox', { name: /Admin relate/ }) as HTMLInputElement
    expect(box.disabled).toBe(false)
    expect(screen.queryByRole('img', { name: 'locked' })).toBeNull()
    await userEvent.click(box)
    expect(onChange).toHaveBeenCalledWith(false)
  })

  it('user: greyed; a lock only when set', () => {
    const { rerender } = render(<AdminRelate checked canEdit={false} onChange={() => {}} />)
    const box = screen.getByRole('checkbox', { name: /Admin relate/ }) as HTMLInputElement
    expect(box.disabled).toBe(true)
    expect(box.checked).toBe(true)
    expect(screen.getByRole('img', { name: 'locked' })).toBeDefined()
    rerender(<AdminRelate checked={false} canEdit={false} onChange={() => {}} />)
    expect(screen.queryByRole('img', { name: 'locked' })).toBeNull()
  })
})
