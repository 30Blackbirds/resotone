import { t } from '~/test/nuxt'
import { describe, expect, it } from 'vitest'
import {
  appendPage,
  canEditMedia,
  canPurgeMedia,
  checkUpload,
  altLanguages,
  detailPatch,
  fieldKinds,
  languageName,
  kindOf,
  listQuery,
  type MediaAsset,
  needsAlt,
  parseTags,
  problemOf,
  sizeLine,
} from './media'
import { person, tag, text } from '../../test/fake'
import { image } from '../../test/media'

const rules = { maxBytes: 1024 * 1024, allowedTypes: ['image/*', 'application/pdf'], requireAlt: false }

const asset = (over: Partial<MediaAsset> = {}) => image(1, { filename: 'hero.jpg', alt: '', ...over })

describe('listQuery', () => {
  it('leaves out what is empty', () => {
    expect(listQuery({})).toBe('')
    expect(listQuery({ q: '   ', kinds: [], unused: false, folder: null })).toBe('')
  })
  it('carries every filter, the search trimmed and encoded', () => {
    expect(listQuery({ folder: 'f1', q: ' s\u00f8ren & co ', kinds: ['image', 'video'], unused: true, cursor: 'c', limit: 60, deleted: 'only' }))
      .toBe('?folder=f1&q=s%C3%B8ren+%26+co&kind=image%2Cvideo&unused=true&deleted=only&cursor=c&limit=60')
  })
})

describe('sizeLine', () => {
  it('gives the size in 1024s, in the interface language, and the pixels when known', () => {
    expect(sizeLine(t, { sizeBytes: 512 }, 'en')).toBe('512 B')
    expect(sizeLine(t, { sizeBytes: 1.5 * 1024 * 1024, width: 1600, height: 900 }, 'en')).toBe('1.5 MB · 1600×900')
    expect(sizeLine(t, { sizeBytes: 1.5 * 1024 * 1024 }, 'da')).toBe('1,5 MB')
    expect(sizeLine(t, { sizeBytes: 25 * 1024 * 1024, width: null, height: null }, 'en')).toBe('25 MB')
    // A PDF says how many pages it has (US-R270).
    expect(sizeLine(t, { sizeBytes: 512, pages: 1 }, 'en')).toBe('512 B · 1 page')
    expect(sizeLine(t, { sizeBytes: 512, pages: 12 }, 'en')).toBe('512 B · 12 pages')
  })
})

describe('kindOf', () => {
  it('splits as the server does', () => {
    expect(kindOf('image/png')).toBe('image')
    expect(kindOf('video/mp4')).toBe('video')
    expect(kindOf('audio/mpeg')).toBe('audio')
    expect(kindOf('application/pdf')).toBe('document')
  })
})

describe('fieldKinds', () => {
  it('reads what an asset field allows; all of them, or no rule, is any kind (US-R228)', () => {
    expect(fieldKinds(['images'])).toEqual(['image'])
    expect(fieldKinds(['documents', 'images'])).toEqual(['image', 'document'])
    expect(fieldKinds(undefined)).toEqual([])
    expect(fieldKinds(['images', 'videos', 'audio', 'documents'])).toEqual([])
  })
})

describe('checkUpload', () => {
  it('refuses a kind the field that asked does not take', () => {
    expect(checkUpload({ size: 1, type: 'application/pdf' }, rules, ['image'])).toEqual({ reason: 'kind_not_allowed' })
    expect(checkUpload({ size: 1, type: 'image/png' }, rules, ['image'])).toBeNull()
  })

  it('refuses a file over the limit before sending it', () => {
    expect(checkUpload({ size: 2 * 1024 * 1024, type: 'image/png' }, rules)).toEqual({ reason: 'too_large', maxBytes: 1024 * 1024 })
  })
  it('refuses a type the project does not allow, wildcards included', () => {
    expect(checkUpload({ size: 1, type: 'video/mp4' }, rules)).toEqual({ reason: 'type_not_allowed', allowed: rules.allowedTypes })
    expect(checkUpload({ size: 1, type: 'IMAGE/PNG' }, rules)).toBeNull()
    expect(checkUpload({ size: 1, type: 'application/pdf' }, rules)).toBeNull()
  })
  it('leaves a file of unknown type and an open rule set to the server', () => {
    expect(checkUpload({ size: 1, type: '' }, rules)).toBeNull()
    expect(checkUpload({ size: 1, type: 'x/y' }, { maxBytes: 0, allowedTypes: [], requireAlt: false })).toBeNull()
  })
})

describe('alt and focus', () => {
  it('asks for alt text on images only', () => {
    expect(needsAlt(asset())).toBe(true)
    expect(needsAlt(asset({ alt: '  ' }))).toBe(true)
    expect(needsAlt(asset({ alt: text(0) }))).toBe(false)
    expect(needsAlt(asset({ kind: 'file' }))).toBe(false)
    expect(needsAlt(asset({ decorative: true }))).toBe(false)
  })
  it('has the main language first, then the project\'s, then any with a text (US-R282)', () => {
    expect(altLanguages('da', ['en', 'da'], asset({ altTexts: { nb: text(1), de: text(0), en: text(2) } }))).toEqual(['da', 'en', 'de', 'nb'])
  })
  it('names a language in the interface language, and one nobody knows by its tag', () => {
    expect(languageName('en', 'da')).toBe('Engelsk')
    expect(languageName('da', 'en')).toBe('Danish')
    expect(languageName('??', 'en')).toBe('??')
  })
})

describe('details', () => {
  it('parses tags without empties or repeats', () => {
    // Fixture tags as typed: 'Dansk Rock' and 'Fjord Folk', one repeated in other case.
    expect(parseTags(` ${tag(2)}, ${tag(2).toUpperCase()} ,, ${tag(7)}, ${tag(2)}`)).toEqual(['dansk-rock', 'fjord-folk'])
    expect(parseTags(tag(3))).toEqual(['smoerrebroed-soul'])
    expect(parseTags('Summer 2027, S\u00f8 & Fjord!, \u00c5l Caf\u00e9, --x, !!')).toEqual(['summer-2027', 'soe-fjord', 'aal-cafe', 'x'])
    expect(parseTags('')).toEqual([])
  })
  it('sends one text, and only when it changed', () => {
    const a = asset({ alt: text(0), altTexts: { en: text(1) }, tags: ['x'] })
    expect(detailPatch(a, 'filename', 'hero.jpg ')).toBeNull()
    expect(detailPatch(a, 'alt', text(0))).toBeNull()
    expect(detailPatch(a, 'alt', text(2))).toEqual({ alt: text(2) })
    expect(detailPatch(a, 'alt:en', text(1))).toBeNull()
    expect(detailPatch(a, 'alt:en', '')).toEqual({ altTexts: { en: '' } })
    expect(detailPatch(a, 'alt:de', text(2))).toEqual({ altTexts: { de: text(2) } })
    expect(detailPatch(a, 'copyright', `© ${person(1).name}`)).toEqual({ copyright: `© ${person(1).name}` })
    expect(detailPatch(a, 'tags', 'X, x')).toBeNull()
    expect(detailPatch(a, 'tags', 'x, y')).toEqual({ tags: ['x', 'y'] })
  })
  it('adds a page without showing a file twice', () => {
    expect(appendPage([asset({ id: '1' })], [asset({ id: '1' }), asset({ id: '2' })]).map((a) => a.id)).toEqual(['1', '2'])
  })
})

describe('problemOf', () => {
  it('reads the server body', () => {
    const uses = [{ documentId: 'd', type: 'page', title: 'Home', slug: 'home', status: 'published', deleted: false, fields: ['hero'] }]
    expect(problemOf(t, { statusCode: 409, data: { code: 'asset_in_use', error: 'used', uses } })).toEqual({
      code: 'asset_in_use', message: 'Something went wrong. Try again.', uses, count: undefined, maxBytes: undefined, allowed: undefined,
    })
    expect(problemOf(t, { data: { code: 'folder_not_empty', error: 'x', count: 3 } }).count).toBe(3)
    expect(problemOf(t, { data: { error: 'too big', maxBytes: 9, allowed: ['image/*'] } })).toMatchObject({ code: 'error', maxBytes: 9, allowed: ['image/*'] })
    expect(problemOf(t, { data: { code: 'unknown_tag', error: 'unknown tag: x', tags: ['x'] } }).tags).toEqual(['x'])
  })
  it('uses its own words, never those of the browser', () => {
    expect(problemOf(t, new Error('offline'))).toEqual({ code: 'error', message: 'We could not reach Resotone. Try again in a moment.' })
    expect(problemOf(t, undefined).message).toBe('We could not reach Resotone. Try again in a moment.')
    expect(problemOf(t, { statusCode: 500, data: {} }).message).toBe('Something went wrong. Try again.')
  })
})

describe('canPurgeMedia', () => {
  it('lets only Admin delete a file permanently', () => {
    expect(canPurgeMedia('admin')).toBe(true)
    expect(canPurgeMedia(undefined)).toBe(false)
    for (const r of ['viewer', 'editor', 'publisher', 'developer']) expect(canPurgeMedia(r)).toBe(false)
  })
})

describe('canEditMedia', () => {
  it('lets every role from Editor up change the library', () => {
    expect(canEditMedia('viewer')).toBe(false)
    expect(canEditMedia('reviewer')).toBe(false)
    expect(canEditMedia(undefined)).toBe(false)
    for (const r of ['editor', 'publisher', 'developer', 'admin']) expect(canEditMedia(r)).toBe(true)
  })
})
