import { describe, expect, it } from 'vitest'
import { hrefNew, hrefObject, parseRoute } from './route.ts'

describe('routes', () => {
  it.each([
    ['', { page: 'list', kind: 'Worker' }],
    ['#/Model', { page: 'list', kind: 'Model' }],
    ['#/Model/opus', { page: 'object', kind: 'Model', name: 'opus' }],
    ['#/Model/new', { page: 'object', kind: 'Model', name: 'new' }],
    ['#/new/Model', { page: 'new', kind: 'Model' }],
    ['#/Nope/x', { page: 'list', kind: 'Worker' }],
  ])('%s', (hash, want) => {
    expect(parseRoute(hash)).toEqual(want)
  })

  it('round-trips hrefs', () => {
    expect(parseRoute(hrefObject('Prompt', 'base'))).toEqual({ page: 'object', kind: 'Prompt', name: 'base' })
    expect(parseRoute(hrefNew('Prompt'))).toEqual({ page: 'new', kind: 'Prompt' })
  })
})
