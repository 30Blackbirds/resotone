// Choosing what a link and a reference point to (US-R234, US-R235, US-R236):
// the fields as an editor meets them, with the picker and the form around them.
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { computed, defineComponent, h, ref } from 'vue'
import { COMPONENT_EDITOR } from '~/composables/useComponentEditor'
import type { Field, TreeQuery } from '~/composables/useResonans'
import { plugins, resetNuxt, stubNuxt } from '~/test/nuxt'
import type { TreeItem } from '~/utils/editor/types'
import { image } from '../../../test/media'
import { pageId, treePage } from '../../../test/pages'

vi.mock('~/utils/telemetry', () => ({ track: vi.fn() }))
stubNuxt()
let all: TreeItem[] = []
const answer = async (f: TreeQuery) => {
  const types = [f.type ?? []].flat()
  const documents = all.filter((d) => (!types.length || types.includes(d.type)) && `${d.title} ${d.slug}`.toLowerCase().includes((f.q ?? '').toLowerCase()))
  return { documents: documents.slice(0, f.limit), total: documents.length }
}
const findDocuments = vi.fn(answer)
const tree = vi.fn(async (f: TreeQuery) => all.filter((d) => f.ids!.includes(d.id)))
const getAsset = vi.fn(async (id: string) => image(Number(id.slice(1))))
vi.stubGlobal('useResonans', () => ({ editor: { tree, findDocuments }, getAsset, listAssets: async () => ({ rules: {} }) }))
vi.stubGlobal('useMediaOverlay', () => ({ open: async () => [image(4)] }))
vi.stubGlobal('useAssetPictures', () => () => '')
const FieldForm = (await import('./FieldForm.vue')).default
const StatusLamp = (await import('../shell/StatusLamp.vue')).default

let w: VueWrapper
const canEdit = ref(true)
const values = ref<Record<string, unknown>>({})
/** One field in a form that keeps what it is given, as the editor does. */
async function open(field: Partial<Field>, value?: unknown) {
  values.value = { it: value }
  w = mount(
    defineComponent(() => () => h(FieldForm, { fields: [{ name: 'it', type: 'link', ...field }], values: values.value, onUpdate: (k: string, v: unknown) => (values.value = { [k]: v }) })),
    { global: { plugins: [plugins], components: { ShellStatusLamp: StatusLamp }, stubs: { transition: true }, provide: { [COMPONENT_EDITOR as symbol]: { canEdit: computed(() => canEdit.value) } } }, attachTo: document.body },
  )
  await flushPromises()
}
const stored = () => values.value.it
const named = (name: string) => w.findAll('button').find((b) => (b.attributes('aria-label') ?? b.text()) === name)
async function press(name: string) {
  const b = named(name)
  if (!b) throw new Error(`no button "${name}" among ${w.findAll('button').map((x) => x.attributes('aria-label') ?? x.text()).join(', ')}`)
  await b.trigger('click')
  await flushPromises()
}
const search = () => w.get<HTMLInputElement>('[role="combobox"]')
const options = () => w.findAll('[role="option"]').map((o) => o.get('.ts__text > span').text())
const chosen = () => w.findAll('.tr b').map((b) => b.text())
const activeOption = () => w.findAll('[role="option"]').findIndex((o) => o.attributes('id') === search().attributes('aria-activedescendant'))
const said = () => w.get('[role="status"]').text()
const focused = () => document.activeElement!.getAttribute('aria-label') ?? document.activeElement!.textContent!.trim()
const wait = async (ms = 200) => {
  await vi.advanceTimersByTimeAsync(ms)
  await flushPromises()
}
const title = (i: number) => treePage(i).title

beforeEach(() => {
  resetNuxt()
  vi.useFakeTimers()
  canEdit.value = true
  all = [treePage(0), treePage(1, { status: 'draft' }), treePage(2, { type: 'album', status: 'changed' })]
  findDocuments.mockReset().mockImplementation(answer)
  tree.mockClear()
})
afterEach(() => {
  w.unmount()
  vi.useRealTimers()
  document.body.innerHTML = ''
})

describe('a link that is chosen', () => {
  it('is a row with its lamp, title, address and type', async () => {
    await open({}, { kind: 'page', target: pageId(0) })
    expect(w.get('.tr').text()).toContain(`/${treePage(0).slug} · Page`)
    expect(chosen()).toEqual([title(0)])
    expect(w.get('.tr').text()).toContain('Published')
    expect(tree).toHaveBeenCalledOnce()
  })
  it('says at once that its page is deleted, and that one is not published', async () => {
    await open({}, { kind: 'page', target: pageId(8) })
    const row = w.get('.lf [role="group"]')
    expect(row.attributes('aria-label')).toBe('It: Deleted page')
    expect(w.get(`#${row.attributes('aria-describedby')}`).text()).toMatch(/^Choose another page, or remove the link/)
    values.value = { it: { kind: 'page', target: pageId(1) } }
    await flushPromises()
    expect(w.text()).toContain('Not published yet. The site leaves this link out until it is.')
  })
  it('claims nothing while the page is read, or when it cannot be', async () => {
    let fail!: (e: Error) => void
    tree.mockReturnValueOnce(new Promise((_, no) => (fail = no)))
    await open({}, { kind: 'page', target: pageId(0) })
    expect(chosen()).toEqual(['One moment…'])
    fail(new Error('500'))
    await flushPromises()
    expect(chosen()).toEqual(['A name that could not be read'])
    expect(w.find('.tr__said').exists()).toBe(false)
  })
  it('is cleared with the cross, and the cursor is where a new one is chosen', async () => {
    await open({}, { kind: 'page', target: pageId(0), newTab: true })
    await press(`Remove ${title(0)}`)
    expect(stored()).toBeUndefined()
    expect(focused()).toBe('It: Choose a link')
  })
  it('cannot be changed by a Viewer, who sees it', async () => {
    canEdit.value = false
    await open({ newTab: true }, { kind: 'page', target: pageId(0) })
    expect(chosen()).toEqual([title(0)])
    expect(w.findAll('button')).toHaveLength(0)
    values.value = {}
    await flushPromises()
    expect(w.text()).toContain('No link')
    expect(w.findAll('button')).toHaveLength(0)
  })
})

describe('the kinds of a link', () => {
  it('are tabs, only those the field allows', async () => {
    await open({})
    await press('It: Choose a link')
    expect(w.findAll('[role="tab"]').map((x) => x.text())).toEqual(['Page', 'Web address'])
  })
  it('are no tabs when there is one', async () => {
    await open({ linkKinds: ['page'] })
    await press('It: Choose a link')
    expect(w.find('[role="tab"]').exists()).toBe(false)
    expect(options()).toHaveLength(3)
  })
  it('start with the one it has, and leave out one that is no longer allowed', async () => {
    await open({ linkKinds: ['page', 'email'] }, { kind: 'url', target: 'https://example.com' })
    expect(chosen()).toEqual(['https://example.com'])
    await press('Change https://example.com')
    expect(w.findAll('[role="tab"]').map((x) => x.text())).toEqual(['Page', 'Email'])
  })
})

describe('an address', () => {
  const link = { kind: 'url', target: 'https://example.com', newTab: true }
  const box = () => w.get<HTMLInputElement>('.tp input')
  const press1 = async (key: string) => {
    await box().trigger('keydown', { key })
    await flushPromises()
  }
  const startOn = async (value?: unknown, field: Partial<Field> = {}) => {
    await open({ linkKinds: ['url', 'email', 'page'], newTab: true, ...field }, value)
    await press(value ? 'Change https://example.com' : 'It: Choose a link')
  }

  it.each([
    ['url', 'https://example.com/tickets', 'https://example.com/tickets'],
    ['url', 'example.com', 'https://example.com'],
    ['email', ' booking@example.com ', 'booking@example.com'],
  ])('of kind %s is stored while it is written, and not rewritten in the box: %s', async (kind, typed, target) => {
    await open({ linkKinds: [kind] })
    await press('It: Choose a link')
    expect(named('Use address')!.attributes('disabled')).toBeDefined()
    await box().setValue(typed)
    await flushPromises()
    expect(stored()).toEqual({ kind, target })
    expect(box().element.value.trim()).toBe(typed.trim())
    await press('Use address')
    expect(stored()).toEqual({ kind, target })
    expect(focused()).toBe(`Change ${target}`)
  })
  it('is kept with Enter, which closes the picker, but not while the box is empty', async () => {
    await startOn()
    await press1('Enter')
    expect(w.find('.tp').exists()).toBe(true)
    await box().setValue('https://example.org')
    await press1('Enter')
    expect(w.find('.tp').exists()).toBe(false)
    expect(stored()).toEqual({ kind: 'url', target: 'https://example.org' })
  })
  it.each([['a link', link], ['no link', undefined]])('gives way to %s that was there, with Cancel, Escape, an emptied box and another tab', async (_name, was) => {
    const ways: [string, () => Promise<unknown>][] = [
      ['Cancel', () => press('Cancel')],
      ['Escape', () => press1('Escape')],
      ['an emptied box', () => box().setValue('')],
      ['another tab', () => press('Email')],
    ]
    for (const [way, leave] of ways) {
      await startOn(was)
      await box().setValue('https://example.org')
      expect(stored(), way).toMatchObject({ target: 'https://example.org' })
      await leave()
      await flushPromises()
      expect(stored(), way).toEqual(was)
      expect(w.find('.tp').exists(), way).toBe(way.startsWith('an'))
      if (way.startsWith('an')) expect(box().element.value, way).toBe('')
      w.unmount()
    }
    await startOn(was)
  })
  it('is what was there again when its tab is opened again', async () => {
    await startOn(link)
    await box().setValue('https://example.org')
    await press('Page')
    await press('Web address')
    expect(box().element.value).toBe('https://example.com')
  })
  it('changes nothing when nothing is written', async () => {
    for (const leave of [() => press('Cancel'), () => press1('Escape'), () => press1('Enter'), () => press('Email')]) {
      await startOn(link)
      const was = values.value
      await leave()
      expect(values.value).toBe(was) // not even stored again
      w.unmount()
    }
    await startOn(link)
  })
  it('is followed by the box when Undo takes it back', async () => {
    await startOn(link)
    await box().setValue('https://example.org')
    expect(box().element.closest('[data-own-undo]')).toBeNull() // the document's Undo has the typing
    values.value = { it: link }
    await flushPromises()
    expect(box().element.value).toBe('https://example.com')
    values.value = {}
    await flushPromises()
    expect(box().element.value).toBe('')
    await press('Cancel')
    expect(stored()).toEqual(link)
  })
})

describe('a new tab', () => {
  const link = { kind: 'url', target: 'https://example.com' }
  it('is asked about only when the field allows it', async () => {
    await open({}, link)
    expect(w.find('input[type="checkbox"]').exists()).toBe(false)
    w.unmount()
    await open({ newTab: true }, link)
    await w.get('input[type="checkbox"]').setValue(true)
    expect(stored()).toEqual({ ...link, newTab: true })
    await w.get('input[type="checkbox"]').setValue(false)
    expect(stored()).toEqual(link)
  })
  it('is kept when the target is changed, and dropped when it is no longer allowed', async () => {
    for (const newTab of [true, undefined]) {
      await open({ newTab, linkKinds: ['page'] }, { ...link, newTab: true })
      expect(w.find('input[type="checkbox"]').exists()).toBe(true)
      await press('Change https://example.com')
      await w.get('[role="option"]').trigger('click')
      expect(stored()).toEqual({ kind: 'page', target: pageId(0), ...(newTab && { newTab }) })
      if (newTab) w.unmount()
    }
  })
})

describe('a file', () => {
  it('is taken from Media and shown by its name', async () => {
    await open({ linkKinds: ['asset'] })
    await press('It: Choose a link')
    expect(focused()).toBe('Choose a file')
    await press('Choose a file')
    expect(stored()).toEqual({ kind: 'asset', target: 'a4' })
    expect(w.get('.tr').text()).toContain(image(4).filename)
  })
  it.each([
    ['is gone', () => Promise.reject(Object.assign(new Error('404'), { statusCode: 404 }))],
    ['is in the bin', async () => image(1, { deletedAt: '2026-12-01T00:00:00Z' })],
  ])('that %s is said to be deleted', async (_name, get) => {
    getAsset.mockImplementationOnce(get)
    await open({ linkKinds: ['asset'] }, { kind: 'asset', target: 'a1' })
    expect(chosen()).toEqual(['Deleted file'])
  })
  it('that could not be read is not', async () => {
    getAsset.mockRejectedValueOnce(Object.assign(new Error('500'), { statusCode: 500 }))
    await open({ linkKinds: ['asset'] }, { kind: 'asset', target: 'a1' })
    expect(w.text()).not.toContain('Deleted')
  })
})

describe('searching for a page', () => {
  const start = async () => {
    await open({ linkKinds: ['page'] })
    await press('It: Choose a link')
  }
  it('shows pages before anything is typed, with the cursor in the box', async () => {
    await start()
    expect(document.activeElement).toBe(search().element)
    expect(options()).toEqual([0, 1, 2].map(title))
    expect(said()).toBe('3 pages')
    expect(search().attributes('aria-expanded')).toBe('true')
    expect(w.findAll('[role="option"]')[2]!.text()).toContain(`/${treePage(2).slug} · Album`)
  })
  it('asks the server a moment after the last key, without the slash an address is shown with', async () => {
    await start()
    findDocuments.mockClear()
    const slug = treePage(1).slug
    await search().setValue('x')
    await search().setValue(`/${slug}`)
    await wait(199)
    expect(findDocuments).not.toHaveBeenCalled()
    await wait(1)
    expect(findDocuments.mock.calls).toEqual([[expect.objectContaining({ q: slug })]])
    expect(options()).toEqual([title(1)])
    expect(said()).toBe('1 page')
  })
  it('marks what was searched for in the titles', async () => {
    await start()
    const part = title(0).slice(1, 4)
    await search().setValue(part.toUpperCase())
    await wait()
    expect(w.get('mark').text()).toBe(part)
    expect(options()[0]).toBe(title(0))
  })
  it('never shows a late answer over a newer one', async () => {
    await start()
    let late!: (v: { documents: TreeItem[]; total: number }) => void
    findDocuments.mockReturnValueOnce(new Promise((r) => (late = r)))
    await search().setValue('a')
    await wait()
    await search().setValue(title(1))
    await wait()
    expect(options()).toEqual([title(1)])
    late({ documents: [treePage(0)], total: 1 })
    await flushPromises()
    expect(options()).toEqual([title(1)])
  })
  it('is worked with the keys: arrows, Home, End and Enter', async () => {
    await start()
    const key = async (k: string) => {
      await search().trigger('keydown', { key: k })
      return activeOption()
    }
    expect(activeOption()).toBe(0)
    expect([await key('ArrowDown'), await key('End'), await key('ArrowDown'), await key('ArrowUp'), await key('Home')]).toEqual([1, 2, 0, 2, 0])
    await key('ArrowDown')
    await key('Enter')
    await flushPromises()
    expect(stored()).toEqual({ kind: 'page', target: pageId(1) })
    expect(chosen()).toEqual([title(1)])
    expect(tree).not.toHaveBeenCalled() // what was chosen is known
    expect(focused()).toBe(`Change ${title(1)}`)
  })
  it('chooses nothing with Enter while the answer is awaited', async () => {
    await start()
    await search().setValue(title(1))
    expect(search().attributes('aria-activedescendant')).toBeUndefined()
    await search().trigger('keydown', { key: 'Enter' })
    expect(stored()).toBeUndefined()
  })
  it('is left with Escape, which goes no further', async () => {
    const outside = vi.fn()
    document.body.addEventListener('keydown', outside)
    await start()
    await search().trigger('keydown', { key: 'Escape' })
    await flushPromises()
    expect(w.find('.tp').exists()).toBe(false)
    expect(focused()).toBe('It: Choose a link')
    expect(outside).not.toHaveBeenCalled()
    document.body.removeEventListener('keydown', outside)
  })
  it('says that nothing was found, and that there is nothing yet', async () => {
    await start()
    await search().setValue('gasolin')
    await wait()
    expect(said()).toBe('No page is called “gasolin”Search by title or address.')
    expect(search().attributes('aria-expanded')).toBe('false')
    all = []
    await search().setValue('')
    await wait()
    expect(said()).toBe('Nothing to choose yet')
  })
  it('says that it looks, and that it failed, and tries again', async () => {
    let fail!: (e: Error) => void
    findDocuments.mockReturnValueOnce(new Promise((_, no) => (fail = no)))
    await start()
    expect(said()).toBe('One moment…')
    fail(new Error('500'))
    await flushPromises()
    expect(w.get('[role="alert"]').text()).toContain('The search failed.')
    await press('Try again')
    expect(options()).toHaveLength(3)
    expect(w.find('[role="alert"]').exists()).toBe(false)
  })
  it('says how many there are when not all are shown', async () => {
    all = Array.from({ length: 25 }, (_, i) => treePage(i % 5, { id: pageId(i) }))
    await start()
    expect(options()).toHaveLength(20)
    expect(said()).toBe('The first 20 of 25. Write more to find others.')
  })
})

describe('a reference', () => {
  const album = (i: number, more: Partial<TreeItem> = {}) => treePage(i, { type: 'album', ...more })
  beforeEach(() => {
    all = [album(0), album(1), album(2), treePage(3)]
  })
  it('offers only the types the field takes, and stores the id', async () => {
    await open({ type: 'reference', refs: ['album'] })
    await press('It: Choose Album')
    expect(findDocuments).toHaveBeenCalledWith(expect.objectContaining({ type: ['album'], globals: true }))
    expect(options()).toEqual([0, 1, 2].map(title))
    expect(w.text()).toContain('Only the type Album can be chosen here')
    expect(said()).toBe('3 documents')
    await w.get('[role="option"]').trigger('click')
    await flushPromises()
    expect(stored()).toBe(pageId(0))
    expect(focused()).toBe(`Change ${title(0)}`)
    await press(`Remove ${title(0)}`)
    expect(stored()).toBeUndefined()
  })
  it('takes the older single type, and several', async () => {
    await open({ type: 'reference', ref: 'album' })
    expect(named('It: Choose Album')).toBeDefined()
    w.unmount()
    await open({ type: 'reference', refs: ['album', 'page'] })
    await press('It: Choose a document')
    expect(options()).toHaveLength(4)
    expect(w.text()).toContain('Only these types can be chosen here: Album, Page')
  })
  it('is changed and left as it was', async () => {
    await open({ type: 'reference', refs: ['album'] }, pageId(0))
    await press(`Change ${title(0)}`)
    expect(chosen()).toEqual([])
    await press('Cancel')
    expect(chosen()).toEqual([title(0)])
    await press(`Change ${title(0)}`)
    expect(options()).toEqual([1, 2].map(title)) // not the one it has
    await w.get('[role="option"]').trigger('click')
    expect(stored()).toBe(pageId(1))
  })
  it('knows a global component, which has no address', async () => {
    all = [treePage(5, { type: 'General', slug: '', title: 'General' })]
    await open({ type: 'reference', refs: ['General'] }, pageId(5))
    expect(tree).toHaveBeenCalledWith({ ids: [pageId(5)], globals: true })
    expect(w.get('.tr').text()).toMatch(/^Published\s*General\s*General/)
    expect(w.text()).not.toContain('Deleted')
  })
  it('says that one is deleted', async () => {
    await open({ type: 'reference', refs: ['album'] }, pageId(8))
    expect(chosen()).toEqual(['Deleted: Album'])
    expect(w.text()).toContain('Choose another, or remove this one.')
  })

  describe('to several documents', () => {
    const several = { type: 'reference' as const, refs: ['album'], multiple: true }
    it('adds each once, after those there are', async () => {
      await open(several, [pageId(1)])
      await press('It: Add Album')
      expect(chosen()).toEqual([title(1)])
      expect(options()).toEqual([0, 2].map(title))
      expect(said()).toBe('2 documents')
      await w.get('[role="option"]').trigger('click')
      await flushPromises()
      expect(stored()).toEqual([pageId(1), pageId(0)])
      expect(focused()).toBe('It: Add Album')
    })
    it('says that there are no more when all are chosen', async () => {
      await open(several, [0, 1, 2].map(pageId))
      await press('It: Add Album')
      expect(said()).toBe('Nothing more to choose')
    })
    it('changes one in its place, moves them and takes one out', async () => {
      await open(several, [0, 1, 2].map(pageId))
      all.push(album(4))
      await press(`Change ${title(1)}`)
      await w.get('[role="option"]').trigger('click')
      await flushPromises()
      expect(stored()).toEqual([0, 4, 2].map(pageId))
      expect(focused()).toBe(`Change ${title(4)}`)
      await w.findAll('.gt-sortable-list__handle')[0]!.trigger('keydown', { key: 'ArrowDown' })
      await flushPromises()
      expect(stored()).toEqual([4, 0, 2].map(pageId))
      await press(`Remove ${title(0)}`)
      expect(stored()).toEqual([4, 2].map(pageId))
      expect(focused()).toBe(`Change ${title(2)}`)
    })
    it('can be moved from the menu, for those who cannot drag', async () => {
      await open(several, [0, 1].map(pageId))
      await press(`Actions for ${title(1)}`)
      ;[...document.querySelectorAll<HTMLElement>('[role="menuitem"]')].find((x) => x.textContent!.trim() === 'Move up')!.click()
      await flushPromises()
      expect(stored()).toEqual([1, 0].map(pageId))
    })
    it('are only read by a Viewer', async () => {
      canEdit.value = false
      await open(several, [0, 1].map(pageId))
      expect(chosen()).toEqual([0, 1].map(title))
      expect(w.findAll('button')).toHaveLength(0)
    })
  })
})
