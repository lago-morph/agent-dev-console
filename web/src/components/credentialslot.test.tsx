import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { useState } from 'react'
import { describe, expect, it } from 'vitest'
import type { Schemas } from '../api/client.ts'
import { allowAll, metadata } from '../test/server.ts'
import { CredentialSlot, SECRET_ADMIN_ONLY, SECRET_HELD_ADMIN_ONLY, type CredentialSlotValue } from './CredentialSlot.tsx'

function cred(name: string, type: Schemas['CredentialType'], adminConnect = false): Schemas['CredentialResource'] {
  return {
    kind: 'Credential',
    metadata: metadata(name),
    flags: { adminEdit: true, adminConnect },
    spec: { type },
    allowedActions: allowAll,
  }
}

const credentials = [cred('gh-token', 'bearer-token'), cred('ops-token', 'bearer-token', true), cred('hook', 'webhook-shared-secret')]

function Harness(props: {
  isAdmin: boolean
  initial?: CredentialSlotValue
  relate?: boolean
  seen: CredentialSlotValue[]
  withChildren?: boolean
  storedSecret?: boolean
}) {
  const [v, setV] = useState<CredentialSlotValue>(props.initial ?? {})
  const [relate, setRelate] = useState(props.relate ?? false)
  return (
    <CredentialSlot
      value={v}
      onChange={(x) => {
        props.seen.push(x)
        setV(x)
      }}
      adminRelate={relate}
      onAdminRelateChange={setRelate}
      canEditRelate={props.isAdmin}
      isAdmin={props.isAdmin}
      credentials={credentials}
      allowedTypes={['bearer-token']}
      storedSecret={props.storedSecret}
    >
      {props.withChildren === true && <input aria-label="Header name" defaultValue="Authorization" />}
    </CredentialSlot>
  )
}

describe('credential slot (IT-UI-30, IT-UI-29)', () => {
  it('offers a console Credential or a Secret name + key; switching clears the other', async () => {
    const seen: CredentialSlotValue[] = []
    render(<Harness isAdmin seen={seen} />)
    await userEvent.selectOptions(screen.getByRole('combobox', { name: 'Console Credential' }), 'gh-token')
    expect(seen.at(-1)).toEqual({ credentialRef: { name: 'gh-token' } })
    await userEvent.click(screen.getByRole('radio', { name: 'Kubernetes Secret' }))
    expect(seen.at(-1)).toEqual({})
    expect(screen.queryByRole('combobox', { name: 'Console Credential' })).toBeNull()
    await userEvent.type(screen.getByRole('textbox', { name: 'Secret name' }), 'My-Secret')
    await userEvent.type(screen.getByRole('textbox', { name: 'Secret key' }), 'token')
    expect(seen.at(-1)).toEqual({ secretRef: { name: 'my-secret', key: 'token' } })
    await userEvent.click(screen.getByRole('radio', { name: 'Console Credential' }))
    expect(seen.at(-1)).toEqual({})
  })

  it('lists only accepted types and has no inline creation', () => {
    render(<Harness isAdmin seen={[]} />)
    const select = screen.getByRole('combobox', { name: 'Console Credential' })
    expect(within(select).getAllByRole('option').map((o) => o.getAttribute('value'))).toEqual(['', 'gh-token', 'ops-token'])
    expect(screen.queryByRole('button', { name: /Generate|New Credential/ })).toBeNull()
    expect(screen.queryByRole('textbox', { name: /value/i })).toBeNull()
  })

  it('user: adminConnect Credentials are disabled (UI-5)', () => {
    render(<Harness isAdmin={false} seen={[]} />)
    const opt = screen.getByRole('option', { name: /ops-token/ }) as HTMLOptionElement
    expect(opt.disabled).toBe(true)
    expect(opt.textContent).toContain('admin connect only')
    expect((screen.getByRole('option', { name: /gh-token/ }) as HTMLOptionElement).disabled).toBe(false)
  })

  it('opens in Secret mode for a secretRef', () => {
    render(<Harness isAdmin seen={[]} initial={{ secretRef: { name: 's', key: 'k' } }} />)
    expect((screen.getByRole('radio', { name: 'Kubernetes Secret' }) as HTMLInputElement).checked).toBe(true)
    expect((screen.getByRole('textbox', { name: 'Secret name' }) as HTMLInputElement).value).toBe('s')
  })

  it('user: a locked credential relationship locks the whole block, including how it is sent (UI-37)', () => {
    render(<Harness isAdmin={false} relate withChildren seen={[]} initial={{ credentialRef: { name: 'gh-token' } }} />)
    expect((screen.getByRole('combobox', { name: 'Console Credential' }) as HTMLSelectElement).disabled).toBe(true)
    for (const r of screen.getAllByRole('radio')) expect((r as HTMLInputElement).disabled).toBe(true)
    expect(screen.getByRole('textbox', { name: 'Header name' }).matches(':disabled')).toBe(true)
    expect(screen.getByRole('img', { name: 'locked' })).toBeDefined()
  })

  it('admin: a locked relationship stays editable and Admin relate can be cleared', async () => {
    render(<Harness isAdmin relate withChildren seen={[]} initial={{ credentialRef: { name: 'gh-token' } }} />)
    expect((screen.getByRole('combobox', { name: 'Console Credential' }) as HTMLSelectElement).disabled).toBe(false)
    expect(screen.getByRole('textbox', { name: 'Header name' }).matches(':disabled')).toBe(false)
    const relate = screen.getByRole('checkbox', { name: /Admin relate/ }) as HTMLInputElement
    await userEvent.click(relate)
    expect(relate.checked).toBe(false)
  })
  it('user: the Kubernetes Secret option is disabled with the reason (00 §33)', async () => {
    const seen: CredentialSlotValue[] = []
    render(<Harness isAdmin={false} seen={seen} />)
    const secret = screen.getByRole('radio', { name: 'Kubernetes Secret' }) as HTMLInputElement
    expect(secret.disabled).toBe(true)
    expect(secret.closest('label')!.getAttribute('title')).toBe(SECRET_ADMIN_ONLY)
    expect(screen.getByRole('note').textContent).toBe(SECRET_ADMIN_ONLY)
    await userEvent.selectOptions(screen.getByRole('combobox', { name: 'Console Credential' }), 'gh-token')
    expect(seen.at(-1)).toEqual({ credentialRef: { name: 'gh-token' } })
  })

  it('user: a stored Kubernetes Secret stays as it is; how it is sent stays editable (00 §33)', () => {
    render(<Harness isAdmin={false} withChildren storedSecret seen={[]} initial={{ secretRef: { name: 's', key: 'k' } }} />)
    for (const r of screen.getAllByRole('radio')) expect((r as HTMLInputElement).disabled).toBe(true)
    expect((screen.getByRole('textbox', { name: 'Secret name' }) as HTMLInputElement).disabled).toBe(true)
    expect((screen.getByRole('textbox', { name: 'Secret key' }) as HTMLInputElement).disabled).toBe(true)
    expect(screen.getByRole('note').textContent).toBe(SECRET_HELD_ADMIN_ONLY)
    expect(screen.getByRole('textbox', { name: 'Header name' }).matches(':disabled')).toBe(false)
  })

  it('admin: may set and change a Kubernetes Secret, no reason shown', () => {
    render(<Harness isAdmin storedSecret seen={[]} initial={{ secretRef: { name: 's', key: 'k' } }} />)
    expect((screen.getByRole('radio', { name: 'Kubernetes Secret' }) as HTMLInputElement).disabled).toBe(false)
    expect((screen.getByRole('radio', { name: 'Console Credential' }) as HTMLInputElement).disabled).toBe(false)
    expect((screen.getByRole('textbox', { name: 'Secret name' }) as HTMLInputElement).disabled).toBe(false)
    expect(screen.queryByRole('note')).toBeNull()
  })
})
