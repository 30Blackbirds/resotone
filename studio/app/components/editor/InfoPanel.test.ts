// Info on a document (US-R123): what it shows, what can be changed, and a
// refused slug said where it is typed.
import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, expect, it, vi } from 'vitest'
import { pageDocument, TITLE } from '~/test/componentPage'
import { plugins, resetNuxt, stubNuxt } from '~/test/nuxt'
import type { EditorDocument } from '~/utils/editor/types'

stubNuxt()
const InfoPanel = (await import('./InfoPanel.vue')).default
const EditorStatusLamp = (await import('./StatusLamp.vue')).default
const ShellStatusLamp = (await import('../shell/StatusLamp.vue')).default

function open(props: Record<string, unknown> = {}, doc: Partial<EditorDocument> = {}) {
  return mount(InfoPanel, {
    props: { doc: { ...pageDocument(), ...doc }, title: TITLE, slug: 'home', canEdit: true, slugLocked: false, ...props },
    global: { plugins: [plugins], components: { EditorStatusLamp, ShellStatusLamp } },
  })
}
const slug = (w: ReturnType<typeof open>) => w.get<HTMLInputElement>('[data-meta="slug"] input, input[data-meta="slug"]')
const row = (w: ReturnType<typeof open>, name: string) => w.findAll('dt').find((x) => x.text() === name)!.element.nextElementSibling!.textContent!.trim()
beforeEach(resetNuxt)

it('shows the slug, the type, the status and the id (AC-1)', () => {
  const w = open({}, { status: 'changed' })
  expect(slug(w).element.value).toBe('home')
  expect(row(w, 'Type')).toBe('page')
  expect(row(w, 'Status')).toContain('Changed')
  expect(row(w, 'ID')).toContain('d1')
  // Tags and a folder are not there yet (AC-8), nor Publish later (AC-7).
  expect(w.text()).not.toMatch(/tag|folder|publish/i)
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
