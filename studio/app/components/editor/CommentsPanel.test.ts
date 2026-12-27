// Comments on a component (US-R124). Mentions, replies and resolving are
// US-R128.
import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, expect, it, vi } from 'vitest'
import { plugins, resetNuxt, stubNuxt } from '~/test/nuxt'
import type { Comment } from '~/utils/editor/types'
import { person, text } from '../../../test/fake'

stubNuxt()
const comment = (id: string, over: Partial<Comment> = {}): Comment => ({
  id, documentId: 'd1', componentKey: 'k1', text: text(0), author: 'u1', authorName: person(0).name, mentions: [], createdAt: new Date().toISOString(), ...over,
})
let stored: Comment[]
const send = vi.fn(async (_id: string, input: { text: string; componentKey: string }) => comment('new', { ...input, authorName: person(1).name }))
vi.stubGlobal('useResonans', () => ({ editor: { comments: async () => stored, members: async () => [], comment: send } }))
const CommentsPanel = (await import('./CommentsPanel.vue')).default

// What the page has now: one hero.
const componentName = (key: string) => (key === 'k1' ? 'hero' : undefined)
async function open(componentKey = 'k1') {
  const w = mount(CommentsPanel, { props: { documentId: 'd1', componentKey, componentName, canResolve: () => false }, global: { plugins: [plugins] } })
  await flushPromises()
  return w
}
type Panel = Awaited<ReturnType<typeof open>>
const items = (w: Panel) => w.findAll('article')
const box = (w: Panel) => w.get('.cm > form textarea')
const button = (w: Panel) => w.get<HTMLButtonElement>('.cm > form button[type="submit"]')
const initials = (name: string) => name.split(' ').map((n) => n[0]).join('')
beforeEach(() => {
  resetNuxt()
  send.mockClear()
  stored = [comment('a')]
})

it('lists each with initials, the component, when and the text (AC-1)', async () => {
  const [first] = items(await open())
  expect(first!.get('[class*="avatar"]').text()).toContain(initials(person(0).name))
  expect(first!.get('.cm__meta').text()).toMatch(/hero.*now/)
  expect(first!.get('.cm__text').text()).toBe(text(0))
})

it('adds one on the selected component, at once (AC-2, AC-4)', async () => {
  const w = await open()
  expect(w.get('.cm > form label').text()).toContain('Comment on hero')
  await box(w).setValue(text(1))
  await w.get('.cm > form').trigger('submit')
  await flushPromises()
  expect(send).toHaveBeenCalledWith('d1', { text: text(1), mentions: [], componentKey: 'k1' })
  expect(items(w)[1]!.text()).toContain(text(1))
  expect((box(w).element as HTMLTextAreaElement).value).toBe('')
})

it('is about the page when no component is selected', async () => {
  expect((await open('')).get('.cm > form label').text()).toContain('Comment on page')
})

it.each(['', '   '])('cannot be sent empty: "%s" (AC-3)', async (value) => {
  const w = await open()
  await box(w).setValue(value)
  expect(button(w).element.disabled).toBe(true)
  await w.get('.cm > form').trigger('submit')
  expect(send).not.toHaveBeenCalled()
})

it('keeps the text when it could not be sent, and says so', async () => {
  send.mockRejectedValueOnce({ statusCode: 500, data: {} })
  const w = await open()
  await box(w).setValue(text(1))
  await w.get('.cm > form').trigger('submit')
  await flushPromises()
  expect(w.get('[role="alert"]').text()).toContain('Could not send the comment, try again')
  expect((box(w).element as HTMLTextAreaElement).value).toBe(text(1))
  expect(button(w).element.disabled).toBe(false)
})

it('is plain text: HTML is shown and links are not made (AC-7)', async () => {
  const html = '<img src=x onerror=alert(1)> https://example.com'
  stored = [comment('a', { text: html })]
  const w = await open()
  expect(w.get('.cm__text').text()).toBe(html)
  expect(w.find('.cm__text *').exists()).toBe(false)
})

it('stays when its component is deleted, and says so (AC-10)', async () => {
  stored = [comment('a', { componentKey: 'gone' })]
  const w = await open()
  expect(w.get('.cm__meta').text()).toContain('component deleted')
  expect(w.get('.cm__text').text()).toBe(text(0))
})
