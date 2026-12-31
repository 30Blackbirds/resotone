// The buttons of a page's review, by role (US-R164, US-R165, US-R166), and what
// a Reviewer has beside the page. The API decides; this is what is offered.
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { beforeEach, expect, it, vi } from 'vitest'
import { defineComponent, h, ref, Suspense } from 'vue'
import { navigateTo, plugins, readLanguages, resetNuxt, route, stubNuxt, stubShell, track } from '~/test/nuxt'
import type { EditorDocument } from '~/utils/editor/types'
import { album, person, text } from '../../../test/fake'

stubNuxt()
const role = ref('editor')
const me = ref<{ person: { id: string } } | null>({ person: { id: 'me' } })
const page = (more: Partial<EditorDocument> = {}): EditorDocument => ({
  id: 'd1', type: 'page', title: album(0).title, slug: 'home', status: 'changed', version: 4, revision: 9, body: { lead: text(0) }, createdAt: '', updatedAt: '', tags: [], ...more,
})
const inReview = { state: 'in_review' as const, sentBy: 'u1', sentByName: person(8).name, sentAt: '2026-12-01T10:00:00Z', message: text(1) }
const draft = vi.fn<() => Promise<EditorDocument>>()
const approve = vi.fn<(id: string, revision: number) => Promise<EditorDocument>>()
vi.stubGlobal('useWorkspace', () => ({ role, me, org: ref({ id: 'o1' }), project: ref({ id: 'p1' }) }))
vi.stubGlobal('useAuth', () => ({ enabled: ref(true) }))
vi.stubGlobal('useResonans', () => ({
  timeZone: async () => '', languages: async () => readLanguages(),
  bodyProblems: async () => [],
  schema: async () => ({ docTypes: [{ type: 'page', fields: [{ name: 'lead', type: 'string' }] }], blocks: [] }),
  previewAddresses: async () => null, homePage: async () => null,
  previewEnvelope: async () => ({}),
  documentProblems: async () => [],
  editor: { members: async () => [], reviewers: async () => [], draft, approve, sendBack: vi.fn(), sendForReview: vi.fn() },
}))
vi.stubGlobal('useAsyncData', async (_key: unknown, load: () => Promise<unknown>) => ({ data: ref(await load()) }))
vi.stubGlobal('useDraftEditor', (await import('~/composables/useDraftEditor')).useDraftEditor)
vi.stubGlobal('useLeaveGuard', (await import('~/composables/useLeaveGuard')).useLeaveGuard)
vi.stubGlobal('useMediaOverlay', () => ({}))
await stubShell()
const Editor = (await import('./[id].vue')).default
const EditorRail = (await import('~/components/editor/EditorRail.vue')).default
const EditorPublishMenu = (await import('~/components/editor/PublishMenu.vue')).default
const EditorStatusLamp = (await import('~/components/editor/StatusLamp.vue')).default
const ShellStatusLamp = (await import('~/components/shell/StatusLamp.vue')).default
const none = defineComponent({ render: () => null })

let w: VueWrapper
async function open(as: string, d: EditorDocument) {
  role.value = as
  draft.mockResolvedValue(d)
  w = mount(defineComponent(() => () => h(Suspense, () => h(Editor))), {
    global: {
      plugins: [plugins],
      mocks: { navigateTo },
      stubs: { NuxtLink: true },
      components: { EditorPageTree: none, EditorStatusLamp, ShellStatusLamp, EditorPublishMenu, EditorRail, EditorInfoPanel: none, EditorConflictDialog: none, VisualPreview: none, OrganisationContacts: none },
    },
  })
  await flushPromises()
}
const NAMES = ['Send back', 'Approve', 'Send for review', 'Publish', 'Save']
const offered = () => w.get('.ed__bar').findAll('button').map((b) => b.text()).filter((x) => NAMES.includes(x))
const button = (name: string) => w.get('.ed__bar').findAll('button').find((b) => b.text() === name)!
beforeEach(() => {
  w?.unmount()
  resetNuxt()
  vi.clearAllMocks()
  me.value = { person: { id: 'me' } }
  route.path = '/page/d1'
  route.query = { view: 'form' }
  Object.assign(route, { params: { type: 'page', id: 'd1' } })
})

const planned = { publishAt: '2027-01-15T08:00:00Z', editor: 'u1', createdAt: '' }
it.each([
  ['Draft', { status: 'draft' }],
  ['Published', { status: 'published' }],
  ['Changed', { status: 'changed' }],
  ['Scheduled', { status: 'draft', schedule: planned }],
  ['Schedule failed', { status: 'draft', schedule: { ...planned, failedAt: '2027-01-15T08:00:01Z' } }],
] as const)('US-R136 AC-1, US-R139 AC-1: the document bar says %s beside its lamp', async (word, d) => {
  await open('viewer', page(d))
  expect(w.get('.ed__bar .rz-lamp').text()).toBe(word)
})

it.each([
  ['viewer', []],
  ['reviewer', ['Send back', 'Approve']],
  ['editor', ['Save', 'Send for review']],
  ['publisher', ['Save', 'Send back', 'Approve', 'Publish']],
  ['developer', ['Save', 'Send back', 'Approve', 'Publish']],
  ['admin', ['Save', 'Send back', 'Approve', 'Publish']],
])('US-R165 AC-1: a %s is offered %j on a page in review', async (as, want) => {
  await open(as, page({ review: inReview }))
  expect(offered()).toEqual(want)
  expect(w.get('.rn').text()).toContain(`${person(8).name} sent this page for review`)
  expect(w.get('.ed__bar .gt-badge--outlined').text()).toBe('In review')
})

it('US-R165 AC-1: has no answer to give on a page that is not in review, or without a person', async () => {
  await open('reviewer', page())
  expect(offered()).toEqual([])
  w.unmount()
  me.value = null
  await open('admin', page({ review: inReview }))
  expect(offered()).toEqual(['Save', 'Publish'])
})

it('US-R165 AC-3: Approve answers for the revision on screen', async () => {
  approve.mockResolvedValue(page({ review: { ...inReview, state: 'approved', answeredByName: person(10).name } }))
  await open('reviewer', page({ review: inReview }))
  await button('Approve').trigger('click')
  await flushPromises()
  expect(approve).toHaveBeenCalledExactlyOnceWith('d1', 9)
  expect(w.get('.rn').text()).toContain(`Approved by ${person(10).name}`)
  expect(offered()).toEqual([])
  expect(track).toHaveBeenCalledWith('review.answered', { answer: 'approved' })
})

it('US-R164 AC-1: Send for review is off when nothing differs from the published page', async () => {
  await open('editor', page({ status: 'published' }))
  expect(button('Send for review').attributes('disabled')).toBeDefined()
  w.unmount()
  await open('editor', page())
  expect(button('Send for review').attributes('disabled')).toBeUndefined()
})

it('US-R166 AC-4: a Publisher is asked to send it for review while the approval is missing', async () => {
  await open('publisher', page({ approvalMissing: true }))
  expect(offered()).toEqual(['Save', 'Send for review', 'Publish'])
  expect(button('Publish').attributes('disabled')).toBeDefined()
  expect(w.get('.rn').text()).toContain('This page is not approved')
})

it('a Reviewer has Content, Info, Comments and History; others keep Edit and JSON', async () => {
  const tabs = () => w.findAll('[role="tab"]').map((x) => x.text())
  await open('reviewer', page())
  expect(tabs()).toEqual(['Content', 'Info', 'Comments', 'History'])
  w.unmount()
  await open('viewer', page())
  expect(tabs()).toEqual(['Edit', 'Info', 'Comments', 'History', 'JSON'])
})
