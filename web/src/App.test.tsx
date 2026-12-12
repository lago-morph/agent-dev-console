import { renderToString } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import App from './App.tsx'

describe('App', () => {
  it('renders the console title', () => {
    expect(renderToString(<App />)).toContain('Agent Dev Console')
  })
})
