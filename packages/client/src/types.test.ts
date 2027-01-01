import { describe, expect, it } from 'vitest'
import { differences, schemaNamed, surprises, typeNamed } from '../test/shape.ts'

describe('the types', () => {
  // The API describes no schema for a file: test/packed.test.ts holds that one against an answer.
  it.each([['Page', 'Envelope'], ['Link', 'Link'], ['RichText', 'RichText']])('%s is what the API describes as %s', (type, schema) => {
    expect(differences(schemaNamed(schema), typeNamed(type), type)).toEqual([])
  })

  it('differ when the API changes', () => {
    const changed = schemaNamed('Envelope')
    delete changed.properties!.tags
    changed.properties!.author = { type: 'string' }
    changed.properties!.version = { type: 'string' }
    changed.properties!.status!.enum!.push('planned')
    changed.required = changed.required!.filter((name) => name !== 'slug')
    expect(differences(changed, typeNamed('Page'), 'Page')).toEqual([
      'Page.slug is not always there',
      'Page.version is number, and the API says "string"',
      expect.stringContaining('the API says ["published","changed","draft","planned"]'),
      'Page.author is not in the type',
      'Page.tags is not in the API',
    ])
  })

  it('differ from an answer that has more, less or something else', () => {
    const link = { kind: 'page', target: 1, page: { id: 'a', type: 'page' }, title: 'x' }
    expect(surprises(link, typeNamed('Link'), 'link')).toEqual([
      'link.title is not in the type',
      'link.target is 1, and the type says string',
      'link.page.slug is missing',
    ])
  })
})
