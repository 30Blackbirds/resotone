// Activity: Mentions (US-R128), what waits (US-R344), and the numbers of the
// project (US-R345).
import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { GTBarChart } from '@grundtone/vue'
import { activity } from '~/test/activity'
import { plugins, resetNuxt, route, stubNuxt, track } from '~/test/nuxt'
import type { ActivityPage, ActivityQuery } from '~/utils/activity/entries'
import type { ActivitySummary } from '~/utils/activity/project'
import type { Mention, TreeItem, Waiting } from '~/utils/editor/types'
import { album, band, person, text } from '../../../test/fake'

const toast = { success: vi.fn(), error: vi.fn() }
vi.mock('@grundtone/vue', async (real) => ({ ...(await real<object>()), useToast: () => toast }))
stubNuxt()
const role = ref<string | null>('admin')
vi.stubGlobal('useWorkspace', () => ({ role, project: ref({ id: 'p1' }) }))
const mentions = vi.fn<() => Promise<Mention[]>>()
const waiting = vi.fn<() => Promise<Waiting>>()
const tree = vi.fn<(f: object) => Promise<Partial<TreeItem>[]>>()
const activitySummary = vi.fn<() => Promise<ActivitySummary>>()
const activityPage = vi.fn(async (_: ActivityQuery): Promise<ActivityPage> => ({ entries: [activity()], nextCursor: null, timeZone: 'UTC', daysKept: 90 }))
const members = vi.fn(async () => [{ id: 'u1', name: person(0).name }])
const runWebhook = vi.fn(async (_id: string) => {})
const retryWebhook = vi.fn(async (_id: string) => {})
vi.stubGlobal('useResonans', () => ({ runWebhook, retryWebhook, timeZone: async () => 'UTC', editor: { mentions, waiting, tree, activitySummary, activity: activityPage, members } }))
const MentionList = (await import('./MentionList.vue')).default
const ProjectHappened = (await import('./ProjectHappened.vue')).default
const ProjectPulse = (await import('./ProjectPulse.vue')).default
const WaitingList = (await import('./WaitingList.vue')).default

const ME = '11111111-1111-4111-8111-111111111111'
const mention = (over: Partial<Mention> = {}): Mention => ({
  id: 'c1', documentId: 'd1', componentKey: 'k1', text: `@[${ME}] ${text(0)}`, author: 'u1', authorName: person(0).name, mentions: [ME],
  mentionNames: { [ME]: person(1).name }, createdAt: new Date().toISOString(), document: { id: 'd1', type: 'page', title: album(0).title }, ...over,
})
const Link = { props: ['to'], template: '<a :data-to="JSON.stringify(to)"><slot /></a>' }
const nothing: Waiting = { comments: { count: 0 }, reviews: { count: 0 }, sentBack: { count: 0 }, builds: [], changed: { count: 0 }, scheduled: { count: 0 } }
async function show(component: typeof MentionList | typeof WaitingList | typeof ProjectPulse) {
  const w = mount(component, { attachTo: document.body, global: { plugins: [plugins], stubs: { NuxtLink: Link } } })
  await flushPromises()
  return w
}
beforeEach(() => {
  resetNuxt()
  vi.clearAllMocks()
  mentions.mockResolvedValue([mention()])
  waiting.mockResolvedValue(nothing)
  role.value = 'admin'
  document.body.innerHTML = ''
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

it('has menus for the rows of everyone, one for my own and none for Mentions (US-R342)', async () => {
  activitySummary.mockRejectedValue(new Error('down'))
  const w = mount(ProjectHappened, { attachTo: document.body, props: { canExport: false }, global: { plugins: [plugins], stubs: { NuxtLink: Link, WaitingList: true, ProjectPulse: true } } })
  await flushPromises()
  const menus = () => w.findAll('select').map((s) => s.attributes('aria-label'))
  const open = async (i: number) => {
    await w.findAll('[role="tab"]')[i]!.trigger('click')
    await flushPromises()
  }
  expect(menus()).toEqual(['Member', 'Kind'])
  await w.get('select[aria-label="Member"]').setValue('u1')
  await w.get('select[aria-label="Kind"]').setValue('pages')
  await flushPromises()
  expect(activityPage).toHaveBeenLastCalledWith({ member: 'u1', kind: 'pages', cursor: undefined, scope: 'everyone' })
  await open(1)
  expect(menus()).toEqual(['Kind'])
  expect(activityPage).toHaveBeenLastCalledWith({ member: undefined, kind: 'pages', cursor: undefined, scope: 'mine' })
  await open(2)
  expect(menus()).toEqual([])
  await open(0)
  expect(activityPage).toHaveBeenLastCalledWith({ member: 'u1', kind: 'pages', cursor: undefined, scope: 'everyone' })
})

describe('Waiting (US-R344)', () => {
  type Shown = Awaited<ReturnType<typeof show>>
  const rows = (w: Shown) => w.findAll('li').map((x) => [x.get('.aw__text').text(), x.find('.aw__about').exists() ? x.get('.aw__about').text() : '', x.get('button').text()])
  const press = async (w: Shown, name: string) => {
    await w.findAll('button').find((b) => b.text() === name)!.trigger('click')
    await flushPromises()
  }
  const page = (id: string, i = 0) => ({ id, type: 'page', title: album(i).title })
  /** Today at 14:12, on the clock the test runs on. */
  const at = (days = 0) => {
    const d = new Date()
    d.setDate(d.getDate() + days)
    d.setHours(14, 12, 0, 0)
    return d.toISOString()
  }
  const build = { id: 'w1', name: band(0).name, at: at(), status: 502, action: 'retry' as const }

  it('says that nothing waits, and when it could not be read (AC-7)', async () => {
    expect((await show(WaitingList)).text()).toBe('WaitingNothing waiting')
    waiting.mockRejectedValueOnce(new Error('down'))
    expect((await show(WaitingList)).get('[role="alert"]').text()).toContain('Could not load what is waiting')
  })

  it('has a comment for me, and Reply opens it (AC-1, AC-4)', async () => {
    waiting.mockResolvedValue({ ...nothing, comments: { count: 1, first: mention() } })
    const w = await show(WaitingList)
    expect(rows(w)).toEqual([['1 comment for you', `${person(0).name} on ${album(0).title}`, 'Reply']])
    await press(w, 'Reply')
    expect(route).toMatchObject({ path: '/page/d1', query: { comment: 'c1', on: 'k1' } })
    expect(track).toHaveBeenCalledWith('activity.waiting.action', { kind: 'comment' })
    waiting.mockResolvedValue({ ...nothing, comments: { count: 3, first: mention() } })
    expect((await show(WaitingList)).text()).toContain('3 comments for you')
  })

  it('has pages to review and my pages that were sent back, and opens the oldest (US-R167 AC-5)', async () => {
    const first = (id: string) => ({ document: page(id), sentAt: '2026-12-01T10:00:00Z' })
    waiting.mockResolvedValue({ ...nothing, reviews: { count: 3, first: first('d7') }, sentBack: { count: 1, first: first('d8') } })
    const w = await show(WaitingList)
    expect(rows(w).map(([text]) => text)).toEqual(['3 pages to review', '1 page was sent back to you'])
    await press(w, 'Open the oldest')
    expect(route.path).toBe('/page/d7')
    expect(track).toHaveBeenCalledWith('activity.waiting.action', { kind: 'review' })
    await press(w, 'Open the page')
    expect(route.path).toBe('/page/d8')
  })

  it('names the one page with changes and the one that is planned, and opens it (AC-1, AC-3)', async () => {
    waiting.mockResolvedValue({ ...nothing, changed: { count: 1, document: page('d1') }, scheduled: { count: 1, document: page('d2', 1), next: at(1) } })
    const w = await show(WaitingList)
    expect(rows(w)).toEqual([
      ['1 page has unpublished changes', album(0).title, 'Review changes'],
      ['1 page is scheduled', `${album(1).title}, tomorrow 14:12`, 'Open'],
    ])
    await press(w, 'Review changes')
    expect(route).toMatchObject({ path: '/page/d1', query: {} })
    await press(w, 'Open')
    expect(route).toMatchObject({ path: '/page/d2', query: {} })
    expect(tree).not.toHaveBeenCalled()
  })

  it('opens the first of several, with the page tree showing only them (AC-3)', async () => {
    waiting.mockResolvedValue({ ...nothing, changed: { count: 2 }, scheduled: { count: 3, next: at() } })
    tree.mockResolvedValue([{ id: 'd4', type: 'page' }, { id: 'd5', type: 'page' }])
    const w = await show(WaitingList)
    expect(rows(w)).toEqual([['2 pages have unpublished changes', '', 'Review changes'], ['3 pages are scheduled', 'The first: 14:12', 'Open']])
    await press(w, 'Review changes')
    expect(tree).toHaveBeenLastCalledWith({ status: 'changed' })
    expect(route).toMatchObject({ path: '/page/d4', query: { pages: 'changed' } })
    await press(w, 'Open')
    expect(route.query).toEqual({ pages: 'scheduled' })
    // Someone published them since: what waits is read again.
    tree.mockResolvedValue([])
    waiting.mockResolvedValue(nothing)
    await press(w, 'Open')
    expect(w.text()).toContain('Nothing waiting')
    tree.mockRejectedValue(new Error('down'))
    waiting.mockResolvedValue({ ...nothing, changed: { count: 2 } })
    await press(await show(WaitingList), 'Review changes')
    expect(toast.error).toHaveBeenCalledOnce()
  })

  it('says which build failed, and sends it again for a Developer (AC-1, AC-2)', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout'] })
    waiting.mockResolvedValue({ ...nothing, builds: [build, { ...build, id: 'w2', name: band(1).name, status: 0 }] })
    const w = await show(WaitingList)
    expect(rows(w)).toEqual([
      ['Build hook failed', `${band(0).name}, 502, 14:12`, 'Retry'],
      ['Build hook failed', `${band(1).name}, no answer, 14:12`, 'Retry'],
    ])
    const [first] = w.findAll('button')
    expect(first!.attributes('aria-label')).toBe(`Retry: ${band(0).name}`)
    first!.element.focus()
    waiting.mockResolvedValue(nothing)
    await press(w, 'Retry')
    expect(retryWebhook).toHaveBeenCalledExactlyOnceWith('w1')
    expect(toast.success).toHaveBeenCalledWith('Build hook sent again')
    expect(track).toHaveBeenCalledWith('activity.waiting.action', { kind: 'retry' })
    await vi.advanceTimersByTimeAsync(1000)
    await flushPromises()
    expect(w.text()).toContain('Nothing waiting')
    // Its button is gone, and the focus is not lost with it.
    expect(document.activeElement).toBe(w.get('h3').element)
    // It failed once more.
    waiting.mockResolvedValue({ ...nothing, builds: [{ ...build, at: at(1) }] })
    await vi.advanceTimersByTimeAsync(1000)
    expect(toast.error).toHaveBeenCalledWith(`The call to ${band(0).name} failed`)
    w.unmount()
    vi.useRealTimers()
  })

  it('starts the build for a Publisher, who is not told the status (AC-2)', async () => {
    waiting.mockResolvedValue({ ...nothing, builds: [{ ...build, status: undefined, action: 'run' }] })
    const w = await show(WaitingList)
    expect(rows(w)).toEqual([['Build hook failed', `${band(0).name}, 14:12`, 'Run now']])
    await press(w, 'Run now')
    expect(runWebhook).toHaveBeenCalledExactlyOnceWith('w1')
    expect(toast.success).toHaveBeenCalledWith('Build started')
    w.unmount()
  })
})

describe('Published and This project (US-R345)', () => {
  const summary = (total: number, before: number | null): ActivitySummary => ({
    timeZone: 'Europe/Copenhagen',
    publishes: { days: Array.from({ length: 28 }, (_, i) => ({ date: new Date(Date.UTC(2026, 11, 1 + i)).toISOString().slice(0, 10), count: i ? 0 : total })), total, before },
    counts: { documents: 1064, media: 169, components: 11, lists: 3, members: 2 },
  })

  it('says how many were published in four weeks, a bar a day, and how that compares (AC-1, AC-2)', async () => {
    activitySummary.mockResolvedValue(summary(20, 14))
    const w = await show(ProjectPulse)
    expect(w.get('.pp__said').text()).toBe('20 publishes in 4 weeks, 6 more than the 4 weeks before')
    const chart = w.getComponent(GTBarChart)
    expect(chart.props()).toMatchObject({ label: 'Publishes per day', marked: 27 })
    expect(chart.props('items')).toHaveLength(28)
    expect(chart.props('items')[0]).toEqual({ label: '1 December', value: 20, tick: '4 weeks ago' })
    expect(chart.props('items')[27]).toEqual({ label: '28 December', value: 0, tick: 'today' })
    expect(track).toHaveBeenCalledWith('activity.summary.viewed')
  })

  it.each([
    [1, 3, '1 publish in 4 weeks, 2 fewer than the 4 weeks before'],
    [3, 3, '3 publishes in 4 weeks, as many as the 4 weeks before'],
    [3, 0, '3 publishes in 4 weeks'],
    [3, null, '3 publishes in 4 weeks'],
  ])('%i against %s: %s (AC-2)', async (total, before, text) => {
    activitySummary.mockResolvedValue(summary(total, before))
    expect((await show(ProjectPulse)).get('.pp__said').text()).toBe(text)
  })

  it('counts what the project has, and each count leads there; Members only for an Admin (AC-3)', async () => {
    activitySummary.mockResolvedValue(summary(0, null))
    const w = await show(ProjectPulse)
    expect(w.text()).toContain('No publishes yet')
    expect(w.findAll('.pp__count').map((x) => x.findAll('span').map((s) => s.text()))).toEqual([['Documents', '1,064'], ['Media', '169'], ['Components', '11'], ['Lists', '3'], ['Members', '2']])
    const links = (x: Shown) => x.findAll('a').map((a) => JSON.parse(a.attributes('data-to')!))
    type Shown = typeof w
    expect(links(w)).toEqual(['/content', { query: { overlay: 'media' } }, { query: { overlay: 'components' } }, { query: { overlay: 'lists' } }, { query: { overlay: 'settings', tab: 'members' } }])
    role.value = 'viewer'
    const viewer = await show(ProjectPulse)
    expect(links(viewer)).toHaveLength(4)
    expect(viewer.text()).toContain('Members')
  })

  it('says when they could not be read', async () => {
    activitySummary.mockRejectedValue(new Error('down'))
    expect((await show(ProjectPulse)).get('[role="alert"]').text()).toBe('Could not load the numbers of the project')
  })
})
