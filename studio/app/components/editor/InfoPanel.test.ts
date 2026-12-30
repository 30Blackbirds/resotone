// Info on a document (US-R123): what it shows, what can be changed, and a
// refused slug said where it is typed.
import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { pageDocument, TITLE } from '~/test/componentPage'
import { plugins, resetNuxt, stubNuxt } from '~/test/nuxt'
import { tag } from '../../../test/fake'
import type { Tag } from '~/composables/useTags'
import type { EditorDocument } from '~/utils/editor/types'

stubNuxt()
const projectTag = (i: number): Tag => ({ id: `t${i}`, name: `tag-${i}`, label: tag(i), documents: 0, files: 0, createdAt: '', updatedAt: '' })
let projectTags: Tag[] = []
const editor = { folders: vi.fn(), saveDraft: vi.fn() }
vi.stubGlobal('useWorkspace', () => ({ project: ref({ id: 'p1' }) }))
vi.stubGlobal('useResonans', () => ({ editor }))
vi.stubGlobal('useShell', () => ({ overlay: ref(null) }))
vi.mock('~/composables/useTags', async (real) => ({ ...(await real<object>()), useTags: () => ({ tags: async () => projectTags }) }))
const InfoPanel = (await import('./InfoPanel.vue')).default
const EditorStatusLamp = (await import('./StatusLamp.vue')).default
const ShellStatusLamp = (await import('../shell/StatusLamp.vue')).default

function open(props: Record<string, unknown> = {}, doc: Partial<EditorDocument> = {}) {
  return mount(InfoPanel, {
    props: { doc: { ...pageDocument(), ...doc }, title: TITLE, slug: 'home', canEdit: true, canPublish: true, slugLocked: false, ...props },
    global: { plugins: [plugins], components: { EditorStatusLamp, ShellStatusLamp } },
  })
}
const slug = (w: ReturnType<typeof open>) => w.get<HTMLInputElement>('[data-meta="slug"] input')
const row = (w: ReturnType<typeof open>, name: string) => w.findAll('dt').find((x) => x.text() === name)!.element.nextElementSibling!.textContent!.trim()
beforeEach(() => {
  resetNuxt()
  projectTags = []
  editor.folders.mockReset().mockResolvedValue([])
  editor.saveDraft.mockReset()
})

it('shows the slug, the type, the status and the id (AC-1)', () => {
  const w = open({}, { status: 'changed' })
  expect(slug(w).element.value).toBe('home')
  expect(row(w, 'Type')).toBe('page')
  expect(w.get('.ip__type').attributes('to')).toBe('/page')
  expect(row(w, 'Status')).toContain('Changed')
  expect(row(w, 'ID')).toContain('d1')
  // Publish later is in the publish menu (AC-7).
  expect(w.text()).not.toMatch(/publish/i)
})

it.each([['draft', 'Draft'], ['published', 'Published'], ['changed', 'Changed']] as const)('says "%s" next to the lamp, also to a Viewer (US-R136 AC-2, AC-7)', (status, word) => {
  expect(row(open({ canEdit: false, canPublish: false }, { status }), 'Status')).toContain(word)
})

it('changes the slug (AC-2), which a Viewer cannot, and nobody for a page of its own kind', async () => {
  const w = open()
  await slug(w).setValue('tour')
  expect(w.emitted('update:slug')).toEqual([['tour']])
  expect(slug(open({ canEdit: false })).element.disabled).toBe(true)
  expect(slug(open({ slugLocked: true })).element.disabled).toBe(true)
})

it('says why a slug was refused, under it and to a screen reader (AC-3, AC-4)', () => {
  const why = 'That slug is used by About'
  const w = open({ slugError: why })
  expect(w.text()).toContain(why)
  const input = slug(w)
  expect(input.attributes('aria-invalid')).toBe('true')
  const told = input.attributes('aria-describedby')!.split(' ').map((id) => w.find(`#${id}`).text())
  expect(told.join(' ')).toContain(why)
})

it('copies the id, and says so (AC-9)', async () => {
  const writeText = vi.fn(async () => {})
  vi.stubGlobal('navigator', { ...navigator, clipboard: { writeText } })
  const w = open()
  await w.findAll('button').find((b) => b.text() === 'Copy')!.trigger('click')
  await flushPromises()
  expect(writeText).toHaveBeenCalledWith('d1')
  expect(w.text()).toContain('Copied')
})

describe('the folder (AC-5, AC-8, AC-10)', () => {
  const folder = { id: 'f1', parentId: null, name: tag(0), path: 'releases', pages: 1, published: 1 }
  const select = (w: ReturnType<typeof open>) => w.get<HTMLSelectElement>('[data-meta="folder"] select')
  beforeEach(() => editor.folders.mockResolvedValue([folder]))

  it('AC-5: shows the folder of the address, and only the last part can be typed', async () => {
    const w = open({}, { slug: 'releases/home', folderId: 'f1' })
    await flushPromises()
    expect(select(w).element.selectedOptions[0]!.text).toBe(tag(0))
    expect(slug(w).element.value).toBe('home')
    expect(w.text()).toContain('In the folder releases/')
    expect(w.text()).toContain('releases/')
  })

  it('AC-8: moves the page at once, and says why it did not', async () => {
    editor.saveDraft.mockRejectedValueOnce({ statusCode: 409, data: { code: 'slug_taken', error: `That slug is used by ${TITLE}`, title: TITLE } })
    const w = open()
    await flushPromises()
    await select(w).setValue('f1')
    await flushPromises()
    expect(editor.saveDraft).toHaveBeenCalledWith('d1', { folderId: 'f1', baseVersion: undefined })
    expect(w.text()).toContain(TITLE)
  })

  it('AC-10: says which address visitors use until it is published', () => {
    expect(open({}, { slug: 'releases/home', liveSlug: 'home', folderId: 'f1' }).text()).toContain('Visitors use home until you publish')
  })

  it('a Viewer changes nothing, and the one page of its type has no folder', () => {
    expect(select(open({ canEdit: false })).element.disabled).toBe(true)
    expect(open({ slugLocked: true }).findAll('select')).toHaveLength(0)
  })
})

describe('tags (US-R127)', () => {
  const tags = (w: ReturnType<typeof open>) => w.find('[role="group"][aria-label="Tags"]')
  async function openWith(props: Record<string, unknown>, doc: Partial<EditorDocument>) {
    const w = open(props, doc)
    await flushPromises()
    return w
  }

  it('AC-2: adds one of the project\'s tags, and takes one off', async () => {
    projectTags = [projectTag(0), projectTag(1)]
    const w = await openWith({}, { status: 'draft', tags: ['tag-0'] })
    expect(tags(w).get('ul').text()).toContain(tag(0))
    // One that is on the page is not offered again.
    const offered = tags(w).findAll('option').map((o) => o.text())
    expect(offered).toContain(tag(1))
    expect(offered).not.toContain(tag(0))
    await tags(w).get('select').setValue('tag-1')
    await tags(w).get(`button[aria-label="Remove the tag ${tag(0)}"]`).trigger('click')
    expect(w.emitted('tags')).toEqual([[['tag-0', 'tag-1']], [[]]])
  })

  it('AC-6: shows nothing when there are no tags to show or add', async () => {
    expect(tags(await openWith({}, { tags: [] })).exists()).toBe(false)
    projectTags = [projectTag(0)]
    expect(tags(await openWith({ canEdit: false }, { tags: [] })).exists()).toBe(false)
  })

  it.each([
    ['AC-7: a Viewer', { canEdit: false, canPublish: false }],
    ['an Editor on a published page', { canEdit: true, canPublish: false }],
  ])('%s reads the tags and changes nothing', async (_, props) => {
    projectTags = [projectTag(0), projectTag(1)]
    const w = await openWith(props, { status: 'published', tags: ['tag-0'] })
    expect(tags(w).text()).toContain(tag(0))
    expect(tags(w).findAll('button, select')).toHaveLength(0)
  })
})
