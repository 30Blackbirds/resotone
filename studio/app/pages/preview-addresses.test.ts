// Project settings, Preview (US-R311): the named addresses, one Save for the
// page, what is wrong with each, and who may change them.
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h, ref, Suspense } from 'vue'
import type { PreviewAddress } from '~/utils/editor/previewAddress'
import { plugins, resetNuxt, router, stubNuxt, track } from '~/test/nuxt'

stubNuxt()
let role: string | null
vi.stubGlobal('useWorkspace', () => ({ project: ref({ id: 'p1' }), role: ref(role) }))
let stored: PreviewAddress[] | null
let tokensReady: boolean
const answer = (all: PreviewAddress[]) => ({ addresses: all.map((a) => ({ ...a, origin: 'https://site.example' })), tokensReady })
const save = vi.fn(async (all: PreviewAddress[]) => answer((stored = all)))
vi.stubGlobal('useResonans', () => ({
  previewAddresses: async () => (stored ? answer(stored) : Promise.reject(new Error('down'))),
  setPreviewAddresses: save,
}))
vi.stubGlobal('useAsyncData', async (_: unknown, get: () => Promise<unknown>) => ({ data: ref(await get()) }))
const { IN_OVERLAY } = await import('~/composables/useShell')
const { mayLeaveSection, useLeaveQuestion } = await import('~/composables/useLeaveGuard')
const Page = (await import('./preview-addresses.vue')).default

const SITE = { name: 'Production', url: 'https://site.example/api/preview?path={path}&token={token}' }
const LOCAL = { name: 'Local', url: 'http://localhost:3000/preview/{type}/{slug}?token={token}' }
let w: VueWrapper
beforeEach(() => {
  resetNuxt()
  save.mockClear()
  role = 'developer'
  stored = [SITE]
  tokensReady = true
})
afterEach(() => w.unmount())
let asking: ReturnType<typeof useLeaveQuestion>
async function open(inOverlay = true) {
  const Shell = defineComponent({
    setup() {
      asking = useLeaveQuestion()
      return () => h(Suspense, null, { default: () => h(Page) })
    },
  })
  w = mount(Shell, { attachTo: document.body, global: { plugins: [plugins], stubs: { SettingsTabs: true }, provide: { [IN_OVERLAY as symbol]: inOverlay } } })
  await flushPromises()
}
const button = (name: string) => w.findAll('button').find((b) => b.text() === name || b.attributes('aria-label') === name)!
const press = async (name: string) => {
  await button(name).trigger('click')
  await flushPromises()
}
const boxes = (label: string) => w.findAll<HTMLInputElement>(`input[aria-label="${label}"]`)
const type = (label: string, i: number, value: string) => boxes(label)[i]!.setValue(value)
/** What is said of a box: its error or its warning. */
const said = (label: string, i: number) => {
  const id = boxes(label)[i]!.attributes('aria-describedby')
  return id ? document.getElementById(id)!.textContent!.trim() : ''
}

it('shows each address with its name (AC-1)', async () => {
  stored = [SITE, LOCAL]
  await open()
  expect(w.findAll('th').map((x) => x.text())).toEqual(['Name', 'URL', 'Actions'])
  expect(boxes('Name').map((b) => b.element.value)).toEqual(['Production', 'Local'])
  expect(boxes('URL').map((b) => b.element.value)).toEqual([SITE.url, LOCAL.url])
})

it('adds one, and saves the page once (AC-2, AC-6)', async () => {
  await open()
  expect(button('Save').attributes('disabled')).toBeDefined()
  await press('Add preview URL')
  expect(document.activeElement).toBe(boxes('Name')[1]!.element)
  await type('Name', 1, LOCAL.name)
  await type('URL', 1, LOCAL.url)
  expect(save).not.toHaveBeenCalled()
  await press('Save')
  expect(save.mock.calls).toEqual([[[SITE, LOCAL]]])
  expect(w.get('[role="status"]').text()).toBe('Saved')
  expect(button('Save').attributes('disabled')).toBeDefined()
  expect(track).toHaveBeenCalledWith('project.preview_addresses_saved', { addresses: 2 })
})

it('takes one away without asking, since nothing is changed before Save (AC-2)', async () => {
  stored = [SITE, LOCAL]
  await open()
  await press('Remove Production')
  expect(save).not.toHaveBeenCalled()
  expect(document.activeElement).toBe(button('Add preview URL').element)
  await press('Save')
  expect(save).toHaveBeenLastCalledWith([LOCAL])
})

it('says what is wrong at each box, saves nothing, and goes to the first (AC-4, AC-5)', async () => {
  await open()
  await press('Add preview URL')
  await press('Add preview URL')
  await type('Name', 1, 'production')
  await type('URL', 1, 'http://site.example/{slug}?token={token}')
  await type('URL', 2, 'https://site.example/{slug}')
  await press('Save')
  expect(save).not.toHaveBeenCalled()
  expect([said('Name', 0), said('URL', 0)]).toEqual(['', ''])
  expect([said('Name', 1), said('URL', 1)]).toEqual(['Another address has this name', 'Use https. http is for localhost only'])
  expect([said('Name', 2), said('URL', 2)]).toEqual(['Give the address a name', 'Add {token}. The site needs it to show the draft'])
  expect(document.activeElement).toBe(boxes('Name')[1]!.element)
  await type('Name', 1, 'Staging')
  expect(said('Name', 1)).toBe('')
})

it('says at the box what only the server knows', async () => {
  await open()
  save.mockRejectedValueOnce(Object.assign(new Error('400'), { statusCode: 400, data: { code: 'invalid_url', index: 0, error: 'no' } }))
  await type('URL', 0, 'https://{slug}.example/?token={token}')
  await press('Save')
  expect(said('URL', 0)).toBe('This is not an address with a fixed host')
  save.mockRejectedValueOnce(Object.assign(new Error('500'), { statusCode: 500, data: {} }))
  await press('Save')
  expect(w.get('[role="alert"]').text()).not.toBe('')
  expect(boxes('URL')[0]!.element.value).toContain('{slug}.example')
})

it('warns of an address that cannot name the page, and saves it (AC-3)', async () => {
  await open()
  const warning = 'The address has no {path} or {slug}, so the editor cannot open a page'
  expect(said('URL', 0)).toBe('')
  await type('URL', 0, 'https://site.example/?token={token}')
  expect(said('URL', 0)).toBe(warning)
  await press('Save')
  expect(save).toHaveBeenCalledTimes(1)
  expect(said('URL', 0)).toBe(warning)
})

it('says when there is none yet', async () => {
  stored = []
  await open()
  expect(w.text()).toContain('No preview address yet')
  expect(button('Add preview URL').exists()).toBe(true)
})

it('says when the server cannot sign tokens, and when the addresses could not be read', async () => {
  tokensReady = false
  await open()
  expect(w.text()).toContain('RESONANS_PREVIEW_SECRET')
  w.unmount()
  stored = null
  await open()
  expect(w.text()).toContain('Could not load the preview addresses.')
  expect(w.text()).not.toContain('Add preview URL')
})

it.each(['admin', 'developer'])('is changed by a person who is %s', async (who) => {
  role = who
  await open()
  expect(boxes('Name')).toHaveLength(1)
})
it.each(['publisher', 'editor', 'viewer'])('is read by a person who is %s', async (who) => {
  role = who
  await open()
  expect(w.text()).toContain(SITE.url)
  expect(w.find('input').exists()).toBe(false)
  expect(w.findAll('button')).toHaveLength(0)
  expect(w.text()).toContain('Only an Admin or a Developer can change these.')
})

describe('leaving with an address that is not saved', () => {
  it.each([
    ['the window over a page', true, () => router.push({ query: {} }), 'overlay'],
    ['the page of its own', false, () => router.push({ path: '/members' }), 'page'],
  ] as const)('asks first: %s', async (_, inOverlay, leave, what) => {
    if (inOverlay) await router.push({ query: { overlay: 'settings', tab: 'preview' } })
    await open(inOverlay)
    await type('Name', 0, 'Main')
    void leave()
    await flushPromises()
    expect(asking.asking.value).toBe(what)
    asking.settle(false)
    await flushPromises()
    expect(boxes('Name')[0]!.element.value).toBe('Main')
    await type('Name', 0, SITE.name)
    void leave()
    await flushPromises()
    expect(asking.asking.value).toBeNull()
  })

  it('asks before another tab of Project settings takes its place', async () => {
    await open()
    expect(await mayLeaveSection()).toBe(true)
    await type('Name', 0, 'Main')
    const left = mayLeaveSection()
    expect(asking.asking.value).toBe('overlay')
    asking.settle(true)
    expect(await left).toBe(true)
  })
})
