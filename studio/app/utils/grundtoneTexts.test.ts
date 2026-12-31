// grundtone's own texts are English. A component that shows or speaks one
// without being given Studio's would leave English in the Danish interface.
import { readFileSync, readdirSync } from 'node:fs'
import { join } from 'node:path'
import { GT_DIALOG_DEFAULTS_KEY, GTCommandPalette, GTConfirmDialog, GTModal } from '@grundtone/vue'
import { mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { counterTexts, dialogDefaults, movedText } from './grundtoneTexts'

vi.stubGlobal('useRuntimeConfig', () => ({ public: {} }))
const { translate } = await import('~/composables/useT')

/** What each tag must be given, when its other attributes match `when`. */
const NEEDS: { tag: string; attr: string; when?: RegExp }[] = [
  { tag: 'GTAlert', attr: 'close-label', when: /\bdismissible\b/ },
  { tag: 'GTCodeBlock', attr: 'failed-text', when: /(?<!:)\bcopyable\b/ },
  { tag: 'GTCopyBox', attr: 'copyTexts' },
  ...['search-label', 'no-results-text', 'failed-text', 'retry-text', 'loading-text', 'more-text', 'clear-label', 'remove-label', 'chosen-text', 'removed-text'].map((attr) => ({ tag: 'GTItemPicker', attr })),
  { tag: 'GTKbd', attr: 'key-names', when: /^(?![^]*aria-hidden="true")/ },
  { tag: 'GTPasswordInput', attr: 'show-label' },
  { tag: 'GTSearchField', attr: 'button-label' },
  { tag: 'GTSelect', attr: 'placeholder' },
  { tag: 'GTSortableList', attr: 'handle-label' },
  { tag: 'GTSortableList', attr: 'announce' },
  { tag: 'GTSpinner', attr: 'aria-label' },
  { tag: 'GTTable', attr: 'order-label', when: /reorderable/ },
  { tag: 'GTTable', attr: 'handle-label', when: /reorderable/ },
  { tag: 'GTTable', attr: 'announce-move', when: /reorderable/ },
  { tag: 'GTTabs', attr: 'aria-label' },
  { tag: 'GTTagInput', attr: 'tagTexts' },
  { tag: 'GTTextarea', attr: 'counterTexts', when: /max-chars/ },
  { tag: 'GTToastContainer', attr: 'close-label' },
]

function untold(source: string) {
  return NEEDS.flatMap(({ tag, attr, when }) =>
    [...source.matchAll(new RegExp(`<${tag}\\b((?:"[^"]*"|[^">])*)>`, 'g'))]
      .filter(([, attrs]) => (!when || when.test(attrs!)) && !attrs!.includes(attr))
      .map(() => `${tag} without ${attr}`),
  )
}

const root = join(process.cwd(), 'app')
const files = readdirSync(root, { recursive: true, encoding: 'utf8' }).filter((f) => f.endsWith('.vue'))

describe('the texts of grundtone components', () => {
  it('are given by Studio everywhere', () => {
    expect(files.length).toBeGreaterThan(50)
    expect(files.flatMap((f) => untold(readFileSync(join(root, f), 'utf8')).map((u) => `${f}: ${u}`))).toEqual([])
  })

  it('POSITIVE CONTROL: one that is missing is seen, one that is not needed is not', () => {
    expect(untold('<GTSpinner size="sm" />')).toEqual(['GTSpinner without aria-label'])
    expect(untold('<GTAlert variant="info">x</GTAlert><GTKbd keys="k" aria-hidden="true" />')).toEqual([])
  })

  it('name the close button of a dialog in one place only', () => {
    const own = /<(?:GTModal|GTConfirmDialog|GTCommandPalette)\b(?:"[^"]*"|[^">])*close-label/
    expect(files.filter((f) => own.test(readFileSync(join(root, f), 'utf8')))).toEqual([])
    expect('<GTModal title="x" close-label="y">').toMatch(own)
  })

  it('count the characters of a text field', () => {
    const texts = counterTexts((key, params) => key.replace('{n}', String(params?.n)))
    expect(texts.counterText(12, 100)).toBe('Characters left: 12')
    expect(texts.overLimitText(3, 100)).toBe('Characters over the limit: 3')
  })

  it.each([
    ['GTModal', GTModal, { title: 'x' }],
    ['GTConfirmDialog', GTConfirmDialog, { title: 'x' }],
    ['GTCommandPalette', GTCommandPalette, { groups: [], query: '' }],
  ])('name the close button of a %s once for all, in the interface language', async (_name, dialog, props) => {
    const locale = ref('da')
    const w = mount(dialog as typeof GTModal, {
      props: { open: true, ...props } as never,
      global: { provide: { [GT_DIALOG_DEFAULTS_KEY as symbol]: dialogDefaults((key, params) => translate(locale.value, key, params)) }, stubs: { teleport: true, transition: true } },
    })
    const name = () => w.get('.gt-modal__close').attributes('aria-label')
    expect(name()).toBe('Luk')
    locale.value = 'en'
    await w.vm.$nextTick()
    expect(name()).toBe('Close')
    w.unmount()
  })

  it('say where a moved row is', () => {
    expect(movedText((key, params) => translate('en', key, params))({ text: 'cover', position: 2, total: 3 })).toBe('cover is number 2 of 3')
  })
})
