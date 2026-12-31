// The Activity overlay (US-R340, US-R342 AC-1): its head, its tabs, and what
// each of them asks for.
import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { activity } from '~/test/activity'
import { plugins, resetNuxt, route, stubNuxt, track } from '~/test/nuxt'
import { band, person } from '../../../test/fake'

stubNuxt()
const role = ref('admin')
vi.stubGlobal('useWorkspace', () => ({ role, project: ref({ id: 'p1', name: band(0).name }) }))
vi.stubGlobal('useAsyncData', async (_: unknown, load: () => Promise<unknown>) => ({ data: ref(await load()) }))
const load = vi.fn(async (_q: object) => ({ entries: [activity()], nextCursor: null, timeZone: 'UTC', daysKept: 90 }))
let zone = 'Asia/Tokyo'
let addresses = [{ name: 'Production', url: 'https://www.example.test/{path}?token={token}', origin: '' }]
vi.stubGlobal('useResonans', () => ({
  timeZone: async () => zone,
  previewAddresses: async () => ({ addresses, tokensReady: true }),
  editor: {
    activity: load,
    members: async () => [{ id: 'u1', name: person(0).name }],
    mentions: async () => [],
    waiting: async () => Promise.reject(new Error('not here')),
    activitySummary: async () => Promise.reject(new Error('not here')),
  },
}))
const usePreviewAddresses = vi.hoisted(() => vi.fn())
vi.mock('~/composables/usePreviewAddresses', () => ({ usePreviewAddresses }))
const ActivitySection = (await import('./ActivitySection.vue')).default

async function show() {
  usePreviewAddresses.mockReturnValue({ data: ref({ addresses, tokensReady: true }) })
  const w = mount(ActivitySection, { attachTo: document.body, global: { plugins: [plugins], stubs: { NuxtLink: true, EditorStatusLamp: true } } })
  await flushPromises()
  return w
}
type Shown = Awaited<ReturnType<typeof show>>
const tab = async (w: Shown, name: string) => {
  await w.findAll('[role="tab"]').find((x) => x.text() === name)!.trigger('click')
  await flushPromises()
}
const labels = (w: Shown) => w.findAll('select').map((s) => s.attributes('aria-label'))
beforeEach(() => {
  resetNuxt()
  load.mockClear()
  document.body.innerHTML = ''
  role.value = 'admin'
  zone = 'Asia/Tokyo'
})

it('names the project and its site, and opens the front page of the first preview address (US-R340 AC-1, AC-6)', async () => {
  const w = await show()
  expect(w.get('header').text()).toContain(`${band(0).name} · www.example.test`)
  const open = w.get('header a')
  expect(open.text()).toBe('Open site')
  expect(open.attributes()).toMatchObject({ href: 'https://www.example.test/', target: '_blank', rel: 'noopener noreferrer' })
  expect(track).toHaveBeenCalledWith('activity.opened')
})

it('has no Open site without a preview address (US-R340 AC-6)', async () => {
  const kept = addresses
  addresses = []
  expect((await show()).find('header a').exists()).toBe(false)
  addresses = kept
})

it('has Everyone, Mine and Mentions, and keeps the kind from one to the next (US-R342 AC-1)', async () => {
  const w = await show()
  expect(w.findAll('[role="tab"]').map((x) => x.text())).toEqual(['Everyone', 'Mine', 'Mentions'])
  expect(load).toHaveBeenLastCalledWith(expect.objectContaining({ scope: 'everyone' }))
  expect(labels(w)).toEqual(['Member', 'Kind'])
  await w.get('select[aria-label="Member"]').setValue('u1')
  await w.get('select[aria-label="Kind"]').setValue('media')
  await flushPromises()
  expect(load).toHaveBeenLastCalledWith({ scope: 'everyone', member: 'u1', kind: 'media', cursor: undefined })
  await tab(w, 'Mine')
  expect(load).toHaveBeenLastCalledWith({ scope: 'mine', member: undefined, kind: 'media', cursor: undefined })
  expect(labels(w)).toEqual(['Kind'])
  await tab(w, 'Mentions')
  expect(w.text()).toContain('No one has mentioned you yet')
  await tab(w, 'Everyone')
  expect(load).toHaveBeenLastCalledWith({ scope: 'everyone', member: 'u1', kind: 'media', cursor: undefined })
})

it("has the times in the project's time zone, or in one's own when it has none (US-R340 AC-3)", async () => {
  expect((await show()).get('.af__time').text()).toBe('21:00')
  resetNuxt()
  zone = ''
  const own = new Intl.DateTimeFormat('en-GB', { hour: '2-digit', minute: '2-digit' }).format(new Date(activity().at))
  expect((await show()).get('.af__time').text()).toBe(own)
})

it('opens at the kind the address asks for, when the role has it (US-R340)', async () => {
  route.query = { tab: 'people' }
  await show()
  expect(load).toHaveBeenLastCalledWith(expect.objectContaining({ kind: 'people' }))
  route.query = { tab: 'nothing' }
  await show()
  expect(load.mock.lastCall![0]).not.toMatchObject({ kind: 'nothing' })
})
