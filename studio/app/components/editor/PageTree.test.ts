// The page tree (US-R110, US-R127).
import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import type { Tag } from '~/composables/useTags'
import type { TreeItem } from '~/utils/editor/types'
import { album, tag } from '../../../test/fake'
import { navigateTo, plugins, resetNuxt, stubNuxt, stubShell, track } from '~/test/nuxt'

stubNuxt()
const role = ref('editor')
const project = ref({ id: 'p1' })
const tree = vi.fn(async (_f: object): Promise<TreeItem[]> => [])
let tags: Tag[] = []
vi.stubGlobal('useWorkspace', () => ({ role, project, projectOpen: ref(true) }))
vi.stubGlobal('useResonans', () => ({ editor: { tree } }))
vi.mock('~/composables/useTags', async (real) => ({ ...(await real<object>()), useTags: () => ({ tags: async () => tags }) }))
const { useShell } = await stubShell()
const { usePagesChanged } = await import('~/composables/usePageActions')
const PageTree = (await import('./PageTree.vue')).default
const EditorStatusLamp = (await import('./StatusLamp.vue')).default
const ShellStatusLamp = (await import('../shell/StatusLamp.vue')).default

const item = (i: number, more: Partial<TreeItem> = {}): TreeItem => ({ id: `d${i}`, type: 'page', title: album(i).title, slug: `d${i}`, status: 'published', updatedAt: '', ...more })
const make = async (props: Record<string, unknown> = {}) => {
  const w = mount(PageTree, { props: { types: ['page', 'release'], canEdit: true, ...props }, global: { plugins: [plugins], components: { EditorStatusLamp, ShellStatusLamp } } })
  await flushPromises()
  return w
}
type Tree = Awaited<ReturnType<typeof make>>
const button = (w: Tree, name: string) => w.findAll('button').find((b) => (b.attributes('aria-label') ?? b.text()) === name)
const titles = (w: Tree) => w.findAll('.pt__title').map((x) => x.text())
const press = async (w: Tree, name: string) => {
  await button(w, name)!.trigger('click')
  await flushPromises()
}

beforeEach(() => {
  resetNuxt()
  tree.mockReset().mockResolvedValue([])
  role.value = 'editor'
  project.value = { id: 'p1' }
  tags = []
})

it('US-R110 AC-1: shows each document with an icon for its type and its lamp', async () => {
  tree.mockResolvedValue([item(0), item(1, { type: 'release', status: 'changed' })])
  const w = await make({ currentId: 'd0' })
  const rows = w.findAll('.pt__item .pt__row')
  expect(rows.map((r) => r.text())).toEqual([expect.stringMatching(/Published.*Page$/), expect.stringMatching(/Changed.*Release$/)])
  const icon = (i: number) => rows[i]!.find('svg').html()
  expect(icon(0)).not.toBe(icon(1))
  expect(rows[0]!.attributes('aria-current')).toBe('page')
  await rows[1]!.trigger('click')
  expect(w.emitted('open')).toEqual([[item(1, { type: 'release', status: 'changed' })]])
})

it('US-R110 AC-5: explains the lamps', async () => {
  const legend = (await make()).get('.pt__legend').text()
  for (const word of ['Published', 'Draft', 'Changed since published']) expect(legend).toContain(word)
})

it('US-R110 AC-7: says when nothing matches, and clears the filters', async () => {
  const w = await make()
  await w.get('select').setValue('release')
  await flushPromises()
  expect(tree).toHaveBeenLastCalledWith(expect.objectContaining({ type: 'release' }))
  expect(w.text()).toContain('No pages match')
  expect(button(w, 'New document')!.element.closest('.pt__empty')).toBeNull()
  expect(track).toHaveBeenCalledWith('editor.tree_filtered', { by: 'type' })
  tree.mockResolvedValue([item(0)])
  await press(w, 'Clear the filters')
  expect(tree).toHaveBeenLastCalledWith({ q: '', type: '', tag: '', problems: true })
  expect(titles(w)).toEqual([item(0).title])
})

it('US-R110 AC-8, US-R111 AC-2: opens New document from + and from the empty tree', async () => {
  const w = await make()
  expect(w.text()).toContain('No pages yet')
  for (const b of w.findAll('button').filter((x) => (x.attributes('aria-label') ?? x.text()) === 'New document')) {
    useShell().dialog.value = null
    await b.trigger('click')
    expect(useShell().dialog.value).toBe('new-document')
  }
  expect(w.findAll('.pt__empty button')).toHaveLength(1)
  expect(navigateTo).not.toHaveBeenCalled()
})

it('US-R110 AC-10, US-R111 AC-11: a Viewer has no +, no Bin and no menu', async () => {
  role.value = 'viewer'
  tree.mockResolvedValue([item(0)])
  const w = await make({ canEdit: false })
  expect(titles(w)).toHaveLength(1)
  expect(button(w, 'New document')).toBeUndefined()
  expect(button(w, 'Bin')).toBeUndefined()
  expect(w.find('[aria-haspopup="menu"]').exists()).toBe(false)
  tree.mockResolvedValue([])
  usePagesChanged().value++
  await flushPromises()
  expect(w.find('.pt__empty').text()).toBe('No pages yet')
})

it('US-R125: opens the Bin from the bottom of the tree', async () => {
  await press(await make(), 'Bin')
  expect(useShell().dialog.value).toBe('bin')
})

it('says when the pages could not be loaded, and tries again', async () => {
  tree.mockRejectedValueOnce(new Error('down')).mockResolvedValue([item(0)])
  const w = await make()
  expect(w.get('[role="alert"]').text()).toContain('Could not load pages')
  await press(w, 'Retry')
  expect(w.find('[role="alert"]').exists()).toBe(false)
  expect(titles(w)).toHaveLength(1)
})

it('shows rows in outline while it loads, and never again over a list', async () => {
  let done!: (items: TreeItem[]) => void
  tree.mockReturnValueOnce(new Promise((r) => (done = r)))
  const w = await make()
  expect(w.get('[aria-busy="true"]').findAll('.gt-skeleton').length).toBeGreaterThan(0)
  done([item(0)])
  await flushPromises()
  tree.mockReturnValueOnce(new Promise(() => {}))
  usePagesChanged().value++
  await flushPromises()
  expect(w.find('[aria-busy="true"], .gt-skeleton').exists()).toBe(false)
  expect(titles(w)).toHaveLength(1)
})

it('keeps the search and the list for the next page, but not for another project', async () => {
  tree.mockResolvedValue([item(0)])
  const w = await make()
  await w.get('select').setValue('page')
  await flushPromises()
  w.unmount()
  tree.mockReturnValue(new Promise(() => {}))
  const next = await make()
  expect(next.get('select').element.value).toBe('page')
  expect(titles(next)).toEqual([item(0).title])
  next.unmount()
  project.value = { id: 'p2' }
  const other = await make()
  expect(other.get('select').element.value).toBe('')
  expect(titles(other)).toEqual([])
})

it('leaves out a slow answer to an older question', async () => {
  let slow!: (items: TreeItem[]) => void
  const w = await make()
  tree.mockReturnValueOnce(new Promise((r) => (slow = r))).mockResolvedValueOnce([item(1)])
  await w.get('select').setValue('page')
  await w.get('select').setValue('release')
  await flushPromises()
  slow([item(0)])
  await flushPromises()
  expect(titles(w)).toEqual([item(1).title])
})

describe('the tag filter (US-R127 AC-3)', () => {
  const projectTag: Tag = { id: 't', name: 'live', label: tag(0), documents: 1, files: 0, createdAt: '', updatedAt: '' }

  it('is there only when the project has tags, and asks the API', async () => {
    expect((await make()).findAll('select')).toHaveLength(1)
    tags = [projectTag]
    const w = await make()
    const filter = w.findAll('select')[1]!
    expect(filter.text()).toContain(tag(0))
    await filter.setValue('live')
    await flushPromises()
    expect(tree).toHaveBeenLastCalledWith({ q: '', type: '', tag: 'live', problems: true })
    expect(w.text()).toContain('No pages with this tag')
  })

  it('lets go of a tag that was deleted', async () => {
    tags = [projectTag]
    const w = await make()
    await w.findAll('select')[1]!.setValue('live')
    tags = []
    await useShell().openSection('tags')
    await useShell().closeOverlay()
    await flushPromises()
    expect(tree).toHaveBeenLastCalledWith({ q: '', type: '', tag: '', problems: true })
  })
})

it('US-R209 AC-1: flags a document that breaks its component\'s rules', async () => {
  tree.mockResolvedValueOnce([item(0), item(1, { problems: 2 })])
  const w = await make()
  expect(tree).toHaveBeenCalledWith(expect.objectContaining({ problems: true }))
  const flagged = w.findAll('.pt__flag')
  expect(flagged).toHaveLength(1)
  expect(flagged[0]!.text()).toBe('Needs fixing before it can be published')
  expect(flagged[0]!.element.parentElement!.textContent).toContain(album(1).title)
})
