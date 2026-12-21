import { describe, expect, it } from 'vitest'
import { validListName } from '~/composables/useLists'
import { validTagName } from '~/composables/useTags'
import { album, tag } from '../../test/fake'
import { documentSlug, listName, MAX_NAME, MAX_SLUG, tagName } from './names'

describe('tagName', () => {
  it('spells out Danish letters and drops other accents', () => {
    expect(tagName(tag(3))).toBe('smoerrebroed-soul')
    expect(tagName('\u00c5l Caf\u00e9')).toBe('aal-cafe')
    expect(tagName('Stra\u00dfe \u0141\u00f3d\u017a')).toBe('strasse-lodz')
  })
  it('keeps typed underscores and a leading digit', () => {
    expect(tagName('rock_n_roll')).toBe('rock_n_roll')
    expect(tagName('2027 season')).toBe('2027-season')
  })
  it('has no separator first, last or doubled', () => {
    expect(tagName('--x')).toBe('x')
    expect(tagName('_a - b__c_')).toBe('a-b_c')
    expect(tagName('!!')).toBe('')
  })
  it('gives names the API takes', () => {
    for (let i = 0; i < 8; i++) expect(validTagName(tagName(tag(i))), tag(i)).toBe(true)
  })
})

describe('listName', () => {
  it('joins words with _ and starts with a letter', () => {
    expect(listName('Music genres')).toBe('music_genres')
    expect(listName('Spillesteder i \u00e5rhus')).toBe('spillesteder_i_aarhus')
    expect(listName('2027 season')).toBe('season')
  })
  it('is cut at the longest name the API takes', () => {
    const name = listName('x'.repeat(100))
    expect(name).toHaveLength(MAX_NAME)
    expect(validListName(name)).toBe(true)
  })
})

describe('documentSlug', () => {
  it('makes a readable slug of a Danish title', () => {
    expect(documentSlug('S\u00f8 & Fjord!')).toBe('soe-fjord')
    expect(documentSlug(album(0).title)).toMatch(/^[a-z0-9]+(-[a-z0-9]+)*$/)
  })
  it('is cut at 200 characters without a hyphen last', () => {
    expect(documentSlug(`${'x'.repeat(MAX_SLUG - 1)} y`)).toBe('x'.repeat(MAX_SLUG - 1))
  })
})
