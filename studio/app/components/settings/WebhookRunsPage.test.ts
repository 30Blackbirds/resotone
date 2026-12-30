// Webhooks for a Publisher (US-R333): the last call of each, and Run now.
import { flushPromises } from '@vue/test-utils'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { button, press } from '~/test/manage'
import { stubNuxt, track } from '~/test/nuxt'
import { openPage, resetSettings, role, stubSettings } from '~/test/settings'
import type { WebhookStatus } from '~/utils/webhooks'
import { band, tour } from '../../../test/fake'

const toast = vi.hoisted(() => ({ success: vi.fn(), error: vi.fn() }))
vi.mock('@grundtone/vue', async (real) => ({ ...(await real<object>()), useToast: () => toast }))
stubNuxt()
await stubSettings()
const [BUILD, FEED] = [tour(0).name, band(1).name]
const at = (hoursAgo: number) => new Date(Date.now() - hoursAgo * 3600_000).toISOString()
let hooks: WebhookStatus[]
const webhookStatus = vi.fn(async () => hooks)
const runWebhook = vi.fn(async (_: string): Promise<unknown> => undefined)
vi.stubGlobal('useResonans', () => ({ webhookStatus, runWebhook }))
const Page = (await import('./WebhookRunsPage.vue')).default
const components = { ShellStatusLamp: (await import('~/components/shell/StatusLamp.vue')).default }
const open = () => openPage(Page, components)

beforeEach(() => {
  vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })
  resetSettings()
  vi.clearAllMocks()
  role.value = 'publisher'
  hooks = [
    { id: 'b', name: BUILD, canRun: true, lastCall: { at: at(2), succeeded: true } },
    { id: 'j', name: FEED, canRun: false, lastCall: null },
  ]
})
afterEach(() => vi.useRealTimers())

it('shows each with how the last call went, and Run now where it can be run', async () => {
  const w = await open()
  const rows = w.findAll('tbody tr').map((r) => r.text())
  expect(rows[0]).toContain(BUILD)
  expect(rows[0]).toContain('It worked · 2 hr ago')
  expect(rows[1]).toContain('No calls yet')
  expect(w.findAll('button').map((b) => b.attributes('aria-label'))).toEqual([`Run now: ${BUILD}`])
  expect(w.text()).toContain('Only an Admin or a Developer can change these settings')
})

it.each([
  [true, 'It worked'],
  [false, 'It failed'],
])('starts a build and says how it went (%s)', async (succeeded, says) => {
  const w = await open()
  await press(`Run now: ${BUILD}`)
  expect(runWebhook).toHaveBeenCalledExactlyOnceWith('b')
  expect(toast.success).toHaveBeenCalledWith('Build started')
  expect(track).toHaveBeenCalledWith('webhook.run')
  hooks = [{ ...hooks[0]!, lastCall: { at: at(0), succeeded } }]
  await vi.advanceTimersByTimeAsync(1000)
  await flushPromises()
  expect(w.get('tbody').text()).toContain(says)
  expect(toast.error.mock.calls).toEqual(succeeded ? [] : [[`The call to ${BUILD} failed`]])
})

it('says who can add one, and when the list could not be read', async () => {
  hooks = []
  expect((await open()).text()).toContain('An Admin or a Developer can add one.')
  resetSettings()
  role.value = 'publisher'
  webhookStatus.mockRejectedValueOnce(Object.assign(new Error('down'), { statusCode: 500 }))
  const w = await open()
  expect(w.get('[role="alert"]').text()).toContain('Could not load the webhooks')
  expect(button(`Run now: ${BUILD}`)).toBeUndefined()
})
