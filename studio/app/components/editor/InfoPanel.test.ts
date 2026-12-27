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
const slug = (w: ReturnType<typeof open>) => w.get<HTMLInputElement>('[data-meta="slug"] input, input[data-meta="slug"]')
const row = (w: ReturnType<typeof open>, name: string) => w.findAll('dt').find((x) => x.text() === name)!.element.nextElementSibling!.textContent!.trim()
beforeEach(() => {
  resetNuxt()
  projectTags = []
})

it('shows the slug, the type, the status and the id (AC-1)', () => {
  const w = open({}, { status: 'changed' })
  expect(slug(w).element.value).toBe('home')
  expect(row(w, 'Type')).toBe('page')
  expect(row(w, 'Status')).toContain('Changed')
  expect(row(w, 'ID')).toContain('d1')
  // A folder is not there yet (AC-8), nor Publish later (AC-7).
  expect(w.text()).not.toMatch(/folder|publish/i)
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
