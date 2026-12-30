// The form an editor fills in follows the settings of the Components screen:
// the order (US-R215), the label and help (US-R217), a tab per group
// (US-R238), half widths (US-R239), and fields that wait for another (US-R241).
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { plugins, resetNuxt, stubNuxt } from '~/test/nuxt'
import type { Field } from '~/composables/useResonans'
import { useTimeZone } from '~/composables/useTimeZone'
import { SELECTED_PATH } from '~/utils/fieldLayout'
import { band, text } from '../../../test/fake'

stubNuxt()
vi.stubGlobal('useInstallation', () => ({ info: ref({ defaultLocale: 'en' }) }))
let timeZone = ''
vi.stubGlobal('useResonans', () => ({ request: vi.fn(), editor: {}, timeZone: async () => timeZone }))
vi.stubGlobal('useChoices', (await import('~/composables/useChoices')).useChoices)
const FieldForm = (await import('./FieldForm.vue')).default

const f = (name: string, over: Partial<Field> = {}): Field => ({ name, type: 'string', ...over })
const stubs = { AssetPicker: true, AssetGallery: true, RichTextField: true, transition: true }
function make(fields: Field[], values: Record<string, unknown> = {}, selected = ref<string | null>(null)) {
  return mount(FieldForm, { props: { fields, values }, global: { plugins: [plugins], stubs, provide: { [SELECTED_PATH as symbol]: selected } } })
}
const shown = (w: ReturnType<typeof make>) => w.findAll('[data-field-path]').map((x) => x.attributes('data-field-path'))

beforeEach(() => {
  resetNuxt()
})

describe('the form', () => {
  it('shows the fields in the saved order, with no tabs for one group', () => {
    const w = make([f('b'), f('a'), f('c')])
    expect(shown(w)).toEqual(['b', 'a', 'c'])
    expect(w.find('[role="tab"]').exists()).toBe(false)
  })

  it('names a field by its label, or by its technical name in words, with the help under it', () => {
    const w = make([f('cover_image', { type: 'text', help: 'At least 1600 px wide' }), f('intro', { label: 'Lead' })])
    const [cover, intro] = w.findAll('.rz-field')
    expect(cover!.get('label').text()).toContain('Cover image')
    expect(cover!.text()).toContain('At least 1600 px wide')
    expect(intro!.get('label').text()).toContain('Lead')
    expect(intro!.find('.rz-field__hint').exists()).toBe(false)
  })

  // The star is drawn by the style, and is for the eye alone.
  it.each<[string, Partial<Field>, string]>([
    ['a text', {}, 'input'],
    ['a translated text', { i18n: true }, 'input'],
    ['a rich text', { type: 'richtext' }, 'rich-text-field-stub'],
    ['a drop-down', { type: 'enum', options: ['a'] }, 'select'],
    ['radio buttons', { type: 'enum', options: ['a'], display: 'radio' }, '[role="radiogroup"]'],
  ])('says that %s is required, with a star that is no part of its name', (_name, over, control) => {
    const w = make([f('lead', { ...over, required: true }), f('intro', over)])
    const [lead, intro] = w.findAll('.rz-field')
    expect(lead!.get('.gt-input-label__required').attributes('aria-hidden')).toBe('true')
    expect(lead!.get('label').text()).toMatch(/^Lead [^*]*$/)
    expect(lead!.get(control).attributes('aria-required')).toBe('true')
    expect(intro!.find('.gt-input-label__required').exists()).toBe(false)
    expect(intro!.get(control).attributes('aria-required')).toBeUndefined()
  })

  it('has a tab per group in use, in the order of their first fields', async () => {
    const w = make([f('heading'), f('meta', { group: 'SEO' }), f('lead'), f('contact', { group: 'Press' })])
    expect(w.findAll('[role="tab"]').map((x) => x.text())).toEqual(['Content', 'SEO', 'Press'])
    expect(shown(w)).toEqual(['heading', 'lead'])
    await w.findAll('[role="tab"]')[1]!.trigger('click')
    await flushPromises()
    expect(shown(w)).toEqual(['meta'])
  })

  it('opens the tab of a field selected elsewhere', async () => {
    const selected = ref<string | null>(null)
    const w = make([f('heading'), f('meta', { group: 'SEO' })], {}, selected)
    selected.value = 'meta'
    await flushPromises()
    expect(shown(w)).toEqual(['meta'])
  })

  it('gives a half-width field half the form, also when it stands alone, and every other the whole', () => {
    const w = make([f('a', { width: 'half' }), f('b', { width: 'half' }), f('c'), f('d', { width: 'half' })])
    expect(w.findAll('.rz-field').map((x) => x.classes('ff__half'))).toEqual([true, true, false, true])
  })

  // The test DOM has no layout, so this reads the rule itself.
  it('stacks half-width fields in a narrow panel, by the width of the panel', () => {
    const css = readFileSync(join(__dirname, 'FieldForm.vue'), 'utf8')
    expect(css).toMatch(/\.ff \{\s*container-type: inline-size;/)
    expect(css).toMatch(/@container \(max-width: 400px\) \{\s*\.ff__grid > \.ff__half \{\s*grid-column: 1 \/ -1;/)
  })

  it('shows a field as soon as the one it waits for is filled in, without drawing the form anew', async () => {
    const w = make([f('heading'), f('credit', { showWhen: 'heading', group: 'SEO' })])
    const input = w.get('input').element
    expect(w.findAll('[role="tab"]').map((x) => x.text())).toEqual(['Content'])
    await w.setProps({ values: { heading: band(0).name } })
    expect(w.findAll('[role="tab"]').map((x) => x.text())).toEqual(['Content', 'SEO'])
    expect(w.get('input').element).toBe(input)
  })

  it('says which field changed', async () => {
    const w = make([f('heading')])
    await w.get('input').setValue('x')
    expect(w.emitted('update')).toEqual([['heading', 'x']])
  })

  it.each([
    ['a number', f('x', { type: 'number' }), 3, undefined],
    ['a text', f('x'), 'a', undefined],
    ['the last language', f('x', { i18n: true }), { en: 'a' }, undefined],
    ['one language', f('x', { i18n: true }), { da: 'a', en: 'b' }, { da: 'a' }],
  ])('stores no value when %s is emptied', async (_name, field, value, want) => {
    const w = make([field], { x: value })
    await w.get('input').setValue('')
    expect(w.emitted('update')).toEqual([['x', want]])
  })
})

describe('the length of a text (US-R223)', () => {
  const line = (w: ReturnType<typeof make>) => w.get('.tc__line')
  const spoken = (w: ReturnType<typeof make>) => w.get('.tc [role="status"]').text()

  it.each<[string, Partial<Field>, (v: string) => unknown]>([
    ['a Text', {}, (v) => v],
    ['a Textarea', { type: 'text' }, (v) => v],
    ['a translated Text', { i18n: true }, (v) => ({ en: v })],
    ['a translated Textarea', { type: 'text', i18n: true }, (v) => ({ en: v })],
  ])('%s with a limit shows it and the count while typing, and keeps what is too long', async (_name, over, stored) => {
    const w = make([f('lead', { ...over, maxLength: 5 }), f('intro', over)], { lead: stored('abc') })
    expect(w.findAll('.tc')).toHaveLength(1)
    expect(line(w).text()).toBe('3 of 5 characters')
    const box = w.get<HTMLInputElement>('input, textarea')
    expect(w.get(`[id="${box.attributes('aria-describedby')}"]`).text()).toBe('At most 5 characters')
    expect(box.attributes('maxlength')).toBeUndefined()

    await box.setValue('abcdefg')
    expect(w.emitted('update')!.at(-1)).toEqual(['lead', stored('abcdefg')])
    await w.setProps({ values: { lead: stored('abcdefg') } })
    expect(line(w).text()).toBe('7 of 5 characters, 2 too many')
    expect(box.element.value).toBe('abcdefg')
  })

  it('counts an emoji as one character, as the API does', () => {
    expect(line(make([f('lead', { maxLength: 2 })], { lead: '🎸é' })).text()).toBe('2 of 2 characters')
  })

  it('counts an empty text, and one that may hold nothing', () => {
    expect(line(make([f('lead', { maxLength: 80 })])).text()).toBe('0 of 80 characters')
    expect(line(make([f('lead', { maxLength: 0 })], { lead: 'a' })).text()).toBe('1 of 0 characters, 1 too many')
  })

  it('is read aloud once typing pauses, and not when the text changes by itself', async () => {
    vi.useFakeTimers()
    const w = make([f('lead', { maxLength: 5 })])
    document.body.append(w.element)
    try {
      await w.setProps({ values: { lead: 'a' } })
      await vi.advanceTimersByTimeAsync(5000)
      expect(spoken(w)).toBe('')
      w.get<HTMLInputElement>('input').element.focus()
      for (const v of ['ab', 'abc', 'abcdef']) {
        await w.setProps({ values: { lead: v } })
        await vi.advanceTimersByTimeAsync(500)
        expect(spoken(w)).toBe('')
      }
      await vi.advanceTimersByTimeAsync(500)
      expect(spoken(w)).toBe('6 of 5 characters, 1 too many')
    } finally {
      w.unmount()
      vi.useRealTimers()
    }
  })
})

describe('a Number (US-R226)', () => {
  it.each<[string, Partial<Field>, Record<string, string | undefined>]>([
    ['without rules', {}, { min: undefined, max: undefined, step: 'any' }],
    ['with a range', { min: -1.5, max: 10 }, { min: '-1.5', max: '10', step: 'any' }],
    ['of whole numbers', { min: 0, max: 10, integer: true }, { min: '0', max: '10', step: '1' }],
    ['of whole numbers from a fraction', { min: 0.5, integer: true }, { min: '1', max: undefined, step: '1' }],
  ])('%s has them in its box, and keeps a value outside', async (_name, over, want) => {
    const w = make([f('price', { type: 'number', ...over })])
    const box = w.get('input')
    expect({ min: box.attributes('min'), max: box.attributes('max'), step: box.attributes('step') }).toEqual(want)
    await box.setValue('99.5')
    expect(w.emitted('update')!.at(-1)).toEqual(['price', 99.5])
  })
})

describe('Translated (US-R220)', () => {
  const settings = (over: Partial<Field>) => [f('lead', over), f('intro', { type: 'text', ...over })]
  it('AC-3: turned off, a text is one value and names no language', async () => {
    const w = make(settings({}), { lead: text(0) })
    const [lead] = w.findAll('.rz-field')
    expect(lead!.text()).not.toContain('en')
    await lead!.get('input').setValue(text(1))
    expect(w.emitted('update')!.at(-1)).toEqual(['lead', text(1)])
  })
  it('turned on, only the language on screen is written', async () => {
    const w = make(settings({ i18n: true }), { lead: { da: text(0) } })
    await w.get('input').setValue(text(1))
    expect(w.emitted('update')!.at(-1)).toEqual(['lead', { da: text(0), en: text(1) }])
  })
})

describe('a Date with time (US-R227)', () => {
  it('is typed in local time and stored as an instant', async () => {
    const w = make([f('doors', { type: 'date', includeTime: true })])
    await w.get('input[type="datetime-local"]').setValue('2027-01-31T19:30')
    const stored = new Date(2027, 0, 31, 19, 30).toISOString()
    expect(w.emitted('update')!.at(-1)).toEqual(['doors', stored])
    await w.setProps({ values: { doors: stored } })
    expect(w.get<HTMLInputElement>('input').element.value).toBe('2027-01-31T19:30')
    await w.get('input').setValue('')
    expect(w.emitted('update')!.at(-1)).toEqual(['doors', undefined])
  })
})

describe('an Option field', () => {
  const genre = f('genre', { type: 'enum', options: ['rock', 'jazz'] })
  it('is radio buttons when set to, one choice at a time', async () => {
    const w = make([{ ...genre, display: 'radio' }])
    await w.findAll('input[type="radio"]')[1]!.setValue()
    expect(w.emitted('update')).toEqual([['genre', 'jazz']])
  })
  it('is check boxes for several, stored in the order of the choices', async () => {
    const w = make([{ ...genre, multiple: true, display: 'checkboxes' }], { genre: ['jazz'] })
    await w.findAll('input[type="checkbox"]')[0]!.setValue(true)
    expect(w.emitted('update')).toEqual([['genre', ['rock', 'jazz']]])
  })
  it('keeps a stored value that is no longer a choice on screen', () => {
    const w = make([genre], { genre: 'polka' })
    expect(w.findAll('option').map((o) => o.text())).toEqual(['—', 'rock', 'jazz', 'polka (no longer a choice)'])
    expect(w.get('select').attributes('aria-invalid')).toBe('true')
    expect(make([genre], { genre: 'rock' }).get('select').attributes('aria-invalid')).toBeUndefined()
  })
  it('US-R231: shows the names, and stores the value', async () => {
    const named = { ...genre, optionNames: { rock: { da: 'Rockmusik', en: 'Rock music' }, jazz: { en: 'Jazz music' } } }
    const w = make([named])
    expect(w.findAll('option').map((o) => o.text())).toEqual(['—', 'Rock music', 'Jazz music'])
    await w.get('select').setValue('jazz')
    expect(w.emitted('update')).toEqual([['genre', 'jazz']])
  })
})

describe('US-R227: a date with a time', () => {
  const at = f('at', { type: 'date', includeTime: true, earliest: '2027-01-01', latest: '2027-01-31' })
  it('is on the clock of the project, says so, and has the limits of the field', async () => {
    timeZone = 'Asia/Tokyo'
    await useTimeZone().load()
    const w = make([at], { at: '2027-01-15T18:30:00Z' })
    const input = w.get<HTMLInputElement>('input[type="datetime-local"]')
    expect(input.element.value).toBe('2027-01-16T03:30')
    expect(input.attributes()).toMatchObject({ min: '2027-01-01T00:00', max: '2027-01-31T23:59' })
    expect(w.get(`[id="${input.attributes('aria-describedby')}"]`).text()).toBe('Tokyo time (Asia/Tokyo), as set for the project')
    await input.setValue('2027-01-16T04:00')
    expect(w.emitted('update')).toEqual([['at', '2027-01-15T19:00:00.000Z']])
  })
  it('without a time is a day, on no clock', () => {
    const w = make([{ ...at, includeTime: false }], { at: '2027-01-15' })
    expect(w.text()).not.toContain('time zone')
  })
})

describe('an emptied field', () => {
  it.each([
    ['a date with a time', { type: 'date', includeTime: true }, '2026-12-23T10:00:00Z', 'input[type="datetime-local"]'],
    ['the older date and time', { type: 'datetime' }, '2026-12-23T10:00:00Z', 'input[type="datetime-local"]'],
    ['a web address', { type: 'url' }, 'https://example.com', 'input[type="url"]'],
  ] as const)('%s stores no value', async (_name, over, value, sel) => {
    const w = make([f('it', over as Partial<Field>)], { it: value })
    await w.get(sel).setValue('')
    expect(w.emitted('update')).toEqual([['it', undefined]])
  })
})

describe('files (US-R228, US-R290)', () => {
  it('are chosen among the kinds the field allows, one or several', () => {
    const w = make([
      f('hero', { type: 'asset', assetKinds: ['images'], requireAlt: true }),
      f('gallery', { type: 'asset', assetKinds: ['images', 'videos'], multiple: true }),
      f('any', { type: 'asset' }),
    ], { hero: 'a1', gallery: ['a1', 'a2'] })
    const [hero, any] = w.findAllComponents({ name: 'AssetPicker' })
    expect(hero!.props()).toMatchObject({ modelValue: 'a1', kinds: ['image'], requireAlt: true })
    expect(any!.props()).toMatchObject({ kinds: [] })
    const gallery = w.getComponent({ name: 'AssetGallery' })
    expect(gallery.props()).toMatchObject({ modelValue: ['a1', 'a2'], kinds: ['image', 'video'] })
    gallery.vm.$emit('update:modelValue', ['a2', 'a1'])
    expect(w.emitted('update')).toEqual([['gallery', ['a2', 'a1']]])
  })
})
