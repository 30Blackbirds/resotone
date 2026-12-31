// Activity > Usage (US-R347): the figures, what they are held against, the
// chart, and what is said of what was not counted.
import { flushPromises, mount } from '@vue/test-utils'
import { downloadBlob } from '@grundtone/utils'
import { GTBarChart } from '@grundtone/vue'
import { beforeEach, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { formatDate } from '~/composables/useT'
import { da } from '~/i18n/da'
import { plugins, resetNuxt, stubNuxt, t, track } from '~/test/nuxt'
import type { Usage, UsagePeriod } from '~/utils/activity/usage'

const toast = { success: vi.fn(), error: vi.fn() }
vi.mock('@grundtone/vue', async (real) => ({ ...(await real<object>()), useToast: () => toast }))
vi.mock('@grundtone/utils', async (real) => ({ ...(await real<object>()), downloadBlob: vi.fn() }))
stubNuxt()
const locale = ref('en')
vi.stubGlobal('useT', () => ({ locale, date: formatDate, t: (key: string, params?: Record<string, string | number>) => t(locale.value === 'da' ? da[key]! : key, params) }))
const read = vi.fn<(p: UsagePeriod) => Promise<Usage>>()
const file = new Blob(['date'])
const exportUsage = vi.fn(async (_p: UsagePeriod) => file)
vi.stubGlobal('useResonans', () => ({ editor: { usage: read, exportUsage } }))
const ProjectUsage = (await import('./ProjectUsage.vue')).default

const GB = 1024 ** 3
const days = (n: number, month = '2026-12') =>
  Array.from({ length: n }, (_, i) => ({ date: `${month}-${String(i + 1).padStart(2, '0')}`, requests: 1000 + i, traffic: GB * (i + 1), storage: 1.2 * GB }))
const usage = (over: Partial<Usage> = {}): Usage => ({
  period: 'this_month', from: '2026-12-01', to: '2026-12-18', compared: { from: '2026-11-01', to: '2026-11-18' }, countedFrom: '2026-01-01', files: 169, unit: 'day',
  requests: { total: 41_280, before: 36_857 }, traffic: { total: 7.5 * GB, before: 7.8 * GB }, storage: { total: 1.2 * GB, before: 1.2 * GB - 23 * 1024 ** 2 },
  values: days(18), ...over,
})
async function show(over: Partial<Usage> = {}) {
  read.mockResolvedValue(usage(over))
  const w = mount(ProjectUsage, { attachTo: document.body, global: { plugins: [plugins] } })
  await flushPromises()
  return w
}
type Shown = Awaited<ReturnType<typeof show>>
const tiles = (w: Shown) => w.findAll('.pu__tile').map((x) => x.findAll('span').map((s) => s.text()))
const press = async (w: Shown, name: string) => {
  await w.findAll('button').find((b) => b.text().startsWith(name))!.trigger('click')
  await flushPromises()
}
const chart = (w: Shown) => w.getComponent(GTBarChart).props()
beforeEach(() => {
  resetNuxt()
  vi.clearAllMocks()
  locale.value = 'en'
  document.body.innerHTML = ''
})

it('has the three figures, each with the change since the month before (US-R347 AC-2, AC-3)', async () => {
  const w = await show()
  expect(read).toHaveBeenCalledExactlyOnceWith('this_month')
  expect(track).toHaveBeenCalledWith('usage.viewed')
  expect(w.get('.pu__period').text()).toBe('December 2026 so far')
  expect(tiles(w)).toEqual([
    ['API requests', '41,280', '+12% vs November'],
    ['Delivery traffic', '7.5 GB', '-4% vs November'],
    ['Media storage', '1.2 GB', '169 files, +23 MB vs November'],
  ])
})

it('says it in Danish, with Danish numbers (US-R347 AC-3)', async () => {
  locale.value = 'da'
  const w = await show()
  expect(w.get('.pu__period').text()).toBe('december 2026 indtil nu')
  expect(tiles(w)[0]).toEqual(['API-kald', '41.280', '+12\u00a0% i forhold til november'])
  expect(tiles(w)[1]![1]).toMatch(/^7,5\sGB$/)
})

it('has no percentage with nothing before (US-R347 AC-3)', async () => {
  const w = await show({ requests: { total: 5, before: null }, traffic: { total: 5, before: 0 }, storage: { total: 5, before: null }, files: 1 })
  expect(tiles(w).map((x) => x[2])).toEqual(['', '', '1 file'])
  expect(tiles(await show({ storage: { total: 100, before: 250 } }))[2]![2]).toBe('169 files, −150 B vs November')
})

it('shows the chosen figure per day, with today marked and the value on focus (US-R347 AC-4)', async () => {
  const w = await show()
  expect(w.get('h3').text()).toBe('API requests per day')
  expect(chart(w)).toMatchObject({ marked: 17, label: 'API requests per day' })
  expect(chart(w).items.at(-1)).toEqual({ label: '18 December', value: 1017, tick: '18/12' })
  await w.get('[role="slider"]').trigger('focus')
  expect(w.get('.gt-bar-chart__tooltip').text()).toBe('1,017 18 December')
  await press(w, 'Media storage')
  expect(w.findAll('.pu__tile').map((x) => x.attributes('aria-pressed'))).toEqual(['false', 'false', 'true'])
  expect(w.get('h3').text()).toBe('Media storage per day')
  // The axis has whole gigabytes.
  expect(chart(w).items[0]!.value).toBeCloseTo(1.2)
  expect(chart(w).formatValue!(2)).toBe('2.0 GB')
  expect(read).toHaveBeenCalledOnce()
})

it('reads the period that is chosen, and drops a slow answer to the one before (US-R347 AC-5)', async () => {
  const w = await show()
  let slow!: (u: Usage) => void
  read.mockReturnValueOnce(new Promise((resolve) => (slow = resolve)))
  await w.get('select').setValue('last_12_months')
  expect(w.get('.pu__period').text()).toBe('Loading…')
  expect(w.findComponent(GTBarChart).exists()).toBe(false)
  read.mockResolvedValue(usage({ period: 'last_month', from: '2026-11-01', to: '2026-11-30', compared: { from: '2026-10-01', to: '2026-10-31' }, values: days(30, '2026-11') }))
  await w.get('select').setValue('last_month')
  await flushPromises()
  slow(usage())
  await flushPromises()
  expect(read).toHaveBeenLastCalledWith('last_month')
  expect(w.get('.pu__period').text()).toBe('November 2026')
  // Today's number of files says nothing of November.
  expect(tiles(w)[2]![2]).toBe('+23 MB vs October')
  expect(chart(w).marked).toBeUndefined()
})

it('has a bar for each month of the last twelve (US-R347 AC-4, AC-5)', async () => {
  const values = Array.from({ length: 12 }, (_, i) => ({ date: `2026-${String(i + 1).padStart(2, '0')}-01`, requests: i, traffic: i, storage: i }))
  const w = await show({ period: 'last_12_months', from: '2026-01-01', compared: { from: '2025-01-01', to: '2025-12-18' }, countedFrom: '2024-12-01', unit: 'month', values })
  expect(w.get('.pu__period').text()).toMatch(/^January\s–\sDecember 2026 so far$/)
  expect(tiles(w)[0]![2]).toBe('+12% vs the 12 months before')
  expect(w.get('h3').text()).toBe('API requests per month')
  expect(chart(w).items.at(-1)).toEqual({ label: 'December 2026', value: 11, tick: 'Dec' })
  expect(chart(w).marked).toBe(11)
})

it('saves the chosen period as usage.csv, and says when it could not (US-R347 AC-6)', async () => {
  const w = await show()
  await w.get('select').setValue('last_month')
  await press(w, 'Export')
  expect(exportUsage).toHaveBeenCalledWith('last_month')
  expect(downloadBlob).toHaveBeenCalledWith(file, 'usage.csv')
  exportUsage.mockRejectedValueOnce(new Error('down'))
  await press(w, 'Export')
  expect(toast.error).toHaveBeenCalledWith(expect.stringContaining('Export failed'))
})

it('says who counted and what traffic is not, and nothing of a limit (US-R347 AC-7)', async () => {
  const note = (await show()).get('.pu__note').text()
  expect(note).toContain('Counted by this installation.')
  expect(note).toContain('Files from a CDN or a file store are not in it.')
  expect(note).not.toMatch(/began|limit/)
})

it('has 0 and an empty chart before anything is used (US-R347 AC-13)', async () => {
  const none = { total: 0, before: null }
  const w = await show({ requests: none, traffic: none, storage: none, files: 0, values: [{ date: '2026-12-18', requests: 0, traffic: 0, storage: 0 }] })
  expect(tiles(w)).toEqual([['API requests', '0', ''], ['Delivery traffic', '0 B', ''], ['Media storage', '0 B', '0 files']])
  expect(w.getComponent(GTBarChart).text()).toContain('Nothing used yet')
})

it('says from which day it was counted, and never 0 for a day before it (US-R347 AC-13)', async () => {
  const values = days(18).map((d, i) => (i < 16 ? { ...d, requests: null, traffic: null, storage: null } : d))
  let w = await show({ countedFrom: '2026-12-17', requests: { total: 2, before: null }, values })
  expect(w.get('.pu__note').text()).toContain('The counting began on 17 December 2026.')
  expect(chart(w).items.map((x) => x.label)).toEqual(['17 December', '18 December'])
  const not = { total: null, before: null }
  w = await show({ period: 'last_month', from: '2026-11-01', to: '2026-11-30', countedFrom: '2026-12-17', requests: not, traffic: not, storage: not, values: values.slice(0, 16) })
  expect(tiles(w)[0]).toEqual(['API requests', '–', 'Not counted'])
  expect(w.getComponent(GTBarChart).text()).toContain('Not counted')
})

it('says that it could not load, and tries again (US-R347)', async () => {
  read.mockRejectedValueOnce(new Error('down'))
  const w = mount(ProjectUsage, { attachTo: document.body, global: { plugins: [plugins] } })
  expect(w.text()).toContain('Loading…')
  await flushPromises()
  expect(w.get('[role="alert"]').text()).toContain('Could not load usage')
  expect(w.find('.pu__tile').exists()).toBe(false)
  read.mockResolvedValue(usage())
  await press(w, 'Try again')
  expect(tiles(w)).toHaveLength(3)
})
