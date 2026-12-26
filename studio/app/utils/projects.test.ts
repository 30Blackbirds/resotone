import { describe, expect, it } from 'vitest'
import { t } from '~/test/nuxt'
import { band } from '../../test/fake'
import { fieldRefusal, localesFrom, sortProjects, summaryLines } from './projects'

const day = (iso: string) => iso.slice(0, 10)
const at = (updatedAt: string) => ({ domain: '', locales: [], documents: 2, updatedAt })

describe('the order of the projects (US-R040 AC-3)', () => {
  const p = [2, 0, 1].map((i) => ({ id: `p${i}`, name: band(i).name }))
  const byName = p.map((x) => x.id).sort((a, b) => band(+a[1]!).name.localeCompare(band(+b[1]!).name))

  it('is by name, or the last changed first with the unknown last', () => {
    expect(sortProjects(p, 'name', new Map([['p0', at('2026-01-01T00:00:00Z')]])).map((x) => x.id)).toEqual(byName)
    const known = new Map([['p1', at('2026-01-01T00:00:00Z')], ['p2', at('2026-02-01T00:00:00Z')]])
    expect(sortProjects(p, 'updated', known).map((x) => x.id)).toEqual(['p2', 'p1', 'p0'])
    expect(sortProjects(p, 'updated', new Map()).map((x) => x.id)).toEqual(byName)
  })
})

it('leaves out of a card what the project does not have', () => {
  const now = new Date('2026-12-20T12:00:00Z')
  expect(summaryLines(t, day, at('2026-12-20T11:55:00Z'), now)).toEqual(['2 documents', 'Updated 5 min ago'])
})

it('reads languages with commas or spaces between, each once', () => {
  expect(localesFrom(' da, en-GB,da ;sv ')).toEqual(['da', 'en-GB', 'sv'])
  expect(localesFrom('  ')).toEqual([])
})

it('names the field a refusal is about, and no field for another one', () => {
  expect(fieldRefusal(t, { data: { code: 'not_a_page' } })?.field).toBe('home')
  expect(fieldRefusal(t, { data: { code: 'address_taken' } })).toBeNull()
})
