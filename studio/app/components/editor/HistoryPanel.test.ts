// The versions of a page and bringing one back (US-R137). Compare is tested
// with the comparison (ChangesView.test.ts).
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { plugins, resetNuxt, stubNuxt } from '~/test/nuxt'
import type { HistoryEntry } from '~/utils/editor/types'
import { album, person } from '../../../test/fake'

stubNuxt()
const history = vi.fn<(id: string, before: number | undefined, limit: number) => Promise<HistoryEntry[]>>()
vi.stubGlobal('useResonans', () => ({ editor: { history } }))
const HistoryPanel = (await import('./HistoryPanel.vue')).default
const ShellStatusLamp = (await import('../shell/StatusLamp.vue')).default

const entry = (version: number, action: HistoryEntry['action']): HistoryEntry => ({ version, action, title: album(0).title, editor: 'u1', createdAt: '2026-12-01T10:00:00Z' })
let w: VueWrapper
async function open(canEdit = true, shown?: { at: string }) {
  w = mount(HistoryPanel, {
    attachTo: document.body,
    props: { documentId: 'd1', version: 3, status: 'changed', canEdit, members: [{ id: 'u1', name: person(0).name }], shown },
    global: { plugins: [plugins], components: { ShellStatusLamp } },
  })
  await flushPromises()
}
const rows = () => w.findAll('.hp__row')
beforeEach(() => {
  resetNuxt()
  history.mockReset().mockResolvedValue([entry(3, 'saved'), entry(2, 'published'), entry(1, 'created')])
})
afterEach(() => w.unmount())

it('lists what happened, who did it and when, newest first; the newest has its status, the others Restore (AC-1, AC-2)', async () => {
  await open()
  expect(rows().map((r) => r.get('strong').text())).toEqual(['Edited', 'Published', 'Created'])
  expect(rows()[1]!.text()).toContain(person(0).name)
  expect(rows()[1]!.get('time').attributes('datetime')).toBe('2026-12-01T10:00:00Z')
  expect(rows().map((r) => r.findAll('button').map((b) => b.text()))).toEqual([[], ['Restore'], ['Restore']])
  expect(rows()[0]!.text()).toContain('Changed')
  expect(rows()[1]!.text()).not.toContain('Changed')
})

it('says that it reads the versions, and only then that there are none (US-R137 AC-7)', async () => {
  let answered!: (entries: HistoryEntry[]) => void
  history.mockReturnValue(new Promise((r) => (answered = r)))
  await open()
  expect(w.get('[role="status"]').text()).toBe('Loading…')
  expect(w.text()).not.toContain('No history yet')
  answered([])
  await flushPromises()
  expect(w.find('[role="status"]').exists()).toBe(false)
  expect(w.text()).toContain('No history yet')
})

it('asks before it restores, and says that nothing goes live (AC-3)', async () => {
  await open()
  await rows()[2]!.get('button').trigger('click')
  const dialog = document.body.querySelector('[role="dialog"]')!
  expect(dialog.textContent).toContain('Restore version 1?')
  expect(dialog.textContent).toContain('Nothing goes live until you publish.')
  expect(w.emitted('restore')).toBeUndefined()
  ;[...dialog.querySelectorAll('button')].find((b) => b.textContent?.trim() === 'Restore')!.click()
  expect(w.emitted('restore')).toEqual([[1]])
})

it('shows a Viewer the versions without Restore (AC-8)', async () => {
  await open(false)
  expect(rows()).toHaveLength(3)
  expect(w.findAll('button')).toHaveLength(0)
})

it('loads a long history in pages (AC-9)', async () => {
  const page = (from: number) => Array.from({ length: 30 }, (_, i) => entry(from - i, 'saved'))
  history.mockResolvedValueOnce(page(40)).mockResolvedValueOnce([entry(10, 'created')])
  await open()
  await w.findAll('button').find((b) => b.text() === 'Show older')!.trigger('click')
  await flushPromises()
  expect(history).toHaveBeenLastCalledWith('d1', 11, 30)
  expect(rows()).toHaveLength(31)
  expect(w.text()).not.toContain('Show older')
})

it('marks the version that was the newest at a time, however far back it is (US-R343 AC-1)', async () => {
  Element.prototype.scrollIntoView = vi.fn() // jsdom has none
  // A version an hour: 60 of them, the newest first.
  const at = (version: number, minutes = 0) => new Date(Date.UTC(2026, 11, 1, version, minutes)).toISOString()
  history.mockImplementation(async (_id, before = 61, limit) => Array.from({ length: limit }, (_, i) => ({ ...entry(before - 1 - i, 'saved'), createdAt: at(before - 1 - i) })).filter((e) => e.version > 0))
  await open(true, { at: at(12, 30) })
  const on = () => w.findAll('[aria-current="true"]').map((x) => x.attributes('data-version'))
  expect(history).toHaveBeenCalledTimes(2)
  expect(on()).toEqual(['12'])
  expect(document.activeElement).toBe(w.get('[data-version="12"]').element)
  await w.setProps({ shown: { at: at(40) } })
  await flushPromises()
  expect(on()).toEqual(['40'])
  await w.setProps({ compared: 7 })
  expect(on()).toEqual(['7'])
})
