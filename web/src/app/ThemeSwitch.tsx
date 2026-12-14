import { useState } from 'react'
import { chooseTheme, currentTheme } from './theme.ts'

/** The "Dark mode" switch shown at the top of every screen (UI-54). */
export function ThemeSwitch() {
  const [dark, setDark] = useState(() => currentTheme() === 'dark')
  return (
    <label className="theme-switch">
      <input
        type="checkbox"
        role="switch"
        checked={dark}
        onChange={(e) => {
          setDark(e.target.checked)
          chooseTheme(e.target.checked ? 'dark' : 'light')
        }}
      />
      Dark mode
    </label>
  )
}
