import { describe, expect, it } from 'vitest'
import { album, band, nordic, organisation, people, person, tag, text, tour, venue } from './fake'

describe('fake', () => {
  it('gives distinct people on reserved test domains', () => {
    const all = people()
    expect(all.length).toBeGreaterThanOrEqual(16)
    expect(new Set(all.map((p) => p.email)).size).toBe(all.length)
    for (const p of all) expect(p.email).toMatch(/\.example\.test$/)
    expect(person(0)).toEqual(all[0])
  })

  it('has a person with a Danish letter', () => {
    expect(nordic().name).toMatch(/[æøåÆØÅ]/)
  })

  it('returns copies', () => {
    person(0).name = 'changed'
    band(0).members[0]!.name = 'changed'
    expect(person(0).name).not.toBe('changed')
    expect(band(0).members[0]!.name).not.toBe('changed')
  })

  it('has every kind, and throws past the end', () => {
    expect(album(0).artist).toBe(band(0).name)
    expect([organisation(0).slug, venue(0).name, tour(0).name, tag(0), text(0)].every(Boolean)).toBe(true)
    expect(() => person(people().length)).toThrow(RangeError)
  })
})
