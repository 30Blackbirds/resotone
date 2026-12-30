// An Option field whose list is longer than what is read of it at once
// (US-R254): its choices are searched for, and the ones chosen are found.
import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import type { Field } from '~/composables/useResonans'
import type { ListEntry } from '~/composables/useLists'
import { plugins, resetNuxt, stubNuxt } from '~/test/nuxt'
import { venue } from '../../../test/fake'

stubNuxt()
const slug = (i: number) => venue(i).name.toLowerCase().replaceAll(/\W+/g, '-')
let store: ListEntry[] = []
const entries = vi.fn(async (_l: string, q: { search?: string; limit: number }) => {
  const found = store.filter((e) => e.value.includes(q.search ?? '') || Object.values(e.names).some((n) => n.toLowerCase().includes((q.search ?? '').toLowerCase())))
  return { entries: found.slice(0, q.limit), total: found.length }
})
vi.mock('~/composables/useLists', async (real) => ({ ...(await real<object>()), useLists: () => ({ entries }) }))
vi.mock('~/composables/useContentLanguages', () => ({ useContentLanguages: () => ({ main: ref('en') }) }))
vi.stubGlobal('useChoices', (await import('~/composables/useChoices')).useChoices)
const OptionField = (await import('./OptionField.vue')).default

async function show(modelValue: unknown, field: Partial<Field> = {}) {
  const w = mount(OptionField, { props: { field: { name: 'venue', type: 'enum', list: 'venues', ...field }, modelValue, labelledBy: 'l' }, global: { plugins: [plugins] }, attachTo: document.body })
  await flushPromises()
  return w
}
type Shown = Awaited<ReturnType<typeof show>>
const box = (w: Shown) => w.get<HTMLInputElement>('[role=combobox]')
const options = (w: Shown) => w.findAll('[role=option]').map((o) => o.text())
const said = (w: Shown) => w.get('[role=status]').text()
async function search(w: Shown, text: string) {
  vi.useFakeTimers()
  await box(w).setValue(text)
  await vi.advanceTimersByTimeAsync(200)
  vi.useRealTimers()
  await flushPromises()
}

beforeEach(() => {
  resetNuxt()
  document.body.innerHTML = ''
  entries.mockClear()
  store = [...Array.from({ length: 600 }, (_, i) => ({ value: `hall-${i}`, names: { en: `Hall ${i}` }, position: i })), { value: slug(0), names: { en: venue(0).name }, position: 600 }]
})

describe('a list with more than 500 values', () => {
  it('shows the name of the one that is chosen, also when it is far down the list', async () => {
    const w = await show(slug(0))
    expect(box(w).element.value).toBe(venue(0).name)
    expect(box(w).attributes('aria-invalid')).toBeUndefined()
    expect(w.find('select').exists()).toBe(false)
    w.unmount()
  })

  it('finds a value by its name, and chooses it with the keyboard', async () => {
    const w = await show(undefined)
    await box(w).trigger('click')
    await flushPromises()
    expect(options(w)).toHaveLength(20)
    expect(said(w)).toBe('The first 20 of 601. Write more to find others.')
    await search(w, venue(0).name.slice(0, 4).toUpperCase())
    expect(options(w)).toEqual([`${venue(0).name} ${slug(0)}`])
    await box(w).trigger('keydown', { key: 'Enter' })
    expect(w.emitted('update:modelValue')).toEqual([[slug(0)]])
    expect(options(w)).toEqual([])
    w.unmount()
  })

  it('takes the choice away, and leaves it when the search is left', async () => {
    const w = await show(slug(0))
    await search(w, 'hall-1')
    await box(w).trigger('keydown', { key: 'Escape' })
    expect(box(w).element.value).toBe(venue(0).name)
    await search(w, 'hall-1')
    await box(w).trigger('blur')
    expect(w.emitted('update:modelValue')).toBeUndefined()
    await w.get('button[aria-label="Clear the choice"]').trigger('click')
    expect(w.emitted('update:modelValue')).toEqual([[undefined]])
    w.unmount()
  })

  it('adds and takes away several', async () => {
    const w = await show(['hall-1', slug(0)], { multiple: true })
    expect(w.findAll('.gt-tag').map((x) => x.text())).toEqual(['Hall 1', venue(0).name].map((name) => expect.stringContaining(name)))
    await search(w, 'hall-599')
    await w.get('[role=option]').trigger('click')
    expect(w.emitted('update:modelValue')).toEqual([[['hall-1', slug(0), 'hall-599']]])
    await w.get('button[aria-label="Remove Hall 1"]').trigger('click')
    expect(w.emitted('update:modelValue')!.at(-1)).toEqual([[slug(0)]])
    w.unmount()
  })

  it('US-R255 AC-2: says that a value was deleted from the list, and only then', async () => {
    const w = await show('gone-hall')
    expect(box(w).element.value).toBe('gone-hall (no longer a choice)')
    expect(box(w).attributes('aria-invalid')).toBe('true')
    w.unmount()
    entries.mockImplementationOnce(entries.getMockImplementation()!).mockRejectedValueOnce(new Error('down'))
    const unsure = await show('gone-hall')
    expect(box(unsure).element.value).toBe('gone-hall')
    unsure.unmount()
  })

  it('says when nothing is found and when the search failed', async () => {
    const w = await show(undefined)
    await search(w, 'xyz')
    expect(said(w)).toBe('No choice is called “xyz”')
    entries.mockRejectedValueOnce(new Error('down'))
    await search(w, 'hall')
    expect(w.get('[role=alert]').text()).toContain('The search failed.')
    await w.get('[role=alert] button').trigger('click')
    await flushPromises()
    expect(options(w)).toHaveLength(20)
    w.unmount()
  })
})

it('is a drop-down with the whole list when that is short, and marks a deleted value', async () => {
  store = store.slice(0, 2)
  const w = await show('gone-hall')
  expect(w.findAll('option').map((o) => o.text())).toEqual(['—', 'Hall 0', 'Hall 1', 'gone-hall (no longer a choice)'])
  expect(w.get('select').attributes('aria-invalid')).toBe('true')
  w.unmount()
})
