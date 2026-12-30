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
const id = (n: number) => `00000000-0000-4000-8000-00000000000${n}`
const page = { id: id(1), type: 'page', title: album(0).title, slug: 'first', status: 'published' }
const draft = { id: id(2), type: 'page', title: album(1).title, slug: 'second', status: 'draft' }
const spare = { id: id(3), type: 'page', title: album(2).title, slug: 'third', status: 'published' }
const tree = vi.fn(async (_: { ids: string[] }) => [page, draft])
vi.stubGlobal('useResonans', () => ({ editor: { tree, findDocuments: async () => ({ documents: [page, spare], total: 2 }) } }))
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
  tree.mockClear()
  items.value = [
    { _key: 'a', label: A, link: { kind: 'page', target: page.id } },
    { _key: 'b', label: B, link: { kind: 'url', target: ADDRESS } },
    { _key: 'c', label: C, link: { kind: 'page', target: draft.id } },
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
    items.value = [{ _key: 'a', label: A, link: { kind: 'page', target: id(9) } }]
    await open()
    expect(row(A).text()).toContain('page is gone')
  })

  it('does not call a page gone when the pages could not be read', async () => {
    tree.mockRejectedValueOnce(new Error('offline'))
    await open()
    expect(row(A).text()).toContain('A name that could not be read')
    expect(w.text()).not.toContain('page is gone')
  })

  it('reads only the pages in use', async () => {
    await open()
    expect(tree.mock.calls.map(([asked]) => asked.ids)).toEqual([[page.id, draft.id]])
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

describe('the dialog of an item', () => {
  const dialog = () => document.querySelector<HTMLElement>('[role="dialog"]')
  const press = async (name: string) => {
    ;[...dialog()!.querySelectorAll('button')].find((b) => b.textContent!.trim() === name)!.click()
    await flushPromises()
  }
  const fill = async (el: HTMLInputElement, value: string) => {
    el.value = value
    el.dispatchEvent(new Event('input'))
    await flushPromises()
  }
  const label = () => dialog()!.querySelector<HTMLInputElement>('input[name="label"]')!
  const add = async () => {
    await w.get('.rz-addrow').trigger('click')
    await flushPromises()
  }

  it('finds the page with the search a link has', async () => {
    await open()
    await add()
    await fill(label(), band(3).name)
    await press('Choose a link')
    await vi.waitFor(() => expect(dialog()!.querySelectorAll('[role="option"]')).toHaveLength(2))
    dialog()!.querySelectorAll<HTMLElement>('[role="option"]')[1]!.click()
    await flushPromises()
    expect(dialog()!.textContent).toContain(spare.title)
    dialog()!.querySelector<HTMLInputElement>('input[type="checkbox"]')!.click()
    await press('Add')
    expect(dialog()).toBeNull()
    expect(items.value.at(-1)).toMatchObject({ label: band(3).name, link: { kind: 'page', target: spare.id, newTab: true } })
    // The page that was just found is not asked for again.
    expect(row(band(3).name).text()).toContain('/third')
    expect(tree).toHaveBeenCalledOnce()
  })

  it('asks for a label and a link, and for an address that is one', async () => {
    await open()
    await add()
    await press('Add')
    expect(dialog()!.textContent).toContain('Give the item a label.')
    expect(dialog()!.textContent).toContain('Choose a page or a web address.')
    await fill(label(), band(3).name)
    await press('Choose a link')
    ;[...dialog()!.querySelectorAll<HTMLElement>('[role="tab"]')].find((x) => x.textContent!.includes('Web address'))!.click()
    await flushPromises()
    const url = dialog()!.querySelector<HTMLInputElement>('input[type="url"]')!
    await fill(url, 'ftp://example.com')
    await press('Add')
    expect(dialog()!.textContent).toContain('Enter a web address that starts with https://')
    expect(items.value).toHaveLength(3)
    await fill(url, 'example.com/shop')
    await press('Add')
    expect(items.value.at(-1)!.link).toEqual({ kind: 'url', target: 'https://example.com/shop' })
  })

  it('says what to do about a page that is gone, and that it does not stop publishing', async () => {
    items.value = [{ _key: 'a', label: A, link: { kind: 'page', target: id(9) } }]
    await open()
    await choose(A, 'Edit')
    expect(dialog()!.textContent).toContain('Choose another page. The site leaves this item out until then.')
    expect(dialog()!.textContent).not.toContain('cannot be published')
  })
})
