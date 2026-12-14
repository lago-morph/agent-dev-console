import { render } from '@testing-library/react'
import App from '../App.tsx'

/** Renders the whole app at a hash route. */
export function renderAt(hash: string) {
  window.location.hash = hash
  return render(<App />)
}
