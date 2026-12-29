// The time zone of a project, in Settings (US-R041).
import { mount } from '@vue/test-utils'
import { beforeEach, expect, it } from 'vitest'
import { nextTick } from 'vue'
import { plugins, resetNuxt, stubNuxt } from '~/test/nuxt'

stubNuxt()
const TimeZoneField = (await import('./TimeZoneField.vue')).default
beforeEach(resetNuxt)

const make = (modelValue = '', more = {}) => mount(TimeZoneField, { props: { modelValue, ...more }, global: { plugins: [plugins] }, attachTo: document.body })
type W = ReturnType<typeof make>
const box = (w: W) => w.get<HTMLInputElement>('[role="combobox"]')
const options = (w: W) => w.findAll('[role="option"]').map((o) => o.text())
const chosen = (w: W) => w.emitted('update:modelValue')?.at(-1)

it('is found by its city, with what was typed marked, and chosen with the keyboard', async () => {
  const w = make()
  await box(w).setValue('lis')
  expect(options(w)[0]).toBe('Lisbon Europe/Lisbon')
  expect(w.get('[role="option"] mark').text()).toBe('Lis')
  expect(box(w).attributes('aria-activedescendant')).toBe(w.get('[role="option"]').attributes('id'))
  await box(w).trigger('keydown', { key: 'Enter' })
  expect(chosen(w)).toEqual(['Europe/Lisbon'])
  expect(w.find('[role="listbox"]').exists()).toBe(false)
})

it('marks the name when opened by hand, so typing replaces it, and never what is being typed', async () => {
  const w = make('Europe/Lisbon')
  await box(w).trigger('click')
  await nextTick()
  const marked = () => box(w).element.value.slice(box(w).element.selectionStart!, box(w).element.selectionEnd!)
  expect(marked()).toBe('Lisbon')
  await box(w).trigger('blur')
  await box(w).setValue('t')
  await nextTick()
  expect(marked()).toBe('')
})

it('opens on the one that is chosen, and the arrows go on from there', async () => {
  const w = make('Europe/Lisbon')
  expect(box(w).element.value).toBe('Lisbon')
  expect(w.text()).toContain('Europe/Lisbon')
  await box(w).trigger('keydown', { key: 'ArrowDown' })
  expect(w.get('[aria-selected="true"]').text()).toBe('Lisbon Europe/Lisbon')
  await box(w).trigger('keydown', { key: 'ArrowUp' })
  await box(w).trigger('keydown', { key: 'Enter' })
  expect(chosen(w)![0]).not.toBe('Europe/Lisbon')
})

it('Escape and leaving keep what was chosen; only the list closes', async () => {
  const w = make('Europe/Lisbon')
  await box(w).setValue('tok')
  await box(w).trigger('keydown', { key: 'Escape' })
  expect(box(w).element.value).toBe('Lisbon')
  await box(w).setValue('tok')
  await box(w).trigger('blur')
  expect(chosen(w)).toBeUndefined()
  expect(w.find('[role="listbox"]').exists()).toBe(false)
})

it('is taken away with its button, or by emptying the box', async () => {
  const w = make('Europe/Lisbon')
  await w.get('[aria-label="Clear the time zone"]').trigger('click')
  expect(chosen(w)).toEqual([''])
  const other = make('Europe/Lisbon')
  await box(other).setValue('')
  await box(other).trigger('blur')
  expect(chosen(other)).toEqual([''])
})

it('says when no city is called that, and what the server said', async () => {
  const w = make('', { errorText: 'The server does not know this time zone.' })
  expect(box(w).attributes('aria-invalid')).toBe('true')
  expect(w.text()).toContain('The server does not know this time zone.')
  await box(w).setValue('atlantis')
  expect(w.get('[role="status"]').text()).toContain('No time zone is called "atlantis"')
})

it('cannot be changed by those who may only look', () => {
  const w = make('Europe/Lisbon', { disabled: true })
  expect(box(w).element.disabled).toBe(true)
  expect(w.find('[aria-label="Clear the time zone"]').exists()).toBe(false)
})
