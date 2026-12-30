import { describe, expect, it } from 'vitest'
import { t } from '~/test/nuxt'
import { band } from '../../test/fake'
import { activeFields, defaultLabel, fieldAt, fieldLabel, problemsFrom, problemText, type ComponentField } from './components'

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

describe('fieldAt', () => {
  const context = {
    fields: [{ name: 'body', type: 'blocks' as const }, { name: 'tags', type: 'array' as const }],
    components: [{ name: 'card', fields: [{ name: 'heading' }] }],
    body: { body: [{ _type: 'card' }, { _type: 'gone' }], tags: ['a'] },
  }
  it.each([
    ['body[0].heading', 'body.0.heading'],
    ['body.0.heading.da', 'body.0.heading'],
    ['body.0.eyebrow', 'body.0'],
    ['body.1.heading', 'body.1'],
    ['body.7', 'body'],
    ['tags.0', 'tags'],
    ['gone', ''],
  ])('%s is in %s', (path, want) => {
    expect(fieldAt(path, context).path).toBe(want)
  })
})

describe('problemText', () => {
  const fields = [{ name: 'genre', type: 'string' as const, label: 'Genre of music' }]
  it('names a top-level field by its label', () => {
    expect(problemText(t, { path: 'genre', field: 'genre', rule: 'choice', message: 'genre has "polka", which is not one of the choices' }, { fields })).toBe(
      'Genre of music: polka is no longer a choice',
    )
  })
  it('names a place inside a block by its path', () => {
    expect(problemText(t, { path: 'body[2].heading', field: 'heading', rule: 'maxLength', message: 'heading is longer than 60 characters' }, { fields })).toBe(
      'body[2].heading: heading is longer than 60 characters',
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
  it('names a required field inside a single Component field by its label', () => {
    const components = [
      { name: 'hero', fields: [{ name: 'action', type: 'component' as const, component: 'button' }] },
      { name: 'button', fields: [{ name: 'action_text', label: 'Button text' }] },
    ]
    const fields = [{ name: 'hero', type: 'component' as const, component: 'hero' }]
    const p = { path: 'hero.action.action_text', field: 'action_text', rule: 'required', message: 'x' }
    // A page from before the field was added holds nothing there yet.
    for (const body of [{}, { hero: { _type: 'hero', action: { _type: 'button' } } }]) {
      expect(problemText(t, p, { fields, components, body })).toBe('Button text is required')
    }
  })
  it('uses the default label for a field without a path', () => {
    expect(problemText(t, { field: 'cover_image', rule: 'alt', message: 'cover_image needs alt text' })).toBe('Cover image: cover_image needs alt text')
  })
  it('is the message alone for a problem of the whole document', () => {
    expect(problemText(t, { rule: 'unknownComponent', message: 'the project has no component x' })).toBe(
      'the project has no component x',
    )
  })
  it('says a problem of a navigation as it is, since it names its item (US-R152)', () => {
    const menu = [{ name: 'items', type: 'navigation' as const }]
    for (const [rule, message] of [['linkTarget', `Item 3 (${band(0).name}) links to a page that no longer exists`], ['required', 'Item 1 needs a label']] as const)
      expect(problemText(t, { path: 'items[2].link', field: 'items', rule, message }, { fields: menu })).toBe(message)
  })
})
