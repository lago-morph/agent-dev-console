// Dark mode (UI-54, 00 §20.20, 04 §3.1 "Dark-mode switch"): remembered per
// browser in localStorage, following prefers-color-scheme until chosen; if
// storage is unavailable the choice lasts for the page only. The same logic
// runs inline in index.html before the first render (no flash).

export type Theme = 'light' | 'dark'
export const THEME_KEY = 'adc-theme'

export function storedTheme(): Theme | null {
  try {
    const v = window.localStorage.getItem(THEME_KEY)
    return v === 'light' || v === 'dark' ? v : null
  } catch {
    return null
  }
}

export function systemTheme(): Theme {
  return typeof window.matchMedia === 'function' && window.matchMedia('(prefers-color-scheme: dark)').matches
    ? 'dark'
    : 'light'
}

export function currentTheme(): Theme {
  return storedTheme() ?? systemTheme()
}

export function applyTheme(theme: Theme): void {
  document.documentElement.dataset.theme = theme
}

/** Sets the theme on the document root (called before the first render). */
export function initTheme(): void {
  applyTheme(currentTheme())
}

/** Applies and remembers the user's choice. */
export function chooseTheme(theme: Theme): void {
  applyTheme(theme)
  try {
    window.localStorage.setItem(THEME_KEY, theme)
  } catch {
    // Storage unavailable: the choice lasts for this page only.
  }
}
