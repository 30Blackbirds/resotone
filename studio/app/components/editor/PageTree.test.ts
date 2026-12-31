// The page tree with its folders (US-R110, US-R111, US-R127).
import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import type { Tag } from '~/composables/useTags'
import type { PageFolder, TreeItem } from '~/utils/editor/types'
import { album, band, tag } from '../../../test/fake'
import { navigateTo, plugins, resetNuxt, route, stubNuxt, stubShell, track } from '~/test/nuxt'

stubNuxt()
const role = ref('editor')
const project = ref({ id: 'p1' })
const tree = vi.fn(async (_f: object): Promise<TreeItem[]> => [])
const folders = vi.fn(async (): Promise<PageFolder[]> => [])
let tags: Tag[] = []
vi.stubGlobal('useWorkspace', () => ({ role, project, projectOpen: ref(true) }))
vi.stubGlobal('useResonans', () => ({ editor: { tree, folders } }))
vi.mock('~/composables/useTags', async (real) => ({ ...(await real<object>()), useTags: () => ({ tags: async () => tags }) }))
const { useShell } = await stubShell()
const { useNewPageFolder, usePagesChanged } = await import('~/composables/usePageActions')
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
  localStorage.clear()
  tree.mockReset().mockResolvedValue([])
  folders.mockReset().mockResolvedValue([])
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

it('US-R136 AC-5, US-R139 AC-4: the lamp of a row says Scheduled, or that the planned publish failed', async () => {
  const scheduledAt = '2027-01-15T08:00:00Z'
  tree.mockResolvedValue([item(0, { scheduledAt }), item(1, { status: 'changed', scheduledAt, scheduleFailed: true })])
  expect((await make()).findAll('.pt__item .rz-lamp').map((x) => x.text())).toEqual(['Scheduled', 'Schedule failed'])
})

it('US-R110 AC-2: narrows by what is typed and by one type, and offers all types', async () => {
  const w = await make()
  expect(w.get('select').findAll('option').map((o) => o.text())).toEqual(['All types', 'Page', 'Release'])
  tree.mockResolvedValue([item(1)])
  await w.get('input[type="search"]').setValue(album(1).title)
  await vi.waitFor(() => expect(tree).toHaveBeenLastCalledWith(expect.objectContaining({ q: album(1).title, type: '' })))
  await flushPromises()
  expect(titles(w)).toEqual([album(1).title])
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
  expect(tree).toHaveBeenLastCalledWith({ q: '', type: '', tags: [], problems: true })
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

describe('the filters (US-R127 AC-3, US-R262)', () => {
  const projectTag = (i: number): Tag => ({ id: `t${i}`, name: `tag-${i}`, label: tag(i), documents: 1, files: 0, createdAt: '', updatedAt: '' })
  const add = async (w: Tree, i: number) => {
    await w.get<HTMLSelectElement>('select[aria-label="Add a tag"]').setValue(`tag-${i}`)
    await flushPromises()
  }
  const count = (w: Tree) => w.get('.pt__count [role=status]').text()
  const asked = (more: object = {}) => ({ q: '', type: '', tags: [], problems: true, ...more })
  const group = (w: Tree) => w.find('[role=group][aria-label="With all of these tags"]')

  it('US-R262 AC-1, AC-2: a page has all of the tags that are chosen, and each can be taken away', async () => {
    expect(group(await make()).exists()).toBe(false)
    tags = [projectTag(0), projectTag(1)]
    const w = await make()
    expect(count(w)).toBe('')
    tree.mockResolvedValue([item(0), item(1)])
    await add(w, 0)
    expect(tree).toHaveBeenLastCalledWith(asked({ tags: ['tag-0'] }))
    expect(count(w)).toBe('2 pages')
    tree.mockResolvedValue([item(0)])
    await add(w, 1)
    expect(tree).toHaveBeenLastCalledWith(asked({ tags: ['tag-0', 'tag-1'] }))
    expect(count(w)).toBe('1 page')
    expect(track).toHaveBeenLastCalledWith('editor.tree_filtered', { by: 'tags' })
    // Nothing more to choose.
    expect(w.find('select[aria-label="Add a tag"]').exists()).toBe(false)
    await press(w, `Remove the tag ${tag(0)}`)
    expect(tree).toHaveBeenLastCalledWith(asked({ tags: ['tag-1'] }))
  })

  it('US-R262 AC-3: says when no page has the tag, or all of them', async () => {
    tags = [projectTag(0), projectTag(1)]
    const w = await make()
    await add(w, 0)
    expect(w.get('.pt__empty').text()).toBe('No pages with this tag')
    await add(w, 1)
    expect(w.get('.pt__empty').text()).toBe('No page has all of these tags. Take one away to see more.')
    expect(count(w)).toBe('0 pages')
  })

  it('US-R262 AC-4: one press clears every filter, and is there only while one is on', async () => {
    tags = [projectTag(0)]
    const w = await make()
    expect(button(w, 'Clear the filters')).toBeUndefined()
    await add(w, 0)
    await w.get<HTMLSelectElement>('select[aria-label="Type"]').setValue('release')
    await w.get<HTMLSelectElement>('select[aria-label="Review"]').setValue('waiting')
    await press(w, 'Clear the filters')
    expect(tree).toHaveBeenLastCalledWith(asked())
    expect(w.get<HTMLSelectElement>('select[aria-label="Review"]').element.value).toBe('')
    expect(button(w, 'Clear the filters')).toBeUndefined()
  })

  it('US-R262 AC-4: remembers the filter in the browser for each project, but not what was searched for', async () => {
    tags = [projectTag(0)]
    const w = await make()
    await add(w, 0)
    await w.get<HTMLSelectElement>('select[aria-label="Type"]').setValue('release')
    w.unmount()
    resetNuxt()
    const next = await make()
    expect(tree).toHaveBeenLastCalledWith(asked({ type: 'release', tags: ['tag-0'] }))
    expect(button(next, 'Clear the filters')).toBeDefined()
    next.unmount()
    project.value = { id: 'p2' }
    await make()
    expect(tree).toHaveBeenLastCalledWith(asked())
    expect(JSON.parse(localStorage.getItem('resotone.pageFilter.p1')!)).toEqual({ type: 'release', tags: ['tag-0'], show: '' })
  })

  it('US-R262 AC-4: a Reviewer who turned the review filter off finds it off', async () => {
    role.value = 'reviewer'
    const w = await make({ canEdit: false })
    await w.get<HTMLSelectElement>('select[aria-label="Review"]').setValue('')
    await flushPromises()
    w.unmount()
    resetNuxt()
    expect((await make({ canEdit: false })).get<HTMLSelectElement>('select[aria-label="Review"]').element.value).toBe('')
  })

  it('US-R127 AC-5: lets go of a tag that was deleted', async () => {
    tags = [projectTag(0), projectTag(1)]
    const w = await make()
    await add(w, 0)
    await add(w, 1)
    tags = [projectTag(1)]
    await useShell().openSection('tags')
    await useShell().closeOverlay()
    await flushPromises()
    expect(tree).toHaveBeenLastCalledWith(asked({ tags: ['tag-1'] }))
  })
})

describe('the pages that wait for a review (US-R167)', () => {
  const pages = [
    item(0, { review: 'in_review', sentAt: '2026-12-02T10:00:00Z' }),
    item(1, { review: 'approved' }),
    item(2, { review: 'in_review', sentAt: '2026-12-01T10:00:00Z' }),
    item(3),
  ]
  const review = (w: Tree) => w.get<HTMLSelectElement>('select[aria-label="Review"]')

  it('AC-1: says where each page is in its review, in words', async () => {
    tree.mockResolvedValue(pages)
    const rows = (await make()).findAll('.pt__item .pt__row').map((r) => r.text())
    expect(rows.filter((x) => x.includes('In review'))).toHaveLength(2)
    expect(rows.filter((x) => x.includes('Approved'))).toHaveLength(1)
    expect(rows.find((x) => x.startsWith(item(3).title))).not.toMatch(/In review|Approved|Sent back/)
  })

  it('AC-2: shows only those that wait, the oldest first, and how many', async () => {
    tree.mockResolvedValue(pages)
    const w = await make()
    expect(titles(w)).toHaveLength(4)
    expect(review(w).text()).toContain('Waiting for review (2)')
    await review(w).setValue('waiting')
    expect(titles(w)).toEqual([item(2).title, item(0).title])
    expect(w.text()).toContain('The oldest is first.')
    expect(track).toHaveBeenCalledWith('editor.tree_filtered', { by: 'review' })
    await review(w).setValue('')
    expect(titles(w)).toHaveLength(4)
  })

  it('AC-3: is on from the start for a Reviewer only', async () => {
    role.value = 'reviewer'
    tree.mockResolvedValue(pages)
    const w = await make({ canEdit: false })
    expect(review(w).element.value).toBe('waiting')
    expect(titles(w)).toEqual([item(2).title, item(0).title])
  })

  it('AC-4: says when nothing waits, and shows all pages again', async () => {
    role.value = 'reviewer'
    tree.mockResolvedValue([item(3)])
    const w = await make({ canEdit: false })
    expect(w.text()).toContain('No pages are waiting for review')
    await press(w, 'Clear the filters')
    expect(titles(w)).toEqual([item(3).title])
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

describe('folders (US-R110 AC-3, AC-12)', () => {
  const folder = (i: number, name: string, more: Partial<PageFolder> = {}): PageFolder => ({ id: `f${i}`, parentId: null, name, path: `f${i}`, pages: 0, published: 0, ...more })
  const [first, second] = [band(0).name, band(1).name].sort((a, b) => a.localeCompare(b))
  const inner = `${first} live`
  const row = (w: Tree, name: string) => w.findAll('.pt__folder .pt__row').find((b) => b.get('.pt__title').text() === name)!
  const toggle = async (w: Tree, name: string) => {
    await row(w, name).trigger('click')
    await flushPromises()
  }
  beforeEach(() => {
    folders.mockResolvedValue([folder(1, second!), folder(0, first!), folder(2, inner, { parentId: 'f0', path: 'f0/f2' })])
    tree.mockResolvedValue([item(0), item(1, { folderId: 'f0' }), item(2, { folderId: 'f2' })])
  })

  it('AC-3, US-R126 AC-6: shows folders first, by name, and opens and closes them, one level in the next', async () => {
    const w = await make()
    expect(titles(w)).toEqual([first, second, item(0).title])
    expect(row(w, first!).attributes('aria-expanded')).toBe('false')
    await toggle(w, first!)
    expect(row(w, first!).attributes('aria-expanded')).toBe('true')
    expect(titles(w)).toEqual([first, inner, item(1).title, second, item(0).title])
    // A list in the list: a screen reader says how deep it is.
    expect(row(w, inner).element.closest('ul')!.parentElement!.closest('ul')).not.toBeNull()
    await toggle(w, first!)
    expect(titles(w)).toEqual([first, second, item(0).title])
  })

  it('AC-3: says when a folder holds nothing', async () => {
    const w = await make()
    expect(w.text()).not.toContain('No pages in this folder')
    await toggle(w, second!)
    expect(w.text()).toContain('No pages in this folder')
  })

  it('AC-3: opens to the page that is open, and remembers what is open for the next page', async () => {
    const w = await make({ currentId: 'd2' })
    expect(titles(w)).toContain(item(2).title)
    await toggle(w, second!)
    w.unmount()
    const next = await make({ currentId: 'd0' })
    expect(titles(next)).toContain(item(2).title)
    expect(next.text()).toContain('No pages in this folder')
  })

  it('AC-3, US-R111 AC-8: a folder that was closed stays closed when the list is read again', async () => {
    const w = await make({ currentId: 'd2' })
    const { chosen } = useNewPageFolder()
    chosen.value = 'f2'
    await flushPromises()
    await toggle(w, first!)
    const again = async () => {
      folders.mockResolvedValue([...(await folders())])
      usePagesChanged().value++
      await flushPromises()
    }
    await again()
    expect(row(w, first!).attributes('aria-expanded')).toBe('false')
    // Moved to another folder, it is shown there.
    tree.mockResolvedValue([item(0), item(2, { folderId: 'f1' })])
    await again()
    expect(row(w, second!).attributes('aria-expanded')).toBe('true')
    expect(row(w, first!).attributes('aria-expanded')).toBe('false')
  })

  it('AC-3: what is closed in a search stays closed until the next one', async () => {
    const w = await make()
    tree.mockResolvedValue([item(2, { folderId: 'f2' })])
    await w.get('select').setValue('page')
    await flushPromises()
    await toggle(w, first!)
    usePagesChanged().value++
    await flushPromises()
    expect(titles(w)).toEqual([first])
    await w.get('select').setValue('release')
    await flushPromises()
    expect(titles(w)).toContain(inner)
  })

  it('AC-3: a search opens the folders that hold a match and leaves out the others', async () => {
    const w = await make()
    tree.mockResolvedValue([item(2, { folderId: 'f2' })])
    await w.get('select').setValue('page')
    await flushPromises()
    expect(titles(w)).toEqual([first, inner, item(2).title])
    await toggle(w, first!)
    expect(titles(w)).toEqual([first])
    tree.mockResolvedValue([item(0), item(1, { folderId: 'f0' })])
    await w.get('select').setValue('')
    await flushPromises()
    // Closed again, as it was before the search.
    expect(titles(w)).toEqual([first, second, item(0).title])
  })

  it('US-R111 AC-8: the folder that was opened last is where a new page goes', async () => {
    const w = await make()
    const { target } = useNewPageFolder()
    await toggle(w, first!)
    expect(target.value).toBe('f0')
    expect(row(w, first!).attributes('aria-current')).toBe('true')
    await toggle(w, first!)
    expect(target.value).toBeNull()
  })

  it('AC-12: the head and a folder have what makes folders, not for a Viewer', async () => {
    const w = await make()
    expect(button(w, 'New folder')).toBeDefined()
    expect(button(w, `Actions for the folder ${first}`)).toBeDefined()
    const viewer = await make({ canEdit: false })
    expect(titles(viewer)).toContain(first)
    expect(button(viewer, 'New folder')).toBeUndefined()
    expect(button(viewer, `Actions for the folder ${first}`)).toBeUndefined()
  })
})

describe('the pages that wait in Activity (US-R344 AC-3)', () => {
  const review = (w: Tree) => w.get<HTMLSelectElement>('select[aria-label="Review"]')

  it('are the only ones when the address asks for them, and the address is the page\'s own again', async () => {
    localStorage.setItem('resotone.pageFilter.p1', JSON.stringify({ type: 'release', tags: [], show: '' }))
    useState('editor-side', () => '').value = ''
    route.query = { view: 'form', pages: 'changed' }
    tree.mockResolvedValue([item(0, { status: 'changed' }), item(1, { status: 'changed' })])
    const w = await make({ currentId: 'd0' })
    expect(tree).toHaveBeenLastCalledWith(expect.objectContaining({ status: 'changed', type: '', tags: [] }))
    expect(review(w).element.value).toBe('changed')
    expect(w.get('.pt__count').text()).toContain('2 pages')
    expect(useState('editor-side', () => '').value).toBe('pages')
    expect(route.query.pages).toBeUndefined()
    expect(route.query.view).toBe('form')
    // Again, on a page that is open already.
    route.query = { pages: 'scheduled' }
    await flushPromises()
    expect(tree).toHaveBeenLastCalledWith(expect.objectContaining({ status: 'scheduled' }))
    await press(w, 'Clear the filters')
    expect(tree).toHaveBeenLastCalledWith(expect.objectContaining({ status: undefined }))
  })

  it('can be chosen in the tree, which says when there are none', async () => {
    const w = await make()
    await review(w).setValue('changed')
    await flushPromises()
    expect(w.text()).toContain('No pages have unpublished changes')
    expect(track).toHaveBeenCalledWith('editor.tree_filtered', { by: 'changed' })
    await review(w).setValue('scheduled')
    await flushPromises()
    expect(w.text()).toContain('No pages are scheduled')
  })
})
