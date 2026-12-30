// Duplicating a project (US-R319): the row in the danger zone and its dialog,
// over a fake API.
import { flushPromises } from '@vue/test-utils'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { defineComponent, h, ref } from 'vue'
import { stubNuxt, track } from '~/test/nuxt'
import { answer, button, clearRequests, dialogText, field, manageComponents, press, refuse, request, stubManage, submit, type, writes } from '~/test/manage'
import { openPage, project, resetSettings, stubSettings } from '~/test/settings'
import type { ProjectDuplicate, ProjectDuplicates } from '~/composables/useOrganisations'
import type { WorkspaceProject } from '~/utils/workspace'
import { band } from '../../../test/fake'

const toast = vi.hoisted(() => ({ success: vi.fn(), warning: vi.fn(), error: vi.fn() }))
vi.mock('@grundtone/vue', async (real) => ({ ...(await real<object>()), useToast: () => toast }))
stubNuxt()
await stubSettings()
await stubManage()
const COPY = { id: 'p9', name: `${band(0).name} Staging`, orgId: 'o1', role: 'admin' as const }
const projects = ref<WorkspaceProject[]>([])
const [loadMe, openProject] = [vi.fn(async () => {}), vi.fn(async () => {})]
vi.stubGlobal('useWorkspace', () => ({ org: ref({ projects: projects.value }), loadMe, openProject }))
const DuplicateRow = (await import('./DuplicateRow.vue')).default
const { DangerRow } = await manageComponents()
const ProjectDuplicateDialog = (await import('~/components/project/DuplicateDialog.vue')).default
const Page = defineComponent({ render: () => h(DuplicateRow, { project }) })
const URL = '/api/v1/projects/p1/duplicates'

const is = (d: Partial<ProjectDuplicate> | null, more: Partial<ProjectDuplicates> = {}) =>
  answer(`GET ${URL}`, {
    contentAvailable: true,
    running: d?.state === 'running' || d?.state === 'queued',
    duplicate: d && { id: 'j1', percent: 0, projectId: COPY.id, name: COPY.name, slug: 'staging', content: false, createdAt: '2026-05-04T10:00:00Z', ...d },
    ...more,
  })
const open = () => openPage(Page, { DangerRow, ProjectDuplicateDialog })
const later = async () => {
  await vi.advanceTimersByTimeAsync(2000)
  await flushPromises()
}
const content = () => document.querySelector<HTMLInputElement>('input[name="content"]')!

beforeEach(() => {
  vi.useFakeTimers()
  resetSettings()
  clearRequests()
  vi.clearAllMocks()
  projects.value = [COPY]
  answer(`POST ${URL}`, { ...COPY, slug: 'staging', version: 1, copying: { from: 'p1', percent: 0 } })
})
afterEach(() => vi.useRealTimers())

it('asks for a name, an address and whether the content comes too, and opens the copy', async () => {
  is(null)
  projects.value = [{ ...COPY, copying: { from: 'p1', percent: 0 } }]
  const w = await open()
  expect(w.text()).toContain('Copies components and lists, optionally the content')
  await press('Duplicate')
  expect(dialogText()).toContain(`Duplicate ${project.name}`)
  expect(dialogText()).toContain('Members, API keys, webhooks and preview addresses are not copied.')
  expect(dialogText()).toContain('Media files are stored twice.')
  expect(content().checked).toBe(false)
  await submit() // no name yet
  expect(writes()).toEqual([])
  await type('Name', 'Night Bus')
  expect(field('Address in Studio').value).toBe('night-bus')
  await submit()
  expect(writes()).toEqual([[`POST ${URL}`, { name: 'Night Bus', slug: 'night-bus', content: false }, undefined]])
  expect(track).toHaveBeenCalledWith('project.duplicate_requested', { content: 'no' })
  expect(openProject).toHaveBeenCalledWith({ ...COPY, copying: { from: 'p1', percent: 0 } })
  expect(loadMe).toHaveBeenCalled()
  expect(toast.success).not.toHaveBeenCalled()
})

it('says so when the copy is ready at once, and which files were missing', async () => {
  is(null)
  await open()
  await press('Duplicate')
  await type('Name', COPY.name)
  is({ state: 'done', percent: 100, missingFiles: 1 })
  await submit()
  expect(openProject).toHaveBeenCalledWith(COPY)
  expect(toast.success).toHaveBeenCalledWith(`${COPY.name} is ready`)
  expect(toast.warning).toHaveBeenCalledTimes(1)
})

it('sends the address as typed, and the content when it is chosen', async () => {
  is(null)
  await open()
  await press('Duplicate')
  await type('Name', 'Night Bus')
  await type('Address in Studio', 'bus')
  content().click()
  await flushPromises()
  await submit()
  expect(writes()[0]![1]).toEqual({ name: 'Night Bus', slug: 'bus', content: true })
})

it('offers no content where the storage cannot read its files, and says why', async () => {
  is(null, { contentAvailable: false })
  await open()
  await press('Duplicate')
  expect(content()).toBeNull()
  expect(dialogText()).toContain('The content cannot be copied here')
  await type('Name', 'Night Bus')
  await submit()
  expect(writes()[0]![1]).toMatchObject({ content: false })
})

it.each([
  [409, 'address_taken', 'This address is taken.'],
  [409, 'project_duplicating', 'A copy of this project is already being made.'],
  [403, undefined, 'You may not do this.'],
])('keeps the dialog open and says why it was refused: %s %s', async (status, code, say) => {
  is(null)
  await open()
  await press('Duplicate')
  await type('Name', 'Night Bus')
  refuse(`POST ${URL}`, status, code)
  await submit()
  expect(dialogText()).toContain(say)
  expect(openProject).not.toHaveBeenCalled()
})

it('follows a running one, and offers to open the copy when it is ready', async () => {
  is({ state: 'running', percent: 37 })
  const w = await open()
  expect(w.text()).toContain(`Copying to ${COPY.name}, 37 %. You can leave this page`)
  expect(w.get('[role="progressbar"]').attributes('aria-valuenow')).toBe('37')
  expect(button('Duplicate')!.disabled).toBe(true)
  refuse(`GET ${URL}`, 503)
  await later()
  is({ state: 'done', percent: 100, missingFiles: 2 })
  await later()
  expect(w.text()).toContain(`${COPY.name} is ready`)
  expect(w.text()).toContain('2 media files were missing in the storage and are not in the copy.')
  await press('Open it')
  expect(openProject).toHaveBeenCalledWith(COPY)
  const asked = request.mock.calls.length
  await later()
  expect(request).toHaveBeenCalledTimes(asked)
})

it('says nothing of a copy that was deleted since', async () => {
  projects.value = []
  is({ state: 'done' })
  expect((await open()).text()).not.toContain('is ready')
})

it.each([
  ['storage_full', 'There is no room left where files are kept'],
  ['timeout', 'It took too long.'],
  ['internal', 'Nothing of the copy is left'],
])('says why one failed (%s), and tries again with what was asked for', async (errorCode, why) => {
  is({ state: 'failed', errorCode, content: true })
  const w = await open()
  expect(w.text()).toContain(`${COPY.name} could not be made`)
  expect(w.text()).toContain(why)
  await press('Try again')
  expect([field('Name').value, field('Address in Studio').value, content().checked]).toEqual([COPY.name, 'staging', true])
})

it("tells of another Admin's", async () => {
  is(null, { running: true })
  const w = await open()
  expect(w.get('[role="status"]').text()).toBe('A copy of this project is already being made.')
  expect(button('Duplicate')!.disabled).toBe(true)
})

it('says when it cannot be read', async () => {
  refuse(`GET ${URL}`, 503)
  const w = await open()
  expect(w.get('[role="alert"]').text()).toContain('We could not reach Resotone')
  expect(button('Duplicate')).toBeUndefined()
})
