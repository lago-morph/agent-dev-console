import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { useState } from 'react'
import { describe, expect, it } from 'vitest'
import { Checkbox, DnsLabelInput, RequiredNote, Row, UrlField } from './inputs.tsx'
import { DNS_LABEL_RULE } from './text.ts'

function UrlHarness({ initial, seen }: { initial?: string; seen: (string | undefined)[] }) {
  const [v, setV] = useState<string | undefined>(initial)
  return (
    <UrlField
      aria-label="URL"
      value={v}
      onChange={(u) => {
        seen.push(u)
        setV(u)
      }}
    />
  )
}

function NameHarness({ seen }: { seen: string[] }) {
  const [v, setV] = useState('')
  return (
    <DnsLabelInput
      aria-label="Name"
      value={v}
      onChange={(n) => {
        seen.push(n)
        setV(n)
      }}
    />
  )
}

describe('URL field (UI-50)', () => {
  it('shows a fixed https:// label and binds https:// + input', async () => {
    const seen: (string | undefined)[] = []
    render(<UrlHarness seen={seen} />)
    expect(screen.getByText('https://')).toBeDefined()
    await userEvent.type(screen.getByLabelText('URL'), 'api.example.com/v1')
    expect(seen.at(-1)).toBe('https://api.example.com/v1')
  })

  it('drops a typed or pasted leading https://', async () => {
    const seen: (string | undefined)[] = []
    render(<UrlHarness seen={seen} />)
    const input = screen.getByLabelText('URL') as HTMLInputElement
    await userEvent.click(input)
    await userEvent.paste('https://git.example.com/acme/repo')
    expect(input.value).toBe('git.example.com/acme/repo')
    expect(seen.at(-1)).toBe('https://git.example.com/acme/repo')
  })

  it('shows a stored URL without the scheme and is absent when emptied', async () => {
    const seen: (string | undefined)[] = []
    render(<UrlHarness initial="https://a.example" seen={seen} />)
    const input = screen.getByLabelText('URL') as HTMLInputElement
    expect(input.value).toBe('a.example')
    await userEvent.clear(input)
    expect(seen.at(-1)).toBeUndefined()
  })
})

describe('DNS-label input (UI-51)', () => {
  it('lowercases, drops other characters, and shows the rule', async () => {
    const seen: string[] = []
    render(<NameHarness seen={seen} />)
    const input = screen.getByLabelText('Name') as HTMLInputElement
    await userEvent.type(input, 'My_Repo-1!')
    expect(input.value).toBe('myrepo-1')
    expect(seen.at(-1)).toBe('myrepo-1')
    expect(screen.getByText(DNS_LABEL_RULE)).toBeDefined()
    expect(input.getAttribute('autocapitalize')).toBe('off')
    expect(input.getAttribute('autocorrect')).toBe('off')
    expect(input.getAttribute('spellcheck')).toBe('false')
  })

  it('filters pasted text and keeps the caret in place', async () => {
    render(<NameHarness seen={[]} />)
    const input = screen.getByLabelText('Name') as HTMLInputElement
    await userEvent.type(input, 'abc')
    await userEvent.type(input, 'X', { initialSelectionStart: 1, initialSelectionEnd: 1 })
    expect(input.value).toBe('axbc')
    expect(input.selectionStart).toBe(2)
    await userEvent.clear(input)
    await userEvent.paste('Hello World!')
    expect(input.value).toBe('helloworld')
  })
})

describe('checkbox (UI-52) and required marks (UI-53)', () => {
  it('greys out the label text of a disabled checkbox', () => {
    render(
      <>
        <Checkbox checked disabled>
          Off
        </Checkbox>
        <Checkbox checked={false}>On</Checkbox>
      </>,
    )
    const off = screen.getByRole('checkbox', { name: 'Off' })
    expect(off.closest('label')!.classList.contains('disabled')).toBe(true)
    expect(off.getAttribute('aria-disabled')).toBe('true')
    const on = screen.getByRole('checkbox', { name: 'On' })
    expect(on.closest('label')!.classList.contains('disabled')).toBe(false)
  })

  it('marks required labels with * and shows the note', () => {
    render(
      <>
        <Row label="Name" required htmlFor="n">
          <input id="n" />
        </Row>
        <RequiredNote />
      </>,
    )
    expect(screen.getByLabelText('Name *')).toBeDefined()
    expect(screen.getByText('* required')).toBeDefined()
  })
})
