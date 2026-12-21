import { describe, expect, it } from 'vitest'
import {
  appendPage,
  canEditMedia,
  checkUpload,
  diffDetails,
  focusFromClick,
  focusPosition,
  formatBytes,
  kindOf,
  listQuery,
  type MediaAsset,
  needsAlt,
  parseTags,
  problemOf,
} from './media'
import { person, tag, text } from '../../test/fake'

const rules = { maxBytes: 1024 * 1024, allowedTypes: ['image/*', 'application/pdf'], requireAlt: false }

function asset(over: Partial<MediaAsset> = {}): MediaAsset {
  return {
    id: 'a1', kind: 'image', filename: 'hero.jpg', mime: 'image/jpeg', sizeBytes: 10, folderId: null,
    alt: '', copyright: '', focus: null, tags: [], createdAt: '', updatedAt: '', url: '/_assets/x.jpg',
    ...over,
  }
}

describe('listQuery', () => {
  it('leaves out what is empty', () => {
    expect(listQuery({})).toBe('')
    expect(listQuery({ q: '   ', kind: '', unused: false, folder: null })).toBe('')
  })
  it('carries every filter, the search trimmed and encoded', () => {
    expect(listQuery({ folder: 'f1', q: ' s\u00f8ren & co ', kind: 'image', unused: true, cursor: 'c', limit: 60, deleted: 'only' }))
      .toBe('?folder=f1&q=s%C3%B8ren+%26+co&kind=image&unused=true&deleted=only&cursor=c&limit=60')
  })
})

describe('formatBytes', () => {
  it.each([
    [512, '512 B'],
    [2048, '2 KB'],
    [1.5 * 1024 * 1024, '1.5 MB'],
    [25 * 1024 * 1024, '25 MB'],
  ])('%d is %s', (n, want) => expect(formatBytes(n)).toBe(want))
})

describe('kindOf', () => {
  it('splits as the server does', () => {
    expect(kindOf('image/png')).toBe('image')
    expect(kindOf('video/mp4')).toBe('video')
    expect(kindOf('audio/mpeg')).toBe('audio')
    expect(kindOf('application/pdf')).toBe('document')
  })
})

describe('checkUpload', () => {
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
  })
  it('turns a focus point into an object position', () => {
    expect(focusPosition(null)).toBe('50% 50%')
    expect(focusPosition({ x: 0.25, y: 0.333 })).toBe('25% 33.3%')
  })
  it('reads a click as a focus point, clamped to the picture', () => {
    expect(focusFromClick(50, 25, 200, 100)).toEqual({ x: 0.25, y: 0.25 })
    expect(focusFromClick(-5, 500, 200, 100)).toEqual({ x: 0, y: 1 })
    expect(focusFromClick(1, 1, 0, 0)).toEqual({ x: 0.5, y: 0.5 })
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
  it('sends only what changed', () => {
    const a = asset({ alt: 'old', tags: ['x'] })
    expect(diffDetails(a, { filename: 'hero.jpg ', alt: 'old', copyright: '', tags: ['x'] })).toEqual({})
    const copyright = `© ${person(1).name}`
    expect(diffDetails(a, { filename: 'New', alt: 'new', copyright, tags: ['x', 'y'] }))
      .toEqual({ filename: 'New', alt: 'new', copyright, tags: ['x', 'y'] })
  })
  it('adds a page without showing a file twice', () => {
    expect(appendPage([asset({ id: '1' })], [asset({ id: '1' }), asset({ id: '2' })]).map((a) => a.id)).toEqual(['1', '2'])
  })
})

describe('problemOf', () => {
  it('reads the server body', () => {
    const uses = [{ documentId: 'd', type: 'page', title: 'Home', slug: 'home', status: 'published', deleted: false, fields: ['hero'] }]
    expect(problemOf({ data: { code: 'asset_in_use', error: 'used', uses } })).toEqual({
      code: 'asset_in_use', message: 'used', uses, count: undefined, maxBytes: undefined, allowed: undefined,
    })
    expect(problemOf({ data: { code: 'folder_not_empty', error: 'x', count: 3 } }).count).toBe(3)
    expect(problemOf({ data: { error: 'too big', maxBytes: 9, allowed: ['image/*'] } })).toMatchObject({ code: 'error', maxBytes: 9, allowed: ['image/*'] })
    expect(problemOf({ data: { code: 'unknown_tag', error: 'unknown tag: x', tags: ['x'] } }).tags).toEqual(['x'])
  })
  it('falls back to the error message', () => {
    expect(problemOf(new Error('offline'))).toEqual({ code: 'error', message: 'offline' })
    expect(problemOf(undefined).message).toBe('Something went wrong')
    expect(problemOf({ data: {} }).message).toBe('Something went wrong')
  })
})

describe('canEditMedia', () => {
  it('lets every role but Viewer change the library', () => {
    expect(canEditMedia('viewer')).toBe(false)
    expect(canEditMedia(undefined)).toBe(false)
    for (const r of ['editor', 'publisher', 'developer', 'admin']) expect(canEditMedia(r)).toBe(true)
  })
})
