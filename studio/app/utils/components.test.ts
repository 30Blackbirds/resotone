import { describe, expect, it } from 'vitest'
import { activeFields, defaultLabel, fieldLabel, problemsFrom, problemText, type ComponentField } from './components'

describe('defaultLabel', () => {
  it.each([
    ['cover_image', 'Cover image'],
    ['coverImage', 'Cover image'],
    ['title', 'Title'],
    ['seo__title', 'Seo title'],
    ['', ''],
  ])('%s -> %s', (name, want) => {
    expect(defaultLabel(name)).toBe(want)
  })
})

describe('fieldLabel', () => {
  it('prefers the field own label', () => {
    expect(fieldLabel({ name: 'cover_image', label: 'Cover' })).toBe('Cover')
  })
  it('falls back to the default label when the label is blank', () => {
    expect(fieldLabel({ name: 'cover_image', label: '  ' })).toBe('Cover image')
  })
})

describe('activeFields', () => {
  it('leaves out removed fields', () => {
    const fields: ComponentField[] = [
      { name: 'a', type: 'string' },
      { name: 'b', type: 'string', removed: true },
    ]
    expect(activeFields({ fields }).map((f) => f.name)).toEqual(['a'])
  })
})

describe('problemsFrom', () => {
  const problems = [{ path: 'genre', field: 'genre', rule: 'required', message: 'is required' }]
  it('reads the problems of a refused publish', () => {
    expect(problemsFrom({ statusCode: 422, data: { error: 'x', problems } })).toEqual(problems)
  })
  it('accepts status as well as statusCode', () => {
    expect(problemsFrom({ status: 422, data: { problems } })).toEqual(problems)
  })
  it('has none for another status', () => {
    expect(problemsFrom({ statusCode: 409, data: { problems } })).toEqual([])
  })
  it('has none for a malformed body', () => {
    expect(problemsFrom({ statusCode: 422, data: { problems: 'nope' } })).toEqual([])
    expect(problemsFrom({ statusCode: 422, data: { problems: [null, { rule: 'x' }] } })).toEqual([])
    expect(problemsFrom(undefined)).toEqual([])
  })
})

describe('problemText', () => {
  const fields = [{ name: 'genre', type: 'string', label: 'Genre of music' }]
  it('names a top-level field by its label', () => {
    expect(problemText({ path: 'genre', field: 'genre', rule: 'required', message: 'is required' }, fields)).toBe(
      'Genre of music: is required',
    )
  })
  it('names a place inside a block by its path', () => {
    expect(problemText({ path: 'body[2].heading', field: 'heading', rule: 'required', message: 'is required' }, fields)).toBe(
      'body[2].heading: is required',
    )
  })
  it('uses the default label for a field without a path', () => {
    expect(problemText({ field: 'cover_image', rule: 'alt', message: 'needs alt text' })).toBe('Cover image: needs alt text')
  })
  it('is the message alone for a problem of the whole document', () => {
    expect(problemText({ rule: 'unknownComponent', message: 'the project has no component x' })).toBe(
      'the project has no component x',
    )
  })
})
