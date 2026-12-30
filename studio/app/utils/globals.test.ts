// The rules of Global settings that decide something without Nuxt: the name of
// a navigation, its items, what an item links to, and which tab opens.
// All names come from rockfaker (seed 42).
import { describe, expect, it } from 'vitest'
import { album, band } from '../../test/fake'
import {
  formFields,
  globalLabel,
  itemsOf,
  moveItem,
  navigationField,
  componentNameProblem,
  newKey,
  pickTab,
  tabOrder,
  validAddress,
  type Global,
  type GlobalComponent,
  type NavItem,
} from './globals'
import { GLOBAL_NAME, tabLabel } from './names'

// A component name from a band name: letters and digits only.
const ident = (s: string) => s.normalize('NFKD').replace(/[^A-Za-z0-9]/g, '')
const main = ident(band(0).name)
const footer = ident(band(1).name)

const component = (name: string, fields: GlobalComponent['fields']): GlobalComponent => ({
  id: `id-${name}`,
  name,
  kind: 'global',
  fields,
  version: 1,
})
const global = (name: string, navigation = false): Global => ({
  component: component(name, navigation ? [{ name: 'items', type: 'navigation' as never }] : []),
  navigation,
  document: { id: '', type: name, title: '', slug: '', body: {}, status: 'draft', version: 0, createdAt: '', updatedAt: '', tags: [] },
})
const item = (key: string, label: string, link: NavItem['link']): NavItem => ({ _key: key, label, link })

describe('navigation names (US-R152, US-R155)', () => {
  it('takes a component name', () => {
    expect(componentNameProblem(main, [])).toBe('')
    expect(componentNameProblem(`${main}_2`, [])).toBe('')
  })

  it('refuses an empty name, a name of the wrong shape and a taken one', () => {
    expect(componentNameProblem('  ', [])).toBe('empty')
    expect(componentNameProblem(`2${main}`, [])).toBe('shape')
    expect(componentNameProblem(`${main}-menu`, [])).toBe('shape')
    // A site may put a global's name in an address (US-R153).
    expect(componentNameProblem(`${main}-menu`, [], '', GLOBAL_NAME)).toBe('')
    expect(componentNameProblem(`-${main}`, [], '', GLOBAL_NAME)).toBe('shape')
    expect(componentNameProblem(main.toLowerCase(), [main])).toBe('taken')
  })

  it('lets a rename keep its own name', () => {
    expect(componentNameProblem(main, [main, footer], main)).toBe('')
    expect(componentNameProblem(footer, [main, footer], main)).toBe('taken')
  })
})

describe('items (US-R153, US-R154)', () => {
  const a = item('a', album(0).title, { kind: 'page', target: 'p1' })
  const b = item('b', album(1).title, { kind: 'url', target: 'https://example.com' })
  const c = item('c', album(2).title, { kind: 'page', target: 'p2' })

  it('moves an item, and leaves the list alone for a move out of range', () => {
    expect(moveItem([a, b, c], 2, 0).map((x) => x._key)).toEqual(['c', 'a', 'b'])
    expect(moveItem([a, b, c], 0, 1).map((x) => x._key)).toEqual(['b', 'a', 'c'])
    const same = [a, b]
    expect(moveItem(same, 0, 5)).toBe(same)
    expect(moveItem(same, 1, 1)).toBe(same)
  })

  it('gives a new item a key no other item has', () => {
    const keys = ['a', 'a', 'b', 'z']
    expect(newKey([a, b], () => keys.shift()!)).toBe('z')
  })

  it('reads items only from a list', () => {
    expect(itemsOf([a])).toEqual([a])
    expect(itemsOf(undefined)).toEqual([])
    expect(itemsOf({ items: [a] })).toEqual([])
  })

  it('takes http and https addresses only', () => {
    expect(validAddress('https://example.com/tour')).toBe(true)
    expect(validAddress(' http://example.com ')).toBe(true)
    expect(validAddress('ftp://example.com')).toBe(false)
    expect(validAddress('example.com')).toBe(false)
  })
})

describe('components (US-R150, US-R151)', () => {
  it('puts a navigation field in its own table, not among the fields', () => {
    const c = component(main, [
      { name: 'siteName', type: 'string' },
      { name: 'items', type: 'navigation' as never },
      { name: 'old', type: 'string', removed: true },
    ])
    expect(navigationField(c)).toBe('items')
    expect(formFields(c).map((f) => f.name)).toEqual(['siteName'])
    expect(navigationField(component(footer, [{ name: 'siteName', type: 'string' }]))).toBeUndefined()
  })

  it('names a tab after its component in words', () => {
    expect(tabLabel('SEO_defaults')).toBe('SEO defaults')
    expect(tabLabel('footer-menu')).toBe('Footer menu')
    expect(tabLabel('mainMenu')).toBe('Main menu')
    expect(tabLabel('General')).toBe('General')
    expect(tabLabel(main)).toBe(tabLabel(main).charAt(0).toUpperCase() + tabLabel(main).slice(1))
  })

  it('puts the general settings first, then the navigations, then the rest, each by age', () => {
    const [general, seo, cookies] = ['General', 'SEO_defaults', 'Cookies'].map((n) => global(n))
    const [header, foot] = [global(main, true), global(footer, true)]
    const order = (gs: Global[]) => tabOrder(gs).map((g) => g.component.name)
    expect(order([general!, seo!, header, cookies!, foot])).toEqual(['General', main, footer, 'SEO_defaults', 'Cookies'])
    expect(order([header, general!, foot])).toEqual(['General', main, footer])
    expect(order([header, foot])).toEqual([main, footer])
    expect(order([])).toEqual([])
  })

  it('calls a navigation by its exact name, and anything else in words', () => {
    expect(globalLabel(global('foot_Menu', true))).toBe('foot_Menu')
    expect(globalLabel(global('SEO_defaults'))).toBe('SEO defaults')
  })

  it('opens the tab asked for when it exists, else the first', () => {
    const gs = [global(main), global(footer, true)]
    expect(pickTab(gs, footer)).toBe(footer)
    expect(pickTab(gs, 'nothing')).toBe(main)
    expect(pickTab(gs, undefined)).toBe(main)
    expect(pickTab([], footer)).toBe('')
  })
})
