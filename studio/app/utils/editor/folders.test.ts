// Folders and addresses as the Studio shows them (US-R110, US-R123).
import { describe, expect, it } from 'vitest'
import { album, band } from '../../../test/fake'
import { fillPreviewUrl } from '../visualEditing'
import { encodeSlug, fullName, joinSlug, levelsOf, publishedBelow, splitSlug, trailOf } from './folders'
import type { PageFolder, TreeItem } from './types'

const folder = (id: string, parentId: string | null, name: string, published = 0): PageFolder => ({ id, parentId, name, path: id, pages: published, published })
const page = (i: number, folderId?: string): TreeItem => ({ id: `d${i}`, type: 'page', title: album(i).title, slug: `d${i}`, status: 'draft', updatedAt: '', folderId })
const folders = [folder('b', 'a', band(1).name, 2), folder('a', null, band(0).name, 1), folder('c', null, band(2).name)]

describe('an address (US-R123 AC-5)', () => {
  it.each([['home', '', 'home'], ['a/home', 'a', 'home'], ['a/b/home', 'a/b', 'home'], ['', '', '']])('%s is the folder "%s" and "%s"', (slug, within, last) => {
    expect(splitSlug(slug)).toEqual({ folder: within, last })
    expect(joinSlug(within, last)).toBe(slug)
  })

  it('keeps its slashes in a preview URL, and nothing else of its own', () => {
    expect(encodeSlug('a/b?x=1')).toBe('a/b%3Fx%3D1')
    expect(fillPreviewUrl('https://example.com/{slug}?t={type}', { slug: 'a/home', type: 'page', token: '', locale: '' })).toBe('https://example.com/a/home?t=page')
  })
})

describe('the folders (US-R110 AC-3)', () => {
  it('knows the ones a folder is in, and does not go in circles', () => {
    expect(trailOf(folders, 'b').map((f) => f.id)).toEqual(['a', 'b'])
    expect(fullName(folders, folders[0]!)).toBe(`${band(0).name} / ${band(1).name}`)
    expect(trailOf([folder('x', 'y', 'x'), folder('y', 'x', 'y')], 'x')).toHaveLength(2)
    expect(trailOf(folders, null)).toEqual([])
  })

  it('counts the published pages with those below (US-R126 AC-2)', () => {
    expect(publishedBelow(folders, folders[1]!)).toBe(3)
    expect(publishedBelow(folders, folders[0]!)).toBe(2)
  })

  it('puts a page of a folder that is not known at the top, so none is lost', () => {
    const all = levelsOf(folders, [page(0, 'gone'), page(1, 'b')])
    expect(all.pages.map((p) => p.id)).toEqual(['d0'])
    expect(all.folders).toHaveLength(2)
    expect(levelsOf(folders, [page(1, 'b')], { holding: true }).folders.map((f) => f.folder.id)).toEqual(['a'])
  })
})
