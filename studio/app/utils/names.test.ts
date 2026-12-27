import { describe, expect, it } from 'vitest'
import { validListName } from '~/composables/useLists'
import { validTagName } from '~/composables/useTags'
import { tag } from '../../test/fake'
import { listName, MAX_NAME, tagName } from './names'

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

