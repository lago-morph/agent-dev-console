import { fireEvent, render } from '@testing-library/react'
import App from '../App.tsx'

/** Renders the whole app at a hash route. */
export function renderAt(hash: string) {
  window.location.hash = hash
  return render(<App />)
}

/**
 * Sets a text field's value with one change event instead of one keystroke
 * per character (userEvent.type), for long form tests.
 */
export function fill(el: HTMLElement, text: string) {
  fireEvent.change(el, { target: { value: text } })
}
