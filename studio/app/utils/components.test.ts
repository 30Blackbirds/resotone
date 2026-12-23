import { describe, expect, it } from 'vitest'
import { t } from '~/test/nuxt'
import { activeFields, defaultLabel, fieldLabel, isEmptyValue, problemsFrom, problemText } from './components'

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
    const fields = [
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
    expect(problemText(t, { path: 'genre', field: 'genre', rule: 'choice', message: 'genre is not a choice' }, { fields })).toBe(
      'Genre of music: genre is not a choice',
    )
  })
  it('names a place inside a block by its path', () => {
    expect(problemText(t, { path: 'body[2].heading', field: 'heading', rule: 'maxLength', message: 'heading is too long' }, { fields })).toBe(
      'body[2].heading: heading is too long',
    )
  })
  it('says which required field is empty by its label, also inside components (US-R132)', () => {
    const required = (path: string, field: string) => ({ path, field, rule: 'required', message: `${field} is required` })
    expect(problemText(t, required('genre', 'genre'), { fields })).toBe('Genre of music is required')
    const components = [
      { name: 'grid', fields: [{ name: 'cards' }] },
      { name: 'card', fields: [{ name: 'heading', label: 'Headline' }] },
    ]
    const context = { fields: [{ name: 'body' }], components, body: { body: [{ _type: 'grid', cards: [{ _type: 'card' }] }] } }
    expect(problemText(t, required('body[0].cards[0].heading', 'heading'), context)).toBe('Headline is required')
    expect(problemText(t, required('body[4].cover_image', 'cover_image'), context)).toBe('Cover image is required')
  })
  it('uses the default label for a field without a path', () => {
    expect(problemText(t, { field: 'cover_image', rule: 'alt', message: 'needs alt text' })).toBe('Cover image: needs alt text')
  })
  it('is the message alone for a problem of the whole document', () => {
    expect(problemText(t, { rule: 'unknownComponent', message: 'the project has no component x' })).toBe(
      'the project has no component x',
    )
  })
})

describe('isEmptyValue', () => {
  const text = { type: 'string', i18n: true }
  it.each([
    [{ type: 'string' }, undefined, true],
    [{ type: 'string' }, ' ', true],
    [{ type: 'string' }, 'a', false],
    [{ type: 'number' }, 0, false],
    [{ type: 'boolean' }, false, false],
    [{ type: 'array' }, [], true],
    [{ type: 'blocks' }, [{ _type: 'card' }], false],
    [{ type: 'link' }, { kind: 'url', target: '' }, true],
    [{ type: 'link' }, { kind: 'url', target: 'https://example.com' }, false],
    [{ type: 'component' }, {}, false],
    [text, { da: '', en: 'a' }, true],
    [text, { da: 'a' }, false],
    [text, {}, true],
  ])('%o with %o: %s', (field, value, want) => {
    expect(isEmptyValue(field, value, 'da')).toBe(want)
  })
  it('takes a text in any language until the default one is known', () => {
    expect(isEmptyValue(text, { da: '', en: 'a' })).toBe(false)
    expect(isEmptyValue(text, { da: '', en: '' })).toBe(true)
  })
})
