// The Tags overlay, and the page tree's search on grundtone's parts.
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { plugins, resetNuxt, stubNuxt } from '~/test/nuxt'
import { tag } from '../../../test/fake'

stubNuxt()
const project = [
  { id: 't1', name: 'on-tour', label: tag(3), documents: 3, files: 1, createdAt: '', updatedAt: '' },
  { id: 't2', name: 'press', label: tag(4), documents: 1, files: 0, createdAt: '', updatedAt: '' },
]
const tags = { tags: vi.fn(async () => project), rename: vi.fn(async () => project[0]), remove: vi.fn(async () => 7) }
const tree = vi.fn(async (_q: { q: string; type: string }) => [])
vi.mock('~/composables/useTags', async (real) => ({ ...(await real<object>()), useTags: () => tags }))
vi.stubGlobal('useResonans', () => ({ editor: { tree } }))
vi.stubGlobal('useShell', () => ({ overlay: ref(null) }))

const TagsOverlay = (await import('./TagsOverlay.vue')).default
const PageTree = (await import('../editor/PageTree.vue')).default
const global = { plugins: [plugins], stubs: { EditorStatusLamp: true } }

beforeEach(() => {
  resetNuxt()
  document.body.innerHTML = ''
  vi.clearAllMocks()
})
afterEach(() => vi.useRealTimers())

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

  const open = async (props = {}) => {
    const w = mount(TagsOverlay, { props: { heading: false, ...props }, global, attachTo: document.body })
    await flushPromises()
    return w
  }
  const act = async (w: Awaited<ReturnType<typeof open>>, i: number, item: string) => {
    await w.findAll('.gt-overflow-menu button, [aria-haspopup=menu]')[i]!.trigger('click')
    await flushPromises()
    ;[...document.querySelectorAll<HTMLElement>('[role=menuitem]')].find((x) => x.textContent!.trim() === item)!.click()
    await flushPromises()
  }
  const dialog = () => document.querySelector<HTMLElement>('[role=dialog], [role=alertdialog]')!
  const words = () => dialog().textContent!.replaceAll(/\s+/g, ' ')

  it('US-R259 AC-2: has the technical name, the name and how many documents and files have each', async () => {
    const w = await open()
    expect(w.findAll('tbody tr').map((r) => r.findAll('td').slice(0, 4).map((x) => x.text()))).toEqual([[tag(3), 'on-tour', '3', '1'], [tag(4), 'press', '1', '0']])
    w.unmount()
  })

  it('US-R260 AC-1, AC-2: says who gets the new name, and what a site has to change, when the technical name is another', async () => {
    const w = await open()
    await act(w, 0, 'Rename')
    expect(words()).not.toContain('finds nothing')
    const name = document.querySelector<HTMLInputElement>('.gt-modal input[name="name"]')!
    name.value = 'tour'
    name.dispatchEvent(new Event('input', { bubbles: true }))
    await flushPromises()
    expect(words()).toContain('3 documents and 1 file get the new name, and so do any in the Bin.')
    expect(words()).toContain('A site that filters by on-tour finds nothing after this. Change its code to tour and rebuild the site.')
    ;[...dialog().querySelectorAll('button')].find((b) => b.textContent!.trim() === 'Save')!.click()
    await flushPromises()
    expect(tags.rename).toHaveBeenCalledWith('on-tour', { label: tag(3), name: 'tour' })
    w.unmount()
  })

  it('US-R260 AC-3: says who loses a tag before it is deleted, with the numbers of the table', async () => {
    const w = await open()
    await act(w, 0, 'Delete')
    expect(words()).toMatch(/3 ?documents lose the tag/)
    expect(words()).toMatch(/1 ?file loses the tag/)
    expect(words()).toContain('Documents and files in the Bin lose it too. None of them is deleted. This cannot be undone.')
    expect(words()).toContain('A site that filters by on-tour finds nothing after this.')
    expect(tags.remove).not.toHaveBeenCalled()
    ;[...dialog().querySelectorAll('button')].find((b) => b.textContent!.trim() === 'Delete the tag')!.click()
    await flushPromises()
    expect(tags.remove).toHaveBeenCalledWith('on-tour')
    w.unmount()
  })

  it('US-R259 AC-6: has the button in the middle while there are no tags, for those who may use it', async () => {
    tags.tags.mockResolvedValueOnce([])
    const w = await open()
    expect(w.get('.gt-empty-state').text()).toContain('New tag')
    expect(w.findAll('button').filter((b) => b.text() === 'New tag')).toHaveLength(1)
    w.unmount()
    tags.tags.mockResolvedValueOnce([])
    const reader = await open({ canEdit: false })
    expect(reader.findAll('button').filter((b) => b.text() === 'New tag')).toHaveLength(0)
    reader.unmount()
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
    expect(tree).toHaveBeenLastCalledWith({ q: 'ab', type: '', tags: [], problems: true })
    await w.get('select').setValue('page')
    expect(tree).toHaveBeenLastCalledWith({ q: 'ab', type: 'page', tags: [], problems: true })
    w.unmount()
  })
})
