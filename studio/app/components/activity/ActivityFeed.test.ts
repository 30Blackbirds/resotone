// The rows of Activity (US-R340, US-R342, US-R343, US-R346), with no project
// behind them: whoever shows them says where they come from.
import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, expect, it, vi } from 'vitest'
import { activity } from '~/test/activity'
import { plugins, resetNuxt, stubNuxt, track } from '~/test/nuxt'
import type { ActivityEntry, ActivityPage, ActivityQuery } from '~/utils/activity/entries'
import { album, band, person } from '../../../test/fake'

stubNuxt()
const ActivityFeed = (await import('./ActivityFeed.vue')).default
const EditorStatusLamp = (await import('../editor/StatusLamp.vue')).default
const ShellStatusLamp = (await import('../shell/StatusLamp.vue')).default

const load = vi.fn<(q: ActivityQuery) => Promise<ActivityPage>>()
const answer = (entries: ActivityEntry[], more: Partial<ActivityPage> = {}): ActivityPage => ({ entries, nextCursor: null, timeZone: 'UTC', daysKept: 90, ...more })
const Link = { props: ['to'], template: '<a :href="to"><slot /></a>' }
async function show(props: Record<string, unknown> = {}) {
  const w = mount(ActivityFeed, {
    attachTo: document.body,
    props: {
      load,
      kinds: [{ value: 'pages', label: 'Pages' }, { value: 'media', label: 'Media' }],
      members: [{ id: 'u1', name: person(0).name }],
      zone: 'Europe/Copenhagen',
      placeOf: (e: ActivityEntry) => (e.target.exists ? `/${e.target.id}` : undefined),
      note: 'Each page keeps its full history',
      ...props,
    },
    global: { plugins: [plugins], components: { EditorStatusLamp, ShellStatusLamp }, stubs: { NuxtLink: Link } },
  })
  await flushPromises()
  return w
}
type Shown = Awaited<ReturnType<typeof show>>
const rows = (w: Shown) => w.findAll('li').map((r) => r.text().replaceAll(/\s+/g, ' '))
const press = async (w: Shown, name: string) => {
  await w.findAll('button').find((b) => b.text() === name)!.trigger('click')
  await flushPromises()
}
beforeEach(() => {
  resetNuxt()
  document.body.innerHTML = ''
  load.mockReset().mockResolvedValue(answer([activity()]))
})

it('has a row for each change: who, what in bold, the status of a page and the time (US-R340 AC-3)', async () => {
  load.mockResolvedValue(answer([
    activity('document.published', { target: { status: 'published' } }),
    activity('document.draft_saved', { count: 6, target: { status: 'changed' } }),
    activity('comment.created', { kind: 'comments', target: { status: 'changed' } }),
  ]))
  const w = await show()
  const name = person(0).name
  expect(rows(w).map((r) => r.replace(/^\S+ ?/, ''))).toEqual([
    expect.stringContaining(`${album(0).title}`),
    expect.stringContaining('6 times'),
    expect.stringContaining('commented on'),
  ])
  const [first, , third] = w.findAll('li')
  expect(first!.get('.af__said').text()).toBe(`${name} published ${album(0).title}`)
  expect(first!.get('strong').text()).toBe(album(0).title)
  expect(first!.get('.af__status').text()).toBe('Published')
  expect(first!.get('time').text()).toBe('13:00')
  // Only a row about the page itself has its status.
  expect(third!.find('.af__status').exists()).toBe(false)
  expect(w.get('section').attributes('aria-labelledby')).toBe(w.get('h3').attributes('id'))
  expect(w.get('.af__foot').text()).toContain('Kept for 90 days on this installation. Each page keeps its full history')
})

it('US-R136 AC-5: says of a planned page that it is, or that its publish failed', async () => {
  const target = { status: 'draft' as const, scheduledAt: '2027-01-15T08:00:00Z' }
  load.mockResolvedValue(answer([activity('document.scheduled', { target }), activity('document.schedule_failed', { target: { ...target, scheduleFailed: true } })]))
  expect((await show()).findAll('.af__status').map((x) => x.text())).toEqual(['Scheduled', 'Schedule failed'])
})

it('has a failed build in coral, and the page it came after in bold (US-R336)', async () => {
  load.mockResolvedValue(answer([activity('webhook.failed', {
    kind: 'webhooks', actor: { type: 'system', person: null }, details: { status: 502, count: 3 },
    pages: [{ id: 'd1', title: album(1).title }], target: { type: 'webhook', title: band(0).name, subtype: 'empty' },
  })]))
  const w = await show()
  expect(w.find('.af__alert').exists()).toBe(true)
  expect(w.find('.gt-avatar').exists()).toBe(false)
  expect(w.get('.af__said').text()).toBe(`Build hook ${band(0).name} failed with 502 after publishing ${album(1).title} and 2 more`)
  expect(w.findAll('strong').map((x) => x.text())).toEqual([album(1).title])
})

it('has no alert for what the server did well', async () => {
  load.mockResolvedValue(answer([activity('document.created', { actor: { type: 'system', person: null } })]))
  const w = await show()
  expect(w.find('.af__alert').exists()).toBe(false)
  expect(w.get('.af__said').text()).toBe(`The server created ${album(0).title}`)
})

it('leads to what the row is about, and is text when there is nothing to open (US-R343 AC-3)', async () => {
  load.mockResolvedValue(answer([activity(), activity('document.purged', { target: { exists: false } })]))
  const w = await show()
  const [open, gone] = w.findAll('li')
  expect(open!.get('a').attributes('href')).toBe('/d1')
  expect(open!.get('a').text()).toBe(`${person(0).name} saved ${album(0).title}`)
  expect(gone!.find('a').exists()).toBe(false)
  await open!.get('a').trigger('click')
  expect(track).toHaveBeenCalledWith('activity.row_opened', { type: 'document' })
})

it('narrows by member and by kind, one or both, and says when nothing is left (US-R342 AC-2 to AC-4)', async () => {
  const w = await show()
  expect(load).toHaveBeenLastCalledWith({ member: undefined, kind: undefined, cursor: undefined })
  const select = (name: string) => w.get<HTMLSelectElement>(`select[aria-label="${name}"]`)
  expect(select('Kind').findAll('option').map((o) => o.text())).toEqual(['All kinds', 'Pages', 'Media'])
  await select('Member').setValue('u1')
  load.mockResolvedValue(answer([]))
  await select('Kind').setValue('media')
  await flushPromises()
  expect(load).toHaveBeenLastCalledWith({ member: 'u1', kind: 'media', cursor: undefined })
  expect(w.text()).toContain('Nothing here')
  expect(track).toHaveBeenCalledWith('activity.filtered', { by: 'kind' })
  expect(w.emitted('update:filter')!.at(-1)).toEqual([{ member: 'u1', kind: 'media' }])
})

it('has no menu of members without any, and then asks for none', async () => {
  const w = await show({ members: [], filter: { member: 'u1', kind: 'pages' } })
  expect(w.find('select[aria-label="Member"]').exists()).toBe(false)
  expect(load).toHaveBeenLastCalledWith({ member: undefined, kind: 'pages', cursor: undefined })
})

it('adds older rows under those that are there, until there are no more (US-R346)', async () => {
  load.mockResolvedValue(answer([activity()], { nextCursor: 'c2' }))
  const w = await show()
  expect(w.text()).not.toContain('That is all we keep')
  load.mockRejectedValueOnce(new Error('down'))
  await press(w, 'Load older')
  expect(w.get('[role="alert"]').text()).toBe('Could not load activity')
  expect(rows(w)).toHaveLength(1)
  load.mockResolvedValue(answer([activity('document.created', { at: '2026-12-01T09:00:00Z' })]))
  await press(w, 'Load older')
  expect(load).toHaveBeenLastCalledWith({ member: undefined, kind: undefined, cursor: 'c2' })
  expect(rows(w)).toHaveLength(2)
  expect(w.find('[role="alert"]').exists()).toBe(false)
  expect(w.get('[role="status"]').text()).toBe('1 older rows')
  expect(document.activeElement!.textContent).toBe('That is all we keep')
})

it('says so when the installation keeps every row (US-R346 AC-2)', async () => {
  load.mockResolvedValue(answer([activity()], { daysKept: 0 }))
  const foot = (await show()).get('.af__foot').text()
  expect(foot).toContain('This installation keeps every row')
  expect(foot).toContain('That is everything')
})

it('shows rows in outline while it loads, says when it could not, and tries again', async () => {
  let done = (_: ActivityPage) => {}
  load.mockReturnValueOnce(new Promise((r) => (done = r)))
  const w = await show()
  expect(w.get('.af__box').attributes('aria-busy')).toBe('true')
  expect(w.get('[role="status"]').text()).toBe('Loading…')
  done(answer([]))
  await flushPromises()
  expect(w.get('.af__box').attributes('aria-busy')).toBe('false')
  w.unmount()
  load.mockRejectedValueOnce(new Error('down'))
  const other = await show()
  expect(other.get('[role="alert"]').text()).toContain('Could not load activity')
  await press(other, 'Try again')
  expect(rows(other)).toHaveLength(1)
})

it('leaves out a slow answer to an older question', async () => {
  const w = await show()
  let slow = (_: ActivityPage) => {}
  load.mockReturnValueOnce(new Promise((r) => (slow = r)))
  await w.get('select[aria-label="Kind"]').setValue('media')
  load.mockResolvedValue(answer([activity('document.created')]))
  await w.get('select[aria-label="Kind"]').setValue('pages')
  await flushPromises()
  slow(answer([]))
  await flushPromises()
  expect(rows(w)).toHaveLength(1)
})

it('has "?" in a dashed circle for somebody who is not known, and for nobody else (US-R348 AC-7)', async () => {
  load.mockResolvedValue(answer([activity('invitation.declined', { actor: { type: 'person', person: null }, target: { type: 'invitation', title: '' } }), activity()]))
  const [unknown, known] = (await show()).findAll('.gt-avatar')
  expect(unknown!.text()).toBe('?')
  expect(unknown!.classes()).toContain('rz-initials--unknown')
  expect(known!.classes()).not.toContain('rz-initials--unknown')
})

it('goes to a place that has no address with a button', async () => {
  const go = vi.fn()
  const w = await show({ placeOf: () => go, headingLevel: 2 })
  await w.get('button.af__said').trigger('click')
  expect(go).toHaveBeenCalledOnce()
  expect(track).toHaveBeenCalledWith('activity.row_opened', expect.anything())
  expect(w.get('section').attributes('aria-labelledby')).toBe(w.get('h2').attributes('id'))
})
