// The rules for files as they are typed and read (US-R314).
import { expect, it } from 'vitest'
import { brokenRules, parseSize, typeName, typeNamed } from './mediaRules'

it.each([
  ['50 MB', 50 * 1024 ** 2],
  ['50', 50 * 1024 ** 2],
  ['1,5 mb', 1.5 * 1024 ** 2],
  ['800kb', 800 * 1024],
  ['0 MB', null],
  ['big', null],
  ['', null],
])('reads "%s" as a size', (text, bytes) => expect(parseSize(text)).toBe(bytes))

it('names the types as people do', () => {
  const all = ['image/jpeg', 'image/png', 'audio/mpeg']
  expect(all.map(typeName)).toEqual(['jpg', 'png', 'mp3'])
  for (const text of ['jpg', '.JPG', 'jpeg', 'image/jpeg']) expect(typeNamed(text, all)).toBe('image/jpeg')
  expect(typeNamed('svg', all)).toBeUndefined()
})

it('says which rules a file breaks, and none where there is no rule', () => {
  const file = { sizeBytes: 200, mime: 'image/gif' }
  expect(brokenRules(file, { maxBytes: 100, allowedTypes: ['image/png'], requireAlt: false })).toEqual(['size', 'type'])
  expect(brokenRules(file, { maxBytes: 200, allowedTypes: ['image/gif'], requireAlt: false })).toEqual([])
  expect(brokenRules(file, { maxBytes: 0, allowedTypes: [], requireAlt: false })).toEqual([])
})
