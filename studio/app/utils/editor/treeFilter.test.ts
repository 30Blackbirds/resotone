// The filter of the page tree as this browser keeps it (US-R262 AC-4).
import { beforeEach, expect, it } from 'vitest'
import { keepFilter, keptFilter } from './treeFilter'

const KEY = 'resotone.pageFilter.p1'
beforeEach(() => localStorage.clear())

it('is kept for each project, without what was searched for', () => {
  keepFilter({ type: 'page', tags: ['a', 'b'], waiting: true, ...{ q: 'typed' } }, 'p1')
  expect(keptFilter('p1')).toEqual({ type: 'page', tags: ['a', 'b'], waiting: true })
  expect(keptFilter('p2')).toBeNull()
  expect(localStorage.getItem(KEY)).not.toContain('typed')
})

it('is none when what is kept cannot be read, or there is no store', () => {
  localStorage.setItem(KEY, '{')
  expect(keptFilter('p1')).toBeNull()
  localStorage.setItem(KEY, '{"type":1,"tags":["a",2]}')
  expect(keptFilter('p1')).toEqual({ type: '', tags: ['a'], waiting: false })
  expect(keptFilter('p1', null)).toBeNull()
  expect(() => keepFilter({ type: '', tags: [], waiting: false }, 'p1', null)).not.toThrow()
})
