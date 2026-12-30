// The view Changes (US-R168): what a person reads there, and what a screen
// reader does.
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { Field } from '~/composables/useResonans'
import type { Component } from '~/utils/editor/componentTree'
import type { Side } from '~/utils/editor/compare'
import type { EditorDocument, HistoryEntry } from '~/utils/editor/types'
import { plugins, resetNuxt, stubNuxt } from '~/test/nuxt'
import { album, band, people, richText, text, tour, venue } from '../../../test/fake'
import { pageId, treePage } from '../../../test/pages'

stubNuxt()
const notFound = Object.assign(new Error('404'), { response: { status: 404 } })
const FILES: Record<string, string> = { quay: 'quay.jpg', stage: 'stage.jpg' }
const api = {
  getDocument: vi.fn<() => Promise<Side>>(),
  getAsset: vi.fn(async (id: string) => {
    if (!FILES[id]) throw notFound
    return { id, kind: 'image', filename: FILES[id], url: `/_assets/${id}.jpg` }
  }),
  editor: { history: vi.fn<() => Promise<HistoryEntry[]>>(), version: vi.fn<(id: string, v: number) => Promise<Side>>(), tree: vi.fn(async () => [treePage(2)]) },
}
vi.stubGlobal('useResonans', () => api)
vi.stubGlobal('useAssetPictures', (await import('~/composables/useAssetPictures')).useAssetPictures)
const entries = vi.fn(async () => ({ entries: [{ value: 'v1', names: { en: venue(0).name }, position: 0 }, { value: 'v2', names: { en: venue(1).name }, position: 1 }], total: 2 }))
vi.mock('~/composables/useLists', async (real) => ({ ...(await real<object>()), useLists: () => ({ entries }) }))
const ChangesView = (await import('./ChangesView.vue')).default

const f = (name: string, type: Field['type'], more: Partial<Field> = {}): Field => ({ name, type, ...more })
const model = {
  fields: [f('body', 'blocks')],
  components: [{ name: 'card', fields: [
    f('title', 'string'), f('words', 'text', { i18n: true }), f('image', 'asset'), f('on', 'boolean', { label: 'Sold out' }), f('day', 'date'), f('venue', 'enum', { list: 'venues' }),
    f('sizes', 'enum', { multiple: true, options: ['S', 'M'] }), f('more', 'link'), f('next', 'reference'), f('text', 'richtext'),
  ] }],
}
const card = (key: string, more: Record<string, unknown> = {}): Component => ({ _type: 'card', _key: key, title: band(0).name, ...more })
const side = (...body: Component[]): Side => ({ title: album(0).title, slug: 'home', body: { body } })
const doc = (more: Partial<EditorDocument> = {}): EditorDocument => ({
  id: 'd1', type: 'page', title: album(0).title, slug: 'home', body: {}, status: 'changed', version: 12, publishedAt: '2026-12-26T13:02:00Z', createdAt: '', updatedAt: '', tags: [], ...more,
})
const entry = (version: number): HistoryEntry => ({ version, action: 'saved', title: '', createdAt: '2026-12-26T10:20:00Z' })

let w: VueWrapper
async function open(now: Side, more: { doc?: EditorDocument; version?: number } = {}) {
  w = mount(ChangesView, {
    props: { doc: more.doc ?? doc(), now, title: album(0).title, model, main: 'da', languages: ['da', 'en'], locale: 'en', version: more.version },
    global: { plugins: [plugins] },
  })
  await flushPromises()
}
beforeEach(() => {
  w?.unmount()
  vi.useRealTimers()
  resetNuxt()
  vi.clearAllMocks()
  api.getDocument.mockResolvedValue(side(card('c1')))
  api.editor.history.mockResolvedValue([entry(12), entry(11), entry(10)])
})
const cards = () => w.findAll('.cw__card')
/** Every row as "label: what a screen reader hears". */
const rows = () => w.findAll('.cw__row').map((r) => `${r.get('dt').text()}: ${r.get('dd').text().replace(/\s+/g, ' ')}`)
const count = () => w.get('[role="status"]').text()
const button = (name: string) => w.findAll('button').find((b) => b.text() === name)
const select = () => w.get<HTMLSelectElement>('select')

describe('US-R168: what is listed', () => {
  it('AC-4: has a group for each component with what happened to it, and the page itself first', async () => {
    api.getDocument.mockResolvedValue(side(card('c1'), card('c2'), card('c3'), card('c4')))
    await open({ ...side(card('c5'), card('c1', { title: tour(0).name }), card('c4'), card('c3')), title: album(1).title, slug: 'new' })
    expect(cards().map((c) => c.get('.gt-badge--outlined').text())).toEqual(['Changed', 'Added', 'Changed', 'Removed', 'Moved'])
    expect(cards()[0]!.get('h2').text()).toBe('Page Info')
    expect(cards()[4]!.text()).toMatch(/Was number \d, is now number \d\./)
    expect(count()).toBe('6 changes')
  })

  it('AC-5: says removed and added in words and marks them in the page, not by colour alone', async () => {
    await open(side(card('c1', { title: tour(0).name })))
    expect(rows()).toEqual([`Title: removed: ${band(0).name} added: ${tour(0).name}`])
    expect(w.get('del').text()).toContain(band(0).name)
    expect(w.get('ins').text()).toContain(tour(0).name)
    expect(count()).toBe('1 change')
  })

  it('AC-7: names the language of a translated field', async () => {
    api.getDocument.mockResolvedValue(side(card('c1', { words: { da: text(0) } })))
    await open(side(card('c1', { words: { da: text(0), en: text(1) } })))
    expect(rows()).toEqual([`Words · English: added: ${text(1)}`])
  })

  it('AC-6: shows an image before and now, by its file name', async () => {
    api.getDocument.mockResolvedValue(side(card('c1', { image: 'quay' })))
    await open(side(card('c1', { image: 'stage' })))
    expect(w.findAll('figure').map((x) => [x.get('img').attributes('src'), x.get('figcaption').text()])).toEqual([['/_assets/quay.jpg', 'Before: quay.jpg'], ['/_assets/stage.jpg', 'Now: stage.jpg']])
  })

  it('AC-6: gives values in words, never ids', async () => {
    api.getDocument.mockResolvedValue(side(card('c1', { on: false, day: '2026-12-01', venue: 'v1', sizes: ['S'], more: { kind: 'page', target: pageId(2) }, next: pageId(2) })))
    await open(side(card('c1', { on: true, day: '2026-12-02', venue: 'v2', sizes: ['S', 'M'], more: { kind: 'asset', target: 'quay', newTab: true }, next: 'gone' })))
    expect(rows()).toEqual([
      'Sold out: removed: No added: Yes', 'Day: removed: 1 Dec 2026 added: 2 Dec 2026', `Venue: removed: ${venue(0).name} added: ${venue(1).name}`, 'Sizes: removed: S added: S M',
      `More: removed: ${album(2).title} added: quay.jpg, in a new tab`, `Next: removed: ${album(2).title} added: Something that is no longer there`,
    ])
    expect(entries).toHaveBeenCalledOnce()
  })

  it('AC-6: says when a name could not be read, without the id', async () => {
    api.editor.tree.mockRejectedValueOnce(new Error('500'))
    api.getAsset.mockRejectedValueOnce(new Error('500'))
    await open(side(card('c1', { next: pageId(2), image: 'quay' })))
    expect(w.get('.cw__card').text().match(/A name that could not be read/g)).toHaveLength(2)
    expect(w.text()).not.toMatch(new RegExp(`${pageId(2)}|quay`))
  })

  it('AC-5: says what happened to formatting and to links in rich text', async () => {
    const words = richText(text(0), 'b')
    const bold = [{ ...words[0]!, style: 'h2', children: [{ ...words[0]!.children[0]!, marks: ['strong', 'l'] }], markDefs: [{ _type: 'link', _key: 'l', kind: 'page', target: pageId(2) }] }]
    api.getDocument.mockResolvedValue(side(card('c1', { text: words })))
    await open(side(card('c1', { text: bold })))
    expect(rows()).toEqual([`Text: ${text(0)} (now bold, links to ${album(2).title}) Was Paragraph, is now Heading 2`.replace(') Was', ')Was')])
  })

  it('AC-11: shows what is no longer in the model by the name it was stored with, and offers no way to a field that is gone', async () => {
    const page = (said: string): Side => ({ ...side(), body: { body: [], old_list: [{ _type: 'old_quote', _key: 'q', said }] } })
    api.getDocument.mockResolvedValue(page(text(0)))
    await open(page(text(1)))
    expect(cards()[0]!.get('h2').text()).toContain('old_quote')
    expect(w.get('dt').text()).toBe('said')
    expect(button('Show on the page')).toBeUndefined()
  })

  it('AC-8: offers Show on the page for a component that is there, not for one removed or for the page', async () => {
    api.getDocument.mockResolvedValue(side(card('c1'), card('c2')))
    await open({ ...side(card('c1', { title: tour(0).name })), title: album(1).title })
    expect(cards().map((c) => c.findAll('button').length)).toEqual([0, 1, 0])
    await button('Show on the page')!.trigger('click')
    expect(w.emitted('show')).toEqual([[expect.objectContaining({ key: 'c1' })]])
  })

  it('AC-2: follows what is typed, a moment later', async () => {
    await open(side(card('c1')))
    expect(count()).toBe('No changes')
    vi.useFakeTimers()
    await w.setProps({ now: side(card('c1', { title: tour(0).name })) })
    await vi.advanceTimersByTimeAsync(249)
    expect(count()).toBe('No changes')
    await vi.advanceTimersByTimeAsync(1)
    expect(count()).toBe('1 change')
  })
})

describe('US-R168 AC-9: compared with', () => {
  it('has the published page and the versions, without the one that is saved now', async () => {
    await open(side(card('c1')))
    expect([...select().element.options].map((o) => o.text).filter((o) => o !== 'Compared with')).toEqual([expect.stringMatching(/^Published, 26 Dec 2026/), expect.stringMatching(/^Version 11, edited 26 Dec 2026/), expect.stringMatching(/^Version 10, edited/)])
    expect(select().element.value).toBe('published')
    await select().setValue('11')
    expect(w.emitted('update:version')).toEqual([[11]])
  })

  it('compares with a version, also one too old for the list, and says when its address is not known', async () => {
    const { slug: _, ...old } = side(card('c1', { title: tour(1).name }))
    api.editor.version.mockResolvedValue(old)
    await open(side(card('c1')), { version: 3 })
    expect(api.editor.version).toHaveBeenCalledExactlyOnceWith('d1', 3)
    expect(api.getDocument).not.toHaveBeenCalled()
    expect(select().element.value).toBe('3')
    expect(count()).toBe('1 change')
    expect(w.text()).toContain('The address this version had is not known.')
  })

  it('reads the published page again when it was published again', async () => {
    await open(side(card('c1')))
    await w.setProps({ doc: doc({ publishedAt: '2026-12-27T13:02:00Z', status: 'published' }) })
    await flushPromises()
    expect(api.getDocument).toHaveBeenCalledTimes(2)
  })

  it('shows the last one asked for when an earlier answer comes later', async () => {
    let late!: (s: Side) => void
    api.editor.version.mockImplementation((_, v) => (v === 11 ? new Promise((done) => (late = done)) : Promise.resolve(side(card('c1')))))
    await open(side(card('c1')), { version: 11 })
    await w.setProps({ version: 10 })
    await flushPromises()
    late(side())
    await flushPromises()
    expect(count()).toBe('No changes')
  })
})

describe('US-R168 AC-10: when there is nothing to list', () => {
  it('says that a page has never been published', async () => {
    await open(side(card('c1')), { doc: doc({ status: 'draft', publishedAt: undefined }) })
    expect(w.text()).toContain('This page has never been published')
    expect(select().element.selectedOptions[0]!.text).toBe('Not published yet')
    expect(api.getDocument).not.toHaveBeenCalled()
    expect(count()).toBe('')
  })

  it('does not say never of a page that was unpublished', async () => {
    await open(side(card('c1')), { doc: doc({ status: 'draft' }) })
    expect(w.text()).toContain('This page is not published now')
    expect(w.text()).not.toContain('never')
  })

  it('says that nothing changed, since it was published or since a version', async () => {
    await open(side(card('c1')))
    expect(count()).toBe('No changes')
    expect(w.text()).toContain('The page is as it was when it was published.')
    api.editor.version.mockResolvedValue(side(card('c1')))
    await w.setProps({ version: 10 })
    await flushPromises()
    expect(w.text()).toContain('The page is as it was in version 10.')
  })

  it('says when a version cannot be loaded, and tries again', async () => {
    api.editor.version.mockRejectedValueOnce(notFound).mockResolvedValue(side(card('c1')))
    await open(side(card('c1')), { version: 10 })
    expect(w.get('[role="alert"]').text()).toContain('Version 10 could not be loaded.')
    expect(cards()).toHaveLength(0)
    await button('Try again')!.trigger('click')
    await flushPromises()
    expect(w.find('[role="alert"]').exists()).toBe(false)
    expect(count()).toBe('No changes')
  })
})

it('US-R137 AC-7: History says when there is none yet', async () => {
  const HistoryPanel = (await import('./HistoryPanel.vue')).default
  api.editor.history.mockResolvedValue([])
  w = mount(HistoryPanel, { props: { documentId: 'd1', version: 1, status: 'draft', members: [], canEdit: true }, global: { plugins: [plugins] } })
  expect(w.text()).not.toContain('No history yet')
  await flushPromises()
  expect(w.text()).toBe('No history yet')
})

describe('US-R168 AC-9: Compare in History', async () => {
  const HistoryPanel = (await import('./HistoryPanel.vue')).default
  async function history(props: { canEdit: boolean; comparable?: boolean; compared?: number }) {
    w = mount(HistoryPanel, { props: { documentId: 'd1', version: 12, status: 'draft', members: people().slice(0, 1).map((p) => ({ id: 'u', name: p.name })), ...props }, global: { plugins: [plugins] } })
    await flushPromises()
    return w.findAll('.hp__row').map((r) => r.findAll('button').map((b) => b.text()))
  }
  it('is on every version but the newest, for a Viewer too', async () => {
    expect(await history({ canEdit: false, comparable: true })).toEqual([[], ['Compare'], ['Compare']])
    expect(await history({ canEdit: true, comparable: true })).toEqual([[], ['Compare', 'Restore'], ['Compare', 'Restore']])
    await w.findAll('button')[0]!.trigger('click')
    expect(w.emitted('compare')).toEqual([[11]])
  })
  it('is not in the history of a global, and the version compared with is marked', async () => {
    expect(await history({ canEdit: false })).toEqual([[], [], []])
    await history({ canEdit: false, comparable: true, compared: 10 })
    expect(w.findAll('.hp__row').map((r) => r.attributes('aria-current'))).toEqual([undefined, undefined, 'true'])
  })
})
