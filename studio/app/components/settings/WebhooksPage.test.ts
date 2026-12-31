// Project settings, Webhooks (US-R330 to US-R335): the list with the last call,
// adding and changing, the secret that is shown once, and calls by hand.
import { flushPromises, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { button, dialogText, field, press, submit, type } from '~/test/manage'
import { stubNuxt, track } from '~/test/nuxt'
import { openPage, resetSettings, stubSettings } from '~/test/settings'
import type { toInput, WebhookCall, WebhookTarget } from '~/utils/webhooks'
import { band, tour } from '../../../test/fake'

const toast = vi.hoisted(() => ({ success: vi.fn(), error: vi.fn() }))
vi.mock('@grundtone/vue', async (real) => ({ ...(await real<object>()), useToast: () => toast }))
stubNuxt()
await stubSettings()
const BUILD = tour(0).name
const FEED = band(1).name
const HOOK = 'https://build.example.org/deploy/abc123'
const SECRET = 'whsec_made_for_the_test'
const target = (id: string, more: Partial<WebhookTarget> = {}): WebhookTarget => ({
  id, name: BUILD, url: HOOK, enabled: true, events: ['published', 'unpublished'], contentTypes: [], bodyMode: 'empty',
  hasSecret: false, secretHint: '', headerName: '', headerHint: '', lastCall: null, createdAt: '2026-01-01T00:00:00Z', updatedAt: '2026-01-01T00:00:00Z', ...more,
})
const json = (more: Partial<WebhookTarget> = {}) => target('j', { name: FEED, bodyMode: 'json', hasSecret: true, secretHint: '…wxyz', ...more })
const call = (state: WebhookCall['state'], status: number | null, more: Partial<WebhookCall> = {}): WebhookCall => ({ at: new Date(Date.now() - 2 * 3600_000).toISOString(), state, status, attempts: 1, ...more })

let hooks: WebhookTarget[]
let canStoreSecrets: boolean
let maxWebhooks: number
const refused = (statusCode: number, data: object = {}) => Object.assign(new Error('refused'), { statusCode, status: statusCode, data })
const api = {
  listWebhooks: vi.fn(async () => ({ webhooks: hooks, events: ['published', 'unpublished', 'deleted', 'draft_saved'], canStoreSecrets, maxWebhooks })),
  getSettings: vi.fn(async () => ({ enabledTypes: [], allTypes: ['page', 'post'] })),
  createWebhook: vi.fn(async (b: ReturnType<typeof toInput>) => {
    const w = target('new', { ...b, hasSecret: b.bodyMode === 'json' } as Partial<WebhookTarget>)
    hooks = [...hooks, w]
    return { ...w, ...(b.bodyMode === 'json' && { secret: SECRET }) }
  }),
  updateWebhook: vi.fn(async (id: string, b: ReturnType<typeof toInput>) => {
    hooks = hooks.map((w) => (w.id === id ? ({ ...w, ...b } as WebhookTarget) : w))
    return hooks.find((w) => w.id === id)!
  }),
  deleteWebhook: vi.fn(async (id: string) => void (hooks = hooks.filter((w) => w.id !== id))),
  renewWebhookSecret: vi.fn(async () => ({ ...json(), secret: SECRET })),
  runWebhook: vi.fn(async () => ({})),
  retryWebhook: vi.fn(async () => ({})),
  testWebhook: vi.fn(async () => ({})),
  listWebhookDeliveries: vi.fn(async () => [] as object[]),
}
vi.stubGlobal('useResonans', () => api)
const { useShell } = await import('~/composables/useShell')
const Page = (await import('./WebhooksPage.vue')).default
const components = { ShellStatusLamp: (await import('~/components/shell/StatusLamp.vue')).default }

let w: VueWrapper
const open = async () => (w = await openPage(Page, components))
const cells = (i: number) => w.findAll('tbody tr')[i]!.findAll('td').map((c) => c.text())
async function more(name: string, item: string) {
  await press(`More for ${name}`)
  const el = [...document.body.querySelectorAll<HTMLElement>('[role="menuitem"]')].find((x) => x.textContent!.trim() === item)
  if (!el) throw new Error(`no ${item} in the menu`)
  el.click()
  await flushPromises()
}
const items = async (name: string) => {
  await press(`More for ${name}`)
  return [...document.body.querySelectorAll('[role="menuitem"]')].map((x) => x.textContent!.trim())
}
const check = async (name: string) => {
  document.querySelector<HTMLInputElement>(`input[name="${name}"]`)!.click()
  await flushPromises()
}
beforeEach(() => {
  vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })
  resetSettings()
  vi.clearAllMocks()
  hooks = [target('b')]
  canStoreSecrets = true
  maxWebhooks = 20
})
afterEach(() => vi.useRealTimers())

it('US-R330, US-R333: lists each with its kind, events and last call, and never its whole address', async () => {
  hooks = [
    target('b', { lastCall: call('succeeded', 200) }),
    json({ lastCall: call('failed', 503, { attempts: 4 }) }),
    target('c', { name: 'c' }),
    target('d', { name: 'd', enabled: false, lastCall: call('failed', 502) }),
    json({ id: 'e', name: 'e', hasSecret: false, lastCall: call('pending', null) }),
  ]
  await open()
  expect(cells(0).slice(1, 4)).toEqual(['Build hook', 'Published, unpublished', expect.stringMatching(/^200 · 2 hr\.? ago/)])
  expect(cells(1)[1]).toBe('Signed JSON Secret set')
  expect(cells(1)[3]).toMatch(/^503 · 2 hr\.? ago · 4 tries/)
  expect(cells(2)[3]).toBe('No calls yet')
  expect(cells(3)[3]).toBe('Off')
  expect(cells(4)[1]).toBe('Signed JSON Not signed')
  expect(cells(4)[3]).toMatch(/^No answer · .* · trying again/)
  expect(w.find('.rz-lamp--published').exists()).toBe(true)
  expect(w.findAll('.rz-lamp--failed')).toHaveLength(2)
  expect(w.text()).toContain('build.example.org')
  expect(w.html()).not.toContain('abc123')
  expect(w.html()).not.toContain('…wxyz')
  expect(w.text()).toContain('Publishing several pages within a minute starts one build, not one per page')
})

it('US-R330: adds a build hook with the usual events on', async () => {
  hooks = []
  await open()
  expect(w.text()).toContain('No webhooks yet')
  await press('Add webhook')
  expect(dialogText()).toContain('In Vercel: Project settings, Git, Deploy Hooks')
  await type('Name', BUILD)
  await type('URL', HOOK)
  await submit()
  expect(api.createWebhook).toHaveBeenCalledExactlyOnceWith({ name: BUILD, url: HOOK, enabled: true, events: ['published', 'unpublished'], contentTypes: [], bodyMode: 'empty', headerName: '' })
  expect(toast.success).toHaveBeenCalledWith('Webhook added')
  expect(track).toHaveBeenCalledWith('webhook.created', { kind: 'empty' })
  expect(cells(0)[1]).toBe('Build hook')
  expect(document.body.textContent).not.toContain('You cannot see this again')
})

it('US-R330: says at the field what is wrong, and adds nothing', async () => {
  await open()
  await press('Add webhook')
  await type('URL', 'ftp://example.test/hook')
  await check('event-published')
  await check('event-unpublished')
  await submit()
  for (const why of ['Name is required', 'Use an https address', 'Choose at least one event']) expect(dialogText()).toContain(why)
  expect(document.activeElement).toBe(field('Name'))
  expect(api.createWebhook).not.toHaveBeenCalled()
  // What only the server knows is said at its field too.
  await type('Name', BUILD)
  await type('URL', 'http://build.example.org')
  await check('event-deleted')
  api.createWebhook.mockRejectedValueOnce(refused(400, { error: 'url must be https' }))
  await submit()
  expect(document.activeElement).toBe(field('URL'))
  api.createWebhook.mockRejectedValueOnce(refused(409, { error: 'this tenant has the maximum number of webhooks' }))
  await submit()
  expect(document.querySelector('[role="dialog"] [role="alert"]')?.textContent).toContain('maximum')
})

it('US-R331: shows the secret of a Signed JSON webhook once', async () => {
  await open()
  await press('Add webhook')
  await type('Kind', 'json')
  expect(dialogText()).not.toMatch(/secret\s*\(/i)
  await type('Name', FEED)
  await type('URL', HOOK)
  await submit()
  expect(dialogText()).toContain('You cannot see this again')
  expect(dialogText()).toContain(SECRET)
  await press('Done')
  expect(document.body.innerHTML).not.toContain(SECRET)
  expect(cells(1)[1]).toBe('Signed JSON Secret set')
})

it('US-R331: makes a new secret after a question', async () => {
  hooks = [json()]
  await open()
  await more(FEED, 'New secret')
  expect(dialogText()).toContain('The old secret stops working at once.')
  expect(api.renewWebhookSecret).not.toHaveBeenCalled()
  await press('Make a new secret')
  expect(api.renewWebhookSecret).toHaveBeenCalledWith('j')
  expect(dialogText()).toContain(SECRET)
  expect(JSON.stringify(track.mock.calls)).not.toContain(SECRET)
})

it('adds only build hooks where the server has no key for secrets', async () => {
  canStoreSecrets = false
  hooks = [json()]
  await open()
  expect(await items(FEED)).not.toContain('New secret')
  await press('Add webhook')
  expect([...document.querySelectorAll<HTMLOptionElement>('select[name="webhook-kind"] option')].filter((o) => o.value && !o.disabled).map((o) => o.value)).toEqual(['empty'])
  expect(dialogText()).toContain('RESONANS_WEBHOOK_KEY')
})

it('US-R332: changes one, whose kind stays', async () => {
  await open()
  await more(BUILD, 'Edit')
  expect(field('Kind').disabled).toBe(true)
  expect(field('URL').value).toBe(HOOK)
  await type('URL', 'https://build.example.org/deploy/next')
  await submit()
  expect(api.updateWebhook).toHaveBeenCalledExactlyOnceWith('b', expect.objectContaining({ url: 'https://build.example.org/deploy/next', bodyMode: 'empty' }))
  expect(toast.success).toHaveBeenCalledWith('Webhook saved')
})

it('wants the value of the extra header again when the address goes to another host', async () => {
  hooks = [target('b', { headerName: 'Authorization', headerHint: '…9876' })]
  await open()
  await more(BUILD, 'Edit')
  expect(dialogText()).toContain('Stored …9876. Leave empty to keep it.')
  await type('URL', 'https://build.example.org/other')
  expect(dialogText()).toContain('Leave empty to keep it.')
  await type('URL', 'https://other.example.org/deploy')
  expect(dialogText()).toContain('Write the value again')
  await submit()
  expect(api.updateWebhook).not.toHaveBeenCalled()
  expect(document.activeElement).toBe(field('Extra header value'))
  await type('Extra header value', 'Bearer next')
  await submit()
  expect(api.updateWebhook).toHaveBeenCalledWith('b', expect.objectContaining({ headerName: 'Authorization', headerValue: 'Bearer next' }))
})

it('US-R332: switches one off and on', async () => {
  await open()
  await more(BUILD, 'Disable')
  expect(api.updateWebhook).toHaveBeenCalledWith('b', expect.objectContaining({ enabled: false }))
  expect(cells(0)[3]).toBe('Off')
  expect(button(`Run now: ${BUILD}`)).toBeUndefined()
  await more(BUILD, 'Enable')
  expect(cells(0)[3]).toBe('No calls yet')
})

it('US-R332: deletes one after a question that names it', async () => {
  await open()
  await more(BUILD, 'Delete')
  expect(dialogText()).toContain(`Delete ${BUILD}?`)
  expect(dialogText()).toContain('Its calls stop at once')
  await press('Cancel')
  expect(api.deleteWebhook).not.toHaveBeenCalled()
  await more(BUILD, 'Delete')
  await press('Delete')
  expect(api.deleteWebhook).toHaveBeenCalledWith('b')
  expect(toast.success).toHaveBeenCalledWith('Webhook deleted')
  expect(w.text()).toContain('No webhooks yet')
})

it('US-R333: runs a build now, and says how it went when there is an answer', async () => {
  await open()
  await press(`Run now: ${BUILD}`)
  expect(api.runWebhook).toHaveBeenCalledWith('b')
  expect(toast.success).toHaveBeenCalledWith('Build started')
  await vi.advanceTimersByTimeAsync(1000)
  expect(cells(0)[3]).toBe('No calls yet')
  hooks = [target('b', { lastCall: call('failed', 502) })]
  await vi.advanceTimersByTimeAsync(1000)
  expect(cells(0)[3]).toMatch(/^502/)
  expect(toast.error).toHaveBeenCalledExactlyOnceWith(`${BUILD} answered 502`)
  const reads = api.listWebhooks.mock.calls.length
  await vi.advanceTimersByTimeAsync(20_000)
  expect(api.listWebhooks).toHaveBeenCalledTimes(reads)
})

it('US-R333: says why a build was not started, and has no Run now for Signed JSON', async () => {
  hooks = [target('b'), json()]
  await open()
  expect(button(`Run now: ${FEED}`)).toBeUndefined()
  api.runWebhook.mockRejectedValueOnce(refused(429, { code: 'too_soon', error: 'A call was sent a moment ago. Wait a little' }))
  await press(`Run now: ${BUILD}`)
  expect(toast.success).not.toHaveBeenCalled()
  expect(toast.error).toHaveBeenCalledWith('A call was sent a moment ago. Wait a little')
})

it('US-R334: sends a failed call again, and offers that only then', async () => {
  await open()
  expect(await items(BUILD)).not.toContain('Retry')
  resetSettings()
  hooks = [target('b', { lastCall: call('failed', 502) })]
  await open()
  await more(BUILD, 'Retry')
  expect(api.retryWebhook).toHaveBeenCalledWith('b')
  expect(toast.success).toHaveBeenCalledWith('Build hook sent again')
  hooks = [target('b', { lastCall: call('succeeded', 200, { at: new Date().toISOString() }) })]
  await vi.advanceTimersByTimeAsync(1000)
  expect(cells(0)[3]).toMatch(/^200/)
  expect(toast.error).not.toHaveBeenCalled()
})

it('sends a test to one that is no build hook', async () => {
  hooks = [target('b'), json()]
  await open()
  expect(await items(BUILD)).not.toContain('Send a test')
  await press(`More for ${BUILD}`)
  await more(FEED, 'Send a test')
  expect(api.testWebhook).toHaveBeenCalledWith('j')
  expect(toast.success).toHaveBeenCalledWith('Test sent')
})

it('shows the last calls of one, and that several changes went in one', async () => {
  const event = { type: 'published', contentType: 'page', slug: 'home', occurredAt: '2026-01-01T10:00:00Z' }
  api.listWebhookDeliveries.mockResolvedValueOnce([
    { id: '1', event, state: 'succeeded', attempts: 1, changes: 3, lastStatus: 200, lastError: '' },
    { id: '2', event, state: 'failed', attempts: 5, changes: 1, lastStatus: null, lastError: 'timeout' },
  ])
  await open()
  await more(BUILD, 'Show calls')
  expect(dialogText()).toContain('3 changes')
  expect(dialogText()).toContain('page home')
  expect(dialogText()).toContain('timeout')
  api.listWebhookDeliveries.mockRejectedValueOnce(refused(500))
  await press('Refresh')
  expect(document.querySelector('[role="dialog"] [role="alert"]')).not.toBeNull()
})

it('has no way to add one when the project is full', async () => {
  maxWebhooks = 1
  await open()
  expect(button('Add webhook')).toBeUndefined()
  expect(w.text()).toContain('as many webhooks as it can have')
})

it('says when the webhooks could not be read', async () => {
  api.listWebhooks.mockRejectedValueOnce(refused(500))
  expect((await open()).get('[role="alert"]').text()).toContain('Could not load the webhooks')
})

it('opens the dialog when Getting started asked for it, once, and not at the limit (US-R301)', async () => {
  const shell = useShell()
  shell.newWebhook.value = true
  await open()
  expect(dialogText()).toContain('Add webhook')
  expect(shell.newWebhook.value).toBe(false)
  document.body.innerHTML = ''
  maxWebhooks = 1
  shell.newWebhook.value = true
  await open()
  expect(shell.newWebhook.value).toBe(false)
  expect(document.querySelector('.gt-modal')).toBeNull()
})
