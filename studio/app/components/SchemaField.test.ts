// A Yes or no field (US-R226): a tick box, or two choices when it has to be
// answered. The other types are tested where they are used.
import { mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { plugins, resetNuxt, stubNuxt } from '~/test/nuxt'
import type { Field } from '~/composables/useResonans'
import { COMPONENT_EDITOR } from '~/composables/useComponentEditor'
import { MARK_EMPTY } from '~/utils/components'

stubNuxt()
vi.stubGlobal('useInstallation', () => ({ info: ref({ defaultLocale: 'da' }) }))
const SchemaField = (await import('./SchemaField.vue')).default

const show = (modelValue: unknown, field: Partial<Field> = {}, provide: Record<symbol, unknown> = {}) =>
  mount(SchemaField, {
    props: { field: { name: 'sold_out', type: 'boolean', required: true, ...field }, modelValue, path: 'sold_out' },
    global: { plugins: [plugins], provide },
    attachTo: document.body,
  })
type Shown = ReturnType<typeof show>
let w: Shown
const chosen = () => w.findAll<HTMLInputElement>('input[type="radio"]').map((x) => x.element.checked)

beforeEach(resetNuxt)
afterEach(() => w.unmount())

describe('a Yes or no field that is required', () => {
  it.each([[undefined, [false, false]], [null, [false, false]], [true, [true, false]], [false, [false, true]]])('is Yes and No, and shows what is stored: %s', (value, want) => {
    w = show(value)
    expect(w.findAll('label[for]').map((x) => x.text())).toEqual(['Yes', 'No'])
    expect(chosen()).toEqual(want)
    expect(w.find('input[type="checkbox"]').exists()).toBe(false)
    // Showing it writes nothing: a field nobody answered stays unanswered.
    expect(w.emitted('update:modelValue')).toBeUndefined()
  })

  it('stores what is chosen', async () => {
    w = show(undefined)
    const [yes, no] = w.findAll('input[type="radio"]')
    await no!.setValue(true)
    await yes!.setValue(true)
    expect(w.emitted('update:modelValue')).toEqual([[false], [true]])
  })

  it('is one group with the name of the field, for a screen reader and the arrow keys', () => {
    w = show(undefined)
    const group = w.get('fieldset[aria-labelledby]')
    expect(document.getElementById(group.attributes('aria-labelledby')!)!.textContent).toContain('Sold out')
    const radios = group.findAll('input[type="radio"]')
    expect(new Set(radios.map((x) => x.attributes('name'))).size).toBe(1)
    expect(radios.every((x) => x.attributes('required') !== undefined)).toBe(true)
  })

  it('is empty until it is answered, and No is an answer', async () => {
    w = show(undefined, {}, { [MARK_EMPTY as symbol]: ref(true) })
    expect(w.text()).toContain('is required. The document cannot be published while it is empty.')
    await w.setProps({ modelValue: false })
    expect(w.text()).not.toContain('is required.')
  })

  it('cannot be answered by one who only reads', () => {
    w = show(true, {}, { [COMPONENT_EDITOR as symbol]: { canEdit: ref(false) } })
    expect(w.get<HTMLInputElement>('input[type="radio"]').element.matches(':disabled')).toBe(true)
  })
})

it('a Yes or no field that is not required is a tick box, and Required changes no value', async () => {
  w = show(undefined, { required: false })
  const box = w.get<HTMLInputElement>('input[type="checkbox"]')
  expect(box.element.checked).toBe(false)
  await box.setValue(true)
  expect(w.emitted('update:modelValue')).toEqual([[true]])
  for (const required of [true, false]) await w.setProps({ field: { name: 'sold_out', type: 'boolean', required } })
  expect(w.emitted('update:modelValue')).toHaveLength(1)
})
