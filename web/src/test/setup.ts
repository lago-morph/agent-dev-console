import { cleanup } from '@testing-library/react'
import { afterAll, afterEach, beforeAll } from 'vitest'
import { resetApiStatus } from '../app/apiStatus.ts'
import { server } from './server.ts'

beforeAll(() => server.listen({ onUnhandledFrame: 'error' }))
afterEach(() => {
  cleanup()
  server.resetHandlers()
  resetApiStatus()
  window.localStorage.clear()
  window.location.hash = ''
  delete document.documentElement.dataset.theme
})
afterAll(() => server.close())
