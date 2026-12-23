// The blocks of a page: an empty required field is marked where it is, also
// after the blocks moved, and a field inside closed blocks can be shown
// (US-R132).
import { mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import { defineComponent, h, nextTick, ref } from 'vue'
import { plugins, stubNuxt } from '~/test/nuxt'
import { MARK_EMPTY } from '~/utils/components'
import { openBlocksAround } from '~/utils/editor/openBlocks'
import type { BlockType, Field } from '~/composables/useResonans'
import { text } from '../../test/fake'

stubNuxt()
vi.stubGlobal('useInstallation', () => ({ info: ref({ defaultLocale: 'da' }) }))
vi.stubGlobal('useResonans', () => ({ editor: { tree: async () => [] } }))
const BlockEditor = (await import('./BlockEditor.vue')).default
const SchemaField = (await import('./SchemaField.vue')).default

const blockDefs: BlockType[] = [
  { name: 'card', fields: [{ name: 'heading', label: 'Headline', type: 'string', required: true }] },
  { name: 'hero', fields: [{ name: 'card', type: 'component', component: 'card', required: true }] },
  { name: 'grid', fields: [{ name: 'cards', type: 'blocks', allow: ['card'] }] },
]
const field: Field = { name: 'body', type: 'blocks' }
const card = (heading = '') => ({ _type: 'card', heading })

function make(body: unknown[]) {
  const value = ref<unknown>(body)
  const Page = defineComponent({
    setup: () => () =>
      h(SchemaField, { field, path: 'body', blockDefs, modelValue: value.value, 'onUpdate:modelValue': (v: unknown) => (value.value = v) }),
  })
  const w = mount(Page, {
    global: {
      plugins: [plugins],
      components: { BlockEditor, SchemaField },
      stubs: { RichTextField: true, EditorAssetPicker: true },
      provide: { [MARK_EMPTY as symbol]: ref(true) },
    },
    attachTo: document.body,
  })
  const marked = () => w.findAll('.rz-field__missing').map((m) => m.element.parentElement!.dataset.fieldPath)
  const press = (name: string, i: number) => w.findAll(`button[aria-label="${name}"]`)[i]!.trigger('click')
  return { w, marked, press }
}

describe('the mark of an empty required field', () => {
  it('goes when the field is filled in', async () => {
    const { w, marked } = make([card(text(0)), card()])
    expect(marked()).toEqual(['body.1.heading'])
    await w.findAll('input')[1]!.setValue(text(1))
    expect(marked()).toEqual([])
    w.unmount()
  })

  it('follows its block when that moves', async () => {
    const { w, marked, press } = make([card(text(0)), card()])
    await press('Up', 1)
    expect(marked()).toEqual(['body.0.heading'])
    w.unmount()
  })

  it('goes with its block when that is deleted', async () => {
    const { w, marked, press } = make([card(text(0)), card(), card(text(2))])
    await press('Delete', 1)
    expect(marked()).toEqual([])
    w.unmount()
  })
})

describe('a required single component', () => {
  it('marks its empty fields, not itself: publishing takes it as one with nothing filled in', () => {
    const { w, marked } = make([{ _type: 'hero' }])
    expect(marked()).toEqual(['body.0.card.heading'])
    w.unmount()
  })
})

describe('openBlocksAround', () => {
  it('opens every closed block a field is in, and leaves open ones open', async () => {
    const { w } = make([{ _type: 'grid', cards: [card()] }])
    const rows = () => w.findAll('.rz-be__row').map((r) => r.attributes('aria-expanded'))
    expect(rows()).toEqual(['false', 'false'])
    for (let i = 0; i < 2; i++) {
      openBlocksAround(w.get<HTMLElement>('[data-field-path="body.0.cards.0.heading"]').element)
      await nextTick()
      expect(rows()).toEqual(['true', 'true'])
    }
    w.unmount()
  })
})
