import { describe, expect, it } from 'vitest'
import { api, call, NetworkError } from '../api/client.ts'
import { backoffMs } from './apiStatus.ts'

describe('API status', () => {
  it('backs off 1 s, 2 s, 4 s ... up to 30 s', () => {
    expect([0, 1, 2, 3, 4, 5, 9].map(backoffMs)).toEqual([1000, 2000, 4000, 8000, 16000, 30000, 30000])
  })

  it('a request without a mock handler fails the call (MSW onUnhandledFrame: error)', async () => {
    await expect(call(api.GET('/api/v1/me'))).rejects.toBeInstanceOf(NetworkError)
  })
})
