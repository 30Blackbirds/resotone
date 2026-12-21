// The Lists and Tags overlay bodies: only an admin is offered changes
// (US-R264), and in development mode, with no role, everything is.
import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h, ref } from 'vue'
import { plugins, resetNuxt, stubNuxt } from '~/test/nuxt'

const fake = (cls: string) => ({
  __esModule: true,
  default: defineComponent({
    props: ['canEdit', 'heading', 'locale'],
    setup: (props) => () =>
      h('div', { class: cls, 'data-edit': String(props.canEdit), 'data-heading': String(props.heading), 'data-locale': props.locale ?? '' }),
  }),
})
vi.mock('~/components/taxonomy/ListsOverlay.vue', () => fake('lists'))
vi.mock('~/components/taxonomy/TagsOverlay.vue', () => fake('tags'))

stubNuxt()
const role = ref<string | null>('admin')
vi.stubGlobal('useWorkspace', () => ({ role, projectOpen: ref(true) }))
const ListsSection = (await import('./ListsSection.vue')).default
const TagsSection = (await import('./TagsSection.vue')).default

beforeEach(() => {
  resetNuxt()
  role.value = 'admin'
})

describe('the Lists and Tags overlay bodies', () => {
  for (const [name, section, cls] of [
    ['Lists', ListsSection, '.lists'],
    ['Tags', TagsSection, '.tags'],
  ] as const) {
    it(`${name}: offers changes to an admin and in dev mode only, without its own heading`, async () => {
      for (const [r, edit] of [
        ['admin', 'true'],
        ['developer', 'false'],
        ['editor', 'false'],
        ['viewer', 'false'],
        [null, 'true'],
      ] as const) {
        role.value = r
        const w = mount(section, { global: { plugins: [plugins] } })
        await flushPromises()
        expect(w.get(cls).attributes('data-edit'), String(r)).toBe(edit)
        expect(w.get(cls).attributes('data-heading')).toBe('false')
        w.unmount()
      }
    })
  }

  it('Lists names entries in the language Studio is shown in', async () => {
    const w = mount(ListsSection, { global: { plugins: [plugins] } })
    await flushPromises()
    expect(w.get('.lists').attributes('data-locale')).not.toBe('')
    w.unmount()
  })
})
