// The form an editor fills in follows the settings of the Components screen:
// the order (US-R215), the label and help (US-R217), a tab per group
// (US-R238), half widths (US-R239), and fields that wait for another (US-R241).
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { plugins, resetNuxt, stubNuxt } from '~/test/nuxt'
import type { BlockType, Field } from '~/composables/useResonans'
import { SELECTED_PATH } from '~/utils/fieldLayout'
import { band, text } from '../../../test/fake'

stubNuxt()
vi.stubGlobal('useInstallation', () => ({ info: ref({ defaultLocale: 'en' }) }))
const tree = vi.fn(async () => [{ id: 'p1', title: band(0).name, slug: 'a' }])
vi.stubGlobal('useResonans', () => ({ request: vi.fn(), editor: { tree } }))
vi.stubGlobal('useChoices', (await import('~/composables/useChoices')).useChoices)
const FieldForm = (await import('./FieldForm.vue')).default
const BlockEditor = (await import('../BlockEditor.vue')).default

const f = (name: string, over: Partial<Field> = {}): Field => ({ name, type: 'string', ...over })
const stubs = { AssetPicker: true, AssetGallery: true, RichTextField: true, transition: true }
function make(fields: Field[], values: Record<string, unknown> = {}, selected = ref<string | null>(null), blockDefs: BlockType[] = []) {
  return mount(FieldForm, { props: { fields, values, blockDefs }, global: { plugins: [plugins], components: { BlockEditor }, stubs, provide: { [SELECTED_PATH as symbol]: selected } } })
}
const shown = (w: ReturnType<typeof make>) => w.findAll('[data-field-path]').map((x) => x.attributes('data-field-path'))

beforeEach(() => {
  resetNuxt()
  tree.mockClear()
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

  it('opens the tabs of a field at every level, also of a component drawn after it was selected', async () => {
    const selected = ref<string | null>(null)
    const blockDefs = [{ name: 'hero', fields: [f('heading'), f('meta', { group: 'SEO' })] }]
    const w = make([f('intro'), f('hero', { type: 'component', component: 'hero', group: 'Top' })], {}, selected, blockDefs)
    selected.value = 'hero.meta'
    await flushPromises()
    expect(shown(w)).toEqual(['hero', 'hero.meta'])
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
    ['the last language', f('x', { i18n: true }), { da: 'a' }, undefined],
    ['one language', f('x', { i18n: true }), { da: 'a', en: 'b' }, { en: 'b' }],
  ])('stores no value when %s is emptied', async (_name, field, value, want) => {
    const w = make([field], { x: value })
    await w.get('input').setValue('')
    expect(w.emitted('update')).toEqual([['x', want]])
  })
})

describe('the fields inside a component', () => {
  const card = { name: 'card', fields: [f('image', { type: 'asset' }), f('heading', { useAsTitle: true })] }
  const blocks = f('body', { type: 'blocks', allow: ['card'] })
  it('are listed under the title field, else the component name (US-R240)', () => {
    const w = mount(FieldForm, {
      props: { fields: [blocks], values: { body: [{ _type: 'card', heading: band(1).name }, { _type: 'card', heading: '' }] }, blockDefs: [card] },
      global: { plugins: [plugins], components: { BlockEditor }, stubs },
    })
    expect(w.findAll('.rz-be__type').map((x) => x.text())).toEqual([band(1).name, 'card'])
  })
  it('are edited in place in a Component field', async () => {
    const w = mount(FieldForm, {
      props: { fields: [f('cta', { type: 'component', component: 'card' })], values: { cta: { _type: 'card' } }, blockDefs: [card] },
      global: { plugins: [plugins], components: { BlockEditor }, stubs },
    })
    await w.get('[data-field-path="cta.heading"] input').setValue(band(2).name)
    expect(w.emitted('update')).toEqual([['cta', { _type: 'card', heading: band(2).name }]])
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
    expect(w.findAll('option').map((o) => o.text())).toEqual(['—', 'rock', 'jazz', 'polka'])
  })
})

describe('a Link field', () => {
  it('offers pages and web addresses unless it says otherwise, and stores what it links to', async () => {
    const w = make([f('cta', { type: 'link' })], { cta: { kind: 'url', target: '' } })
    expect(w.findAll('option').map((o) => o.attributes('value'))).toEqual(['page', 'url'])
    await w.get('input[type="url"]').setValue('https://example.com')
    expect(w.emitted('update')).toEqual([['cta', { kind: 'url', target: 'https://example.com' }]])
  })
  it('asks about a new tab only when allowed', async () => {
    const w = make([f('cta', { type: 'link', linkKinds: ['email'], newTab: true })], { cta: { kind: 'email', target: text(0) } })
    expect(w.find('select').exists()).toBe(false)
    await w.get('input[type="checkbox"]').setValue(true)
    expect(w.emitted('update')![0]![1]).toMatchObject({ newTab: true })
  })
  it('lets a stored new tab be cleared when the field no longer allows it', async () => {
    const cta = { kind: 'url', target: 'https://example.com', newTab: true }
    const w = make([f('cta', { type: 'link' })], { cta })
    await w.get('input[type="checkbox"]').setValue(false)
    await w.get('input[type="url"]').setValue('https://example.org')
    expect(w.emitted('update')).toEqual([
      ['cta', { kind: 'url', target: 'https://example.com' }],
      ['cta', { kind: 'url', target: 'https://example.org' }],
    ])
  })
  it('reads the pages once for the whole form, and only when a field needs them', async () => {
    const link = (name: string) => f(name, { type: 'link' })
    const inner = { name: 'card', label: 'Card', fields: [link('more')] } as never
    const w = mount(FieldForm, {
      props: { fields: [link('one'), link('two'), f('card', { type: 'component', component: 'card' })], values: {}, blockDefs: [inner] },
      global: { plugins: [plugins], components: { BlockEditor }, stubs },
    })
    await flushPromises()
    expect(tree).not.toHaveBeenCalled()
    for (const select of w.findAll('.lf select:nth-of-type(2)')) await select.trigger('focus')
    await flushPromises()
    expect(tree).toHaveBeenCalledTimes(1)
    expect(w.findAll('.lf select:nth-of-type(2)').map((x) => x.text())).toEqual(Array(3).fill(expect.stringContaining(band(0).name)))
  })
  it('names the page a link already goes to', async () => {
    const w = make([f('cta', { type: 'link' })], { cta: { kind: 'page', target: 'p1' } })
    await flushPromises()
    expect(w.get<HTMLSelectElement>('.lf select:nth-of-type(2)').element.selectedOptions[0]!.text).toBe(band(0).name)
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
  it('are chosen among the kinds the field allows, one or several, also for a link', () => {
    const w = make([
      f('hero', { type: 'asset', assetKinds: ['images'], requireAlt: true }),
      f('gallery', { type: 'asset', assetKinds: ['images', 'videos'], multiple: true }),
      f('any', { type: 'asset' }),
      f('more', { type: 'link', linkKinds: ['asset'] }),
    ], { hero: 'a1', gallery: ['a1', 'a2'], more: { kind: 'asset', target: 'a3' } })
    const [hero, any, link] = w.findAllComponents({ name: 'AssetPicker' })
    expect(hero!.props()).toMatchObject({ modelValue: 'a1', kinds: ['image'], requireAlt: true })
    expect(any!.props()).toMatchObject({ kinds: [] })
    expect(link!.props('modelValue')).toBe('a3')
    const gallery = w.getComponent({ name: 'AssetGallery' })
    expect(gallery.props()).toMatchObject({ modelValue: ['a1', 'a2'], kinds: ['image', 'video'] })
    link!.vm.$emit('update:modelValue', 'a4')
    gallery.vm.$emit('update:modelValue', ['a2', 'a1'])
    expect(w.emitted('update')).toEqual([['more', { kind: 'asset', target: 'a4' }], ['gallery', ['a2', 'a1']]])
  })
})
