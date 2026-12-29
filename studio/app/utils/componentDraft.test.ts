import { describe, expect, it } from 'vitest'
import type { Field } from '~/composables/useResonans'
import type { ComponentField, FieldTypeInfo } from '~/utils/components'
import { moveItem } from '~/utils/globals'
import {
  addField, changeField, changedSettings, conditionChoices, dependsOn, dropField, droppedSettings, duplicateField, fieldNameProblem,
  groupChoices, isChanged, isReordered, namedComponents, rebase, sharedNames, titleState, toDraft, toFields, typeDefaults, withType,
} from './componentDraft'

const f = (name: string, over: Partial<ComponentField> = {}): ComponentField => ({ name, type: 'string', ...over })
const hero = { fields: [f('heading'), f('image', { type: 'asset' }), f('caption', { showWhen: 'image' }), f('old', { removed: true })] }
const names = (d: { name: string }[]) => d.map((x) => x.name)
const type = (t: Field['type'], over: Partial<FieldTypeInfo> = {}) => ({ type: t, label: t, offered: true, translatable: false, translatedByDefault: false, ...over }) as FieldTypeInfo

describe('the draft', () => {
  it('leaves removed fields to the API and is not changed by being opened', () => {
    expect(names(toDraft(hero))).toEqual(['heading', 'image', 'caption'])
    expect(isChanged(hero, toDraft(hero))).toBe(false)
  })
  it('does not count an empty setting as a change', () => {
    expect(isChanged(hero, changeField(toDraft(hero), 'heading', { help: '', required: false }))).toBe(false)
    expect(isChanged(hero, changeField(toDraft(hero), 'heading', { help: 'x' }))).toBe(true)
  })
  it('keeps No as the default of a Yes or no field', () => {
    const [out] = toFields(changeField(toDraft({ fields: [f('dark', { type: 'boolean' })] }), 'dark', { default: false }))
    expect(out).toEqual({ name: 'dark', type: 'boolean', default: false })
  })
  it('sends a rename with the old name, and the fields that wait for it follow', () => {
    const out = toFields(changeField(toDraft(hero), 'image', { name: 'picture' }))
    expect(out[1]).toEqual({ name: 'picture', type: 'asset', renamedFrom: 'image' })
    expect(out[2]!.showWhen).toBe('picture')
  })
  it('names the settings that changed, never their values', () => {
    const d = changeField(toDraft(hero), 'heading', { help: 'secret', label: 'x' })
    expect(changedSettings(hero, addField(d, { name: 'new', type: 'text' }))).toEqual(['help', 'label'])
  })
})

describe('a draft changed while it was being saved', () => {
  const sent = addField(changeField(toDraft(hero), 'image', { name: 'picture' }), { name: 'cards', type: 'text' })
  const saved = { fields: [...toFields(sent).map(({ renamedFrom: _r, ...x }) => x as ComponentField), f('old', { removed: true })] }

  it('is what was saved when nothing was typed since', () => {
    expect(rebase(sent, sent, saved)).toEqual(toDraft(saved))
  })
  it('keeps later changes on top, under the saved names', () => {
    const cards = sent.at(-1)!.key
    let now = changeField(sent, cards, { name: 'tiles', showWhen: 'image' })
    now = addField(now, { name: 'later', type: 'string', showWhen: cards })
    const next = rebase(moveItem(now, 0, 1), sent, saved)
    expect(next.map((x) => [x.name, x.was])).toEqual([['picture', 'picture'], ['heading', 'heading'], ['caption', 'caption'], ['tiles', 'cards'], ['later', '']])
    expect(toFields(next).slice(2)).toEqual([
      { name: 'caption', type: 'string', showWhen: 'picture' },
      { name: 'tiles', type: 'text', showWhen: 'picture', renamedFrom: 'cards' },
      { name: 'later', type: 'string', showWhen: 'tiles' },
    ])
  })
})

it('usage can only move when a field that names a component changes', () => {
  const c = { fields: [f('heading'), f('body', { type: 'blocks', allow: ['hero'] })] }
  expect(namedComponents({ fields: [c.fields[1]!, f('title')] })).toBe(namedComponents(c))
  expect(namedComponents({ fields: [f('body', { type: 'blocks', allow: ['hero', 'quote'] })] })).not.toBe(namedComponents(c))
  expect(namedComponents({ fields: [{ ...c.fields[1]!, removed: true }] })).not.toBe(namedComponents(c))
})

describe('the order (US-R215)', () => {
  it('is the one the fields are sent in', () => {
    const d = moveItem(toDraft(hero), 2, 0)
    expect(names(toFields(d))).toEqual(['caption', 'heading', 'image'])
    expect(isReordered(hero, d)).toBe(true)
  })
  it('is unchanged by one field moved nowhere, a new field or a deleted one', () => {
    expect(isReordered(hero, moveItem(toDraft(hero), 0, 0))).toBe(false)
    expect(isReordered(hero, addField(toDraft(hero), { name: 'x', type: 'text' }))).toBe(false)
    expect(isReordered(hero, dropField(toDraft(hero), 'heading'))).toBe(false)
  })
})

describe('names', () => {
  it.each([
    ['', 'empty'],
    ['1st', 'shape'],
    ['has space', 'shape'],
    ['heading', 'taken'],
    ['subtitle', ''],
  ])('"%s" -> "%s"', (name, want) => {
    expect(fieldNameProblem(name, ['heading'])).toBe(want)
  })
  it('two fields share are found', () => {
    expect(sharedNames(changeField(toDraft(hero), 'image', { name: 'heading' }))).toEqual(['heading'])
  })
})

describe('the title (US-R240)', () => {
  it('is on for the first field until another is chosen, and one field at a time has it', () => {
    let d = toDraft({ fields: [f('heading'), f('subtitle')] })
    expect(titleState(d, 'heading')).toMatchObject({ on: true, byDefault: true })
    expect(titleState(d, 'subtitle')).toEqual({ can: true, on: false, byDefault: false, replaces: 'heading' })
    d = changeField(d, 'subtitle', { useAsTitle: true })
    expect(titleState(d, 'heading').on).toBe(false)
    d = changeField(d, 'heading', { useAsTitle: true })
    expect(d.filter((x) => x.useAsTitle).map((x) => x.name)).toEqual(['heading'])
  })
  it('is not offered for an image', () => {
    expect(titleState(toDraft(hero), 'image').can).toBe(false)
  })
})

describe('a condition (US-R241)', () => {
  it('offers the other fields, never the field itself or one that waits for it', () => {
    const d = toDraft(hero)
    expect(names(conditionChoices(d, 'image'))).toEqual(['heading'])
    expect(names(conditionChoices(d, 'heading'))).toEqual(['image', 'caption'])
    expect(dependsOn(d, 'image')).toEqual(['caption'])
  })
})

describe('a copy (US-R242)', () => {
  const d = toDraft({ fields: [f('heading', { required: true, maxLength: 80, width: 'half', group: 'SEO', useAsTitle: true }), f('body')] })
  it('comes right after the original with the same type, rules and display, without the title', () => {
    const out = toFields(duplicateField(d, 'heading', 'subheading'))
    expect(names(out)).toEqual(['heading', 'subheading', 'body'])
    expect(out[1]).toEqual({ name: 'subheading', type: 'string', required: true, maxLength: 80, width: 'half', group: 'SEO' })
  })
  it('of nothing changes nothing', () => {
    expect(duplicateField(d, 'gone', 'x')).toBe(d)
  })
})

describe('another type', () => {
  it('drops the old rules and says which, and keeps what every type has', () => {
    const [field] = toDraft({ fields: [f('heading', { help: 'h', maxLength: 5, i18n: true, useAsTitle: true, required: true })] })
    const next = withType(field!, type('boolean'))
    expect(toFields([next])).toEqual([{ name: 'heading', type: 'boolean', help: 'h', required: true }])
    expect(droppedSettings(field!, next).sort()).toEqual(['i18n', 'maxLength', 'useAsTitle'])
    expect(withType(field!, type('text', { translatable: true }))).toMatchObject({ i18n: true, useAsTitle: true })
  })
  it('starts with what the API needs', () => {
    expect(typeDefaults('blocks', ['card'])).toEqual({ allow: ['card'] })
    expect(typeDefaults('component', ['card'])).toEqual({ component: 'card' })
    expect(typeDefaults('reference', [], ['page', 'post'])).toEqual({ refs: ['page'] })
    expect(typeDefaults('richtext').formatting).toHaveLength(4)
    expect(typeDefaults('asset')).toEqual({ assetKinds: ['images'], requireAlt: true })
    expect(typeDefaults('string')).toEqual({})
  })
  it('lets a new link open in a new tab, and leaves the ones there are as they were (US-R234)', () => {
    expect(typeDefaults('link')).toEqual({ newTab: true })
    const saved = { fields: [f('more', { type: 'link' })] }
    expect(toFields(toDraft(saved))).toEqual([{ name: 'more', type: 'link' }])
    expect(isChanged(saved, toDraft(saved))).toBe(false)
  })
})

it('groups to choose are the three every component has, then its own (US-R238)', () => {
  expect(groupChoices(toDraft({ fields: [f('a', { group: 'Press' }), f('b', { group: 'SEO' })] }))).toEqual(['Content', 'SEO', 'Settings', 'Press'])
})
