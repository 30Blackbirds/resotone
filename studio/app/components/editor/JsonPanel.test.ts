// The JSON of a page (US-R138), in the language being edited (US-R120 AC-3).
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { plugins, resetNuxt, stubNuxt, track } from '~/test/nuxt'
import { band, tour } from '../../../test/fake'

const { toast, download } = vi.hoisted(() => ({ toast: { success: vi.fn(), error: vi.fn() }, download: vi.fn() }))
vi.mock('@grundtone/vue', async (real) => ({ ...(await real<object>()), useToast: () => toast }))
vi.mock('~/utils/editor/json', async (real) => ({ ...(await real<object>()), download }))
stubNuxt()
const HEADLINE: Record<string, string> = { en: tour(0).name, da: band(0).name }
const given = (state: string, locale: string) => ({ id: 'd1', type: 'page', slug: state === 'draft' ? 'releases/new' : 'releases/old', locale, version: 2, status: state, updatedAt: 'x', data: { headline: HEADLINE[locale] } })
const json = vi.fn(async (_id: string, state: string, locale: string) => given(state, locale))
vi.stubGlobal('useResonans', () => ({ editor: { json } }))
const JsonPanel = (await import('./JsonPanel.vue')).default

let w: VueWrapper
async function open(locale = 'en') {
  w = mount(JsonPanel, { props: { documentId: 'd1', slug: 'releases/new', locale, version: 1 }, global: { plugins: [plugins] } })
  await flushPromises()
}
const press = async (name: string) => {
  await w.findAll('button').find((b) => b.text() === name)!.trigger('click')
  await flushPromises()
}
beforeEach(() => {
  resetNuxt()
  json.mockClear()
  toast.success.mockClear()
  toast.error.mockClear()
  download.mockClear()
})

it('is read again in the language that is chosen (US-R120 AC-3, US-R138 AC-2)', async () => {
  await open()
  expect(w.text()).toContain(HEADLINE.en)
  await w.setProps({ locale: 'da' })
  await flushPromises()
  expect(json).toHaveBeenLastCalledWith('d1', 'draft', 'da')
  expect(w.text()).toContain(HEADLINE.da)
  expect(w.text()).not.toContain(HEADLINE.en)
})

it('keeps its indentation, in a box the keyboard can scroll (AC-8)', async () => {
  await open()
  const pre = w.get('pre')
  expect(pre.attributes('tabindex')).toBe('0')
  expect(pre.element.textContent).toContain('\n    "headline": ')
})

it('says it is what the API returns, for the address of the version that is shown (AC-2, AC-6)', async () => {
  await open('da')
  expect(w.text()).toContain('The same JSON the delivery API returns for /releases/new, locale da')
  await press('Published')
  expect(json).toHaveBeenLastCalledWith('d1', 'published', 'da')
  expect(w.text()).toContain('returns for /releases/old, locale da')
})

it('says "Not published yet", with nothing to copy or download (AC-3)', async () => {
  json.mockRejectedValueOnce({ statusCode: 404, data: { code: 'not_published', error: 'Not published yet' } })
  await open()
  expect(w.text()).toContain('Not published yet')
  for (const name of ['Copy', 'Download']) expect(w.findAll('button').find((b) => b.text() === name)!.attributes('disabled')).toBeDefined()
})

it('downloads it under the name of the page, the language and the state (AC-5)', async () => {
  await open('da')
  await press('Published')
  await press('Download')
  const file = 'releases-old.da.published.json'
  expect(download).toHaveBeenCalledWith(file, given('published', 'da'))
  expect(toast.success).toHaveBeenCalledWith(`Downloaded ${file}`)
})

describe('Copy (AC-4)', () => {
  const clipboard = (writeText: (s: string) => Promise<void>) => vi.stubGlobal('navigator', { ...navigator, clipboard: { writeText } })
  it('copies what is shown, and says so', async () => {
    const writeText = vi.fn(async (_: string) => {})
    clipboard(writeText)
    await open()
    await press('Copy')
    expect(writeText.mock.lastCall![0]).toBe(w.get('pre').element.textContent)
    expect(toast.success).toHaveBeenCalledWith('Copied')
  })
  it('says when the browser refuses', async () => {
    clipboard(async () => { throw new Error('denied') })
    await open()
    await press('Copy')
    expect(toast.error).toHaveBeenCalledWith('Could not copy')
  })
})

it('counts that it was seen and downloaded, by the state only', async () => {
  await open()
  await press('Published')
  await press('Download')
  expect(track.mock.calls).toEqual([
    ['document.json_viewed', { state: 'draft' }],
    ['document.json_viewed', { state: 'published' }],
    ['document.json_downloaded', { state: 'published' }],
  ])
})
