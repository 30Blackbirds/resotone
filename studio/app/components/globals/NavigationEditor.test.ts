// The items of a navigation (US-R152): what the table shows, and the ways an
// item is moved, edited and removed.
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { plugins, resetNuxt, stubNuxt } from '~/test/nuxt'
import type { NavItem } from '~/utils/globals'
import { album, band } from '../../../test/fake'

const { track } = vi.hoisted(() => ({ track: vi.fn() }))
vi.mock('~/utils/telemetry', () => ({ track }))

stubNuxt()
const page = { id: 'd1', title: album(0).title, slug: 'first', status: 'published' }
const draft = { id: 'd2', title: album(1).title, slug: 'second', status: 'draft' }
vi.stubGlobal('useResonans', () => ({ editor: { tree: async () => [page, draft] } }))
const NavigationEditor = (await import('./NavigationEditor.vue')).default

const [A, B, C] = [band(0).name, band(1).name, band(2).name]
const ADDRESS = 'https://example.com/tickets'
const items = ref<NavItem[]>([])

let w: VueWrapper
async function open(canEdit = true) {
  w = mount(
    { components: { NavigationEditor }, setup: () => ({ items, canEdit }), template: '<NavigationEditor v-model:items="items" name="menu" :can-edit="canEdit" />' },
    { global: { plugins: [plugins], stubs: { transition: true } }, attachTo: document.body },
  )
  await flushPromises()
}
const rows = () => w.findAll('tbody tr')
const row = (label: string) => rows().find((r) => r.text().includes(label))!
const order = () => items.value.map((i) => i.label)
const grip = (label: string) => row(label).get<HTMLElement>('.sortable-list__handle')
const more = (label: string) => row(label).get<HTMLElement>('[aria-haspopup]')
const said = () => w.findAll('[role="status"], [aria-live]').map((x) => x.text()).filter((x) => x.includes(' is number '))
async function choose(label: string, action: string) {
  await more(label).trigger('click')
  await row(label).findAll('[role="menuitem"]').find((x) => x.text() === action)!.trigger('click')
  await flushPromises()
}

beforeEach(() => {
  resetNuxt()
  track.mockClear()
  items.value = [
    { _key: 'a', label: A, link: { kind: 'page', target: 'd1' } },
    { _key: 'b', label: B, link: { kind: 'url', target: ADDRESS } },
    { _key: 'c', label: C, link: { kind: 'page', target: 'd2' } },
  ]
})
afterEach(() => w.unmount())

describe('the table', () => {
  it('has the columns by name and what each item links to', async () => {
    await open()
    expect(w.findAll('th').map((x) => x.text())).toEqual(['Move', 'Label', 'Links to', 'Actions'])
    expect(w.get('caption').text()).toBe('Items of menu')
    expect(row(A).text()).toContain(`${page.title} /first`)
    expect(row(B).text()).toMatch(new RegExp(`${ADDRESS}\\s*external`))
    expect(row(C).text()).toContain('page is not published')
    expect(row(A).text()).not.toContain('page is not published')
  })

  it('flags a page that is gone', async () => {
    items.value = [{ _key: 'a', label: A, link: { kind: 'page', target: 'nowhere' } }]
    await open()
    expect(row(A).text()).toContain('page is gone')
  })

  it('has no grips and no menus for who can only read', async () => {
    await open(false)
    expect(w.findAll('th').map((x) => x.text())).toEqual(['Label', 'Links to'])
    expect(w.findAll('tbody button')).toEqual([])
  })
})

describe('the order', () => {
  it.each([false, true])('is changed with the arrow keys on the grip (Alt: %s)', async (altKey) => {
    await open()
    grip(C).element.focus()
    await grip(C).trigger('keydown', { key: 'ArrowUp', altKey })
    await flushPromises()
    expect(order()).toEqual([A, C, B])
    expect(document.activeElement).toBe(grip(C).element)
    expect(said()).toEqual([`${C} is number 2 of 3`])
    expect(track.mock.calls.map(([name]) => name)).toEqual(['navigation.reordered'])
  })

  it('is changed with Move up and Move down, which keep the focus and say where the item is', async () => {
    await open()
    more(A).element.focus()
    await choose(A, 'Move down')
    expect(order()).toEqual([B, A, C])
    expect(document.activeElement).toBe(more(A).element)
    expect(said()).toEqual([`${A} is number 2 of 3`])
    await choose(C, 'Move up')
    expect(order()).toEqual([B, C, A])
  })
})

describe('the menu of an item', () => {
  it('edits and removes that item, also after a move', async () => {
    await open()
    await choose(A, 'Move down')
    await choose(A, 'Edit')
    expect(document.querySelector<HTMLInputElement>('[role="dialog"] input')!.value).toBe(A)
    await choose(B, 'Remove')
    expect(order()).toEqual([A, C])
  })
})
