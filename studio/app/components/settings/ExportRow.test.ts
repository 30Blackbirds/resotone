// Export of a project (US-R318): starting one, following it, and what is said
// of one that is ready, failed, another Admin's or not possible.
import { flushPromises } from '@vue/test-utils'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { stubNuxt, track } from '~/test/nuxt'
import { button, press } from '~/test/manage'
import { openPage, resetSettings, stubSettings } from '~/test/settings'
import type { ExportState, ProjectExport } from '~/composables/useResonans'

const toast = vi.hoisted(() => ({ success: vi.fn(), error: vi.fn() }))
vi.mock('@grundtone/vue', async (real) => ({ ...(await real<object>()), useToast: () => toast }))
stubNuxt()
await stubSettings()
const getExport = vi.fn<() => Promise<ProjectExport>>()
const startExport = vi.fn<() => Promise<unknown>>()
vi.stubGlobal('useResonans', () => ({ getExport, startExport, exportDownloadUrl: (id: string) => `/download/${id}` }))
const ExportRow = (await import('./ExportRow.vue')).default
const DangerRow = (await import('~/components/danger/Row.vue')).default

const is = (e: Partial<ExportState> | null, more: Partial<ProjectExport> = {}) =>
  getExport.mockResolvedValue({
    available: true,
    running: e?.state === 'running' || e?.state === 'queued',
    export: e && ({ id: 'e1', percent: 0, createdAt: '2026-05-04T10:00:00Z', ...e } as ExportState),
    ...more,
  })
const open = () => openPage(ExportRow, { DangerRow })
const later = async () => {
  await vi.advanceTimersByTimeAsync(2000)
  await flushPromises()
}
const refused = (statusCode: number, data = {}) => Object.assign(new Error('refused'), { statusCode, data })

beforeEach(() => {
  vi.useFakeTimers()
  resetSettings()
  vi.clearAllMocks()
  startExport.mockResolvedValue({})
})
afterEach(() => vi.useRealTimers())

it('starts one, follows it, and offers the archive', async () => {
  is(null)
  const w = await open()
  expect(w.text()).toContain('All documents, components, lists and media as one archive')
  is({ state: 'queued' })
  await press('Export')
  expect(toast.success).toHaveBeenCalledWith('Export started')
  expect(track).toHaveBeenCalledWith('project.export_requested')
  expect(button('Export')).toBeUndefined()
  is({ state: 'running', percent: 37 })
  await later()
  expect(w.text()).toContain('Exporting, 37 %. You can leave this page')
  expect(w.get('[role="progressbar"]').attributes('aria-valuenow')).toBe('37')
  is({ state: 'done', percent: 100, sizeBytes: 3 << 20, expiresAt: '2026-05-11T10:00:00Z' })
  await later()
  expect(w.text()).toContain('Ready: 3.0 MB. Only you can download it. It is deleted on 11 May 2026')
  expect(w.get('a').attributes()).toMatchObject({ href: '/download/e1', download: '' })
  const asked = getExport.mock.calls.length
  await later()
  expect(getExport).toHaveBeenCalledTimes(asked)
})

it('shows a running one to who comes back, and stops asking when they leave', async () => {
  is({ state: 'running', percent: 5 })
  const w = await open()
  expect(w.text()).toContain('Exporting, 5 %')
  getExport.mockRejectedValueOnce(refused(503))
  await later() // the server does not answer: it is asked again
  await later()
  expect(w.text()).toContain('Exporting, 5 %')
  w.unmount()
  const asked = getExport.mock.calls.length
  await later()
  expect(getExport).toHaveBeenCalledTimes(asked)
})

it.each([
  ['storage_full', 'There is no room left where files are kept'],
  ['internal', 'Nothing in the project is changed.'],
])('says that one failed (%s) and offers to try again', async (errorCode, why) => {
  is({ state: 'failed', errorCode })
  const w = await open()
  expect(w.text()).toContain('Export failed')
  expect(w.text()).toContain(why)
  await press('Try again')
  expect(startExport).toHaveBeenCalledOnce()
})

it('offers a new one when the last was deleted', async () => {
  is({ state: 'expired' })
  const w = await open()
  expect(w.find('a').exists()).toBe(false)
  expect(button('Export')!.disabled).toBe(false)
})

it("tells of another Admin's, and offers the person's own when that is done", async () => {
  is(null, { running: true })
  const w = await open()
  expect(w.get('[role="status"]').text()).toBe('An export is already running')
  expect(button('Export')!.disabled).toBe(true)
  is(null)
  await later()
  expect(w.get('[role="status"]').text()).toBe('')
  expect(button('Export')!.disabled).toBe(false)
})

it('says so when another Admin was first', async () => {
  is(null)
  await open()
  startExport.mockRejectedValue(refused(409, { code: 'export_running' }))
  await press('Export')
  expect(toast.error).toHaveBeenCalledWith('An export is already running')
  startExport.mockRejectedValue(refused(500))
  await press('Export')
  expect(toast.error).toHaveBeenLastCalledWith('Something went wrong. Try again.')
})

it('offers none where the storage is public', async () => {
  is(null, { available: false })
  const w = await open()
  expect(w.text()).toContain('so a project cannot be exported')
  expect(button('Export')).toBeUndefined()
})

it('says when it cannot be read', async () => {
  getExport.mockRejectedValue(refused(503))
  const w = await open()
  expect(w.get('[role="alert"]').text()).toContain('We could not reach Resotone')
  expect(button('Export')).toBeUndefined()
})
