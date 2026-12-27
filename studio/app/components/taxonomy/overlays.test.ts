// The Lists and Tags overlays and the page tree on grundtone's parts: the
// pager, the search that waits for a pause, the CSV download, and the
// technical names proposed from a label.
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { downloadBlob } from '@grundtone/utils'
import { plugins, resetNuxt, stubNuxt } from '~/test/nuxt'
import { tag, venue } from '../../../test/fake'

vi.mock('@grundtone/utils', async (real) => ({ ...(await real<typeof import('@grundtone/utils')>()), downloadBlob: vi.fn(() => true) }))

stubNuxt()
const list = { id: 'l1', name: 'venues', label: 'Venues', entries: 250, languages: [], createdAt: '', updatedAt: '' }
const row = (i: number) => ({ value: venue(i).name, names: {}, position: i + 1 })
const csv = new Blob(['value'])
const lists = {
  lists: vi.fn(async () => [list]),
  usage: vi.fn(async () => []),
  entries: vi.fn(async (_list: string, _opts: { search: string; offset: number }) => ({ entries: [row(0)], total: 250 })),
  exportCSV: vi.fn(async () => csv),
}
const tags = { tags: vi.fn(async () => [{ id: 't1', name: 'x', label: tag(3), documents: 0, files: 0, createdAt: '', updatedAt: '' }]) }
const tree = vi.fn(async (_q: { q: string; type: string }) => [])
vi.mock('~/composables/useLists', async (real) => ({ ...(await real<object>()), useLists: () => lists }))
vi.mock('~/composables/useTags', async (real) => ({ ...(await real<object>()), useTags: () => tags }))
vi.stubGlobal('useResonans', () => ({ editor: { tree } }))
vi.stubGlobal('useShell', () => ({ overlay: ref(null) }))

const ListsOverlay = (await import('./ListsOverlay.vue')).default
const TagsOverlay = (await import('./TagsOverlay.vue')).default
const PageTree = (await import('../editor/PageTree.vue')).default
const global = { plugins: [plugins], stubs: { EditorStatusLamp: true } }

beforeEach(() => {
  resetNuxt()
  document.body.innerHTML = ''
  vi.clearAllMocks()
})
afterEach(() => vi.useRealTimers())

async function openList() {
  const w = mount(ListsOverlay, { props: { heading: false }, global, attachTo: document.body })
  await flushPromises()
  return w
}

describe('Lists', () => {
  it('pages through a long list', async () => {
    const w = await openList()
    const nav = w.get('.gt-pagination')
    expect(nav.get('.gt-pagination__range').text()).toBe('1–100 of 250')
    await nav.findAll('button').at(-1)!.trigger('click')
    await flushPromises()
    expect(lists.entries).toHaveBeenLastCalledWith('venues', { search: '', offset: 100 })
    expect(w.get('.gt-pagination__range').text()).toBe('101–200 of 250')
    w.unmount()
  })

  it('searches after a pause, from the first page, and keeps the newest answer', async () => {
    const w = await openList()
    await w.get('.gt-pagination').findAll('button').at(-1)!.trigger('click')
    await flushPromises()
    vi.useFakeTimers()
    const calls = lists.entries.mock.calls.length
    let slow = (_: { entries: ReturnType<typeof row>[]; total: number }) => {}
    lists.entries.mockImplementationOnce(() => new Promise((done) => (slow = done)))
    const box = w.get('input[type=search]')
    await box.setValue('a')
    await box.setValue('ab')
    expect(lists.entries).toHaveBeenCalledTimes(calls)
    await vi.advanceTimersByTimeAsync(250)
    expect(lists.entries).toHaveBeenCalledTimes(calls + 1)
    expect(lists.entries).toHaveBeenLastCalledWith('venues', { search: 'ab', offset: 0 })
    lists.entries.mockResolvedValueOnce({ entries: [row(2)], total: 1 })
    await box.setValue('abc')
    await vi.advanceTimersByTimeAsync(250)
    slow({ entries: [row(1)], total: 1 })
    await vi.advanceTimersByTimeAsync(0)
    expect(w.text()).toContain(row(2).value)
    expect(w.text()).not.toContain(row(1).value)
    w.unmount()
  })

  it('saves the export under the name of the list', async () => {
    const w = await openList()
    await w.findAll('button').find((b) => b.text() === 'Export CSV')!.trigger('click')
    await flushPromises()
    expect(downloadBlob).toHaveBeenCalledWith(csv, 'venues.csv')
    w.unmount()
  })
})

describe('Tags', () => {
  it('proposes a technical name until one is typed', async () => {
    const w = mount(TagsOverlay, { props: { heading: false }, global, attachTo: document.body })
    await flushPromises()
    await w.findAll('button').find((b) => b.text() === 'New tag')!.trigger('click')
    await flushPromises()
    const field = (name: string) => document.querySelector<HTMLInputElement>(`.gt-modal input[name="${name}"]`)!
    const type = async (name: string, value: string) => {
      field(name).value = value
      field(name).dispatchEvent(new Event('input', { bubbles: true }))
      await flushPromises()
    }
    await type('label', tag(3))
    expect(field('name').value).toBe('smoerrebroed-soul')
    await type('name', 'soul')
    await type('label', tag(4))
    expect(field('name').value).toBe('soul')
    w.unmount()
  })

  it('announces a search that finds nothing', async () => {
    const w = mount(TagsOverlay, { props: { heading: false }, global })
    await flushPromises()
    await w.get('input[type=search]').setValue('zzz')
    expect(w.get('.gt-empty-state[role=status]').text()).toBe('No tags match')
    w.unmount()
  })
})

describe('the page tree', () => {
  it('waits for a pause in the search and answers a type at once', async () => {
    vi.useFakeTimers()
    const w = mount(PageTree, { props: { types: ['page'] }, global })
    await vi.advanceTimersByTimeAsync(0)
    expect(tree).toHaveBeenCalledTimes(1)
    await w.get('input[type=search]').setValue('ab')
    expect(tree).toHaveBeenCalledTimes(1)
    await vi.advanceTimersByTimeAsync(250)
    expect(tree).toHaveBeenLastCalledWith({ q: 'ab', type: '', tag: '', problems: true })
    await w.get('select').setValue('page')
    expect(tree).toHaveBeenLastCalledWith({ q: 'ab', type: 'page', tag: '', problems: true })
    w.unmount()
  })
})
