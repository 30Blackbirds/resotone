// Activity: Mentions (US-R128) and what waits (US-R344).
import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, expect, it, vi } from 'vitest'
import { plugins, resetNuxt, route, stubNuxt, track } from '~/test/nuxt'
import type { Mention, Waiting } from '~/utils/editor/types'
import { album, person, text } from '../../../test/fake'

stubNuxt()
const mentions = vi.fn<() => Promise<Mention[]>>()
const waiting = vi.fn<() => Promise<Partial<Waiting>>>()
vi.stubGlobal('useResonans', () => ({ editor: { mentions, waiting } }))
const MentionList = (await import('./MentionList.vue')).default
const WaitingList = (await import('./WaitingList.vue')).default

const ME = '11111111-1111-4111-8111-111111111111'
const mention = (over: Partial<Mention> = {}): Mention => ({
  id: 'c1', documentId: 'd1', componentKey: 'k1', text: `@[${ME}] ${text(0)}`, author: 'u1', authorName: person(0).name, mentions: [ME],
  mentionNames: { [ME]: person(1).name }, createdAt: new Date().toISOString(), document: { id: 'd1', type: 'page', title: album(0).title }, ...over,
})
const Link = { props: ['to'], template: '<a :data-to="JSON.stringify(to)"><slot /></a>' }
async function show(component: typeof MentionList | typeof WaitingList) {
  const w = mount(component, { global: { plugins: [plugins], stubs: { NuxtLink: Link } } })
  await flushPromises()
  return w
}
beforeEach(() => {
  resetNuxt()
  vi.clearAllMocks()
  mentions.mockResolvedValue([mention()])
  waiting.mockResolvedValue({ comments: { count: 0 } })
})

it('lists who mentioned me, on which page, and what they wrote (US-R128 AC-3)', async () => {
  mentions.mockResolvedValue([mention(), mention({ id: 'c2', componentKey: '', authorName: '', document: { id: 'd2', type: 'page', title: '' } })])
  const rows = (await show(MentionList)).findAll('li')
  expect(rows[0]!.text()).toContain(person(0).name)
  expect(rows[0]!.text()).toContain(album(0).title)
  expect(rows[0]!.get('.ct').text()).toBe(`@${person(1).name} ${text(0)}`)
  expect(JSON.parse(rows[0]!.get('a').attributes('data-to')!)).toEqual({ path: '/page/d1', query: { comment: 'c1', on: 'k1' } })
  // Someone who has left, on a page with no title, about the page itself.
  expect(rows[1]!.text()).toMatch(/Someone.*Untitled/)
  expect(JSON.parse(rows[1]!.get('a').attributes('data-to')!)).toEqual({ path: '/page/d2', query: { comment: 'c2' } })
})

it('says when no one has mentioned me, and when they could not be read (US-R128 AC-3)', async () => {
  mentions.mockResolvedValueOnce([])
  expect((await show(MentionList)).text()).toBe('No one has mentioned you yet')
  mentions.mockRejectedValueOnce(new Error('down'))
  expect((await show(MentionList)).get('[role="alert"]').text()).toContain('Could not load the mentions')
})

it('has a comment waiting, and Reply opens it (US-R344 AC-1, AC-4)', async () => {
  waiting.mockResolvedValue({ comments: { count: 1, first: mention() } })
  const w = await show(WaitingList)
  expect(w.text()).toContain('1 comment for you')
  await w.get('button').trigger('click')
  expect(route).toMatchObject({ path: '/page/d1', query: { comment: 'c1', on: 'k1' } })
  expect(track).toHaveBeenCalledWith('activity.waiting.action', { kind: 'comment' })
  waiting.mockResolvedValue({ comments: { count: 3, first: mention() } })
  expect((await show(WaitingList)).text()).toContain('3 comments for you')
})

it('shows nothing when nothing waits, and says when it could not be read (US-R344)', async () => {
  expect((await show(WaitingList)).text()).toBe('')
  waiting.mockRejectedValueOnce(new Error('down'))
  expect((await show(WaitingList)).get('[role="alert"]').text()).toContain('Could not load what is waiting')
})

it('has pages to review and my pages that were sent back, and opens the oldest (US-R167 AC-5, US-R344)', async () => {
  const first = (id: string) => ({ document: { id, type: 'page', title: album(0).title }, sentAt: '2026-12-01T10:00:00Z' })
  waiting.mockResolvedValue({ comments: { count: 0 }, reviews: { count: 3, first: first('d7') }, sentBack: { count: 1, first: first('d8') } })
  const w = await show(WaitingList)
  expect(w.findAll('li').map((x) => x.get('span').text())).toEqual(['3 pages to review', '1 page was sent back to you'])
  const [review, back] = w.findAll('button')
  await review!.trigger('click')
  expect(route.path).toBe('/page/d7')
  expect(track).toHaveBeenCalledWith('activity.waiting.action', { kind: 'review' })
  await back!.trigger('click')
  expect(route.path).toBe('/page/d8')
})
