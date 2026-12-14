import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { initTheme, THEME_KEY } from './theme.ts'
import { ThemeSwitch } from './ThemeSwitch.tsx'

function systemPrefersDark(dark: boolean) {
  vi.stubGlobal('matchMedia', (q: string) => ({ matches: dark && q === '(prefers-color-scheme: dark)' }))
}

afterEach(() => {
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
})

describe('dark mode (UI-54)', () => {
  it('follows the system preference while nothing is stored', () => {
    systemPrefersDark(true)
    initTheme()
    expect(document.documentElement.dataset.theme).toBe('dark')
    systemPrefersDark(false)
    initTheme()
    expect(document.documentElement.dataset.theme).toBe('light')
  })

  it('a stored choice wins over the system preference', () => {
    systemPrefersDark(true)
    window.localStorage.setItem(THEME_KEY, 'light')
    initTheme()
    expect(document.documentElement.dataset.theme).toBe('light')
  })

  it('the switch applies the choice and remembers it in the browser', async () => {
    systemPrefersDark(false)
    initTheme()
    render(<ThemeSwitch />)
    const sw = screen.getByRole('switch', { name: 'Dark mode' }) as HTMLInputElement
    expect(sw.checked).toBe(false)
    await userEvent.click(sw)
    expect(document.documentElement.dataset.theme).toBe('dark')
    expect(window.localStorage.getItem(THEME_KEY)).toBe('dark')
    await userEvent.click(sw)
    expect(document.documentElement.dataset.theme).toBe('light')
    expect(window.localStorage.getItem(THEME_KEY)).toBe('light')
  })

  it('without storage the choice lasts for the page only', async () => {
    systemPrefersDark(false)
    vi.spyOn(Storage.prototype, 'getItem').mockImplementation(() => {
      throw new Error('denied')
    })
    vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
      throw new Error('denied')
    })
    initTheme()
    render(<ThemeSwitch />)
    await userEvent.click(screen.getByRole('switch', { name: 'Dark mode' }))
    expect(document.documentElement.dataset.theme).toBe('dark')
  })
})
