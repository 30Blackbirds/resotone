// The JSON of a document follows the language being edited (US-R120 AC-3).
import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, expect, it, vi } from 'vitest'
import { plugins, resetNuxt, stubNuxt } from '~/test/nuxt'
import { band, tour } from '../../../test/fake'

stubNuxt()
const HEADLINE: Record<string, string> = { en: tour(0).name, da: band(0).name }
const json = vi.fn(async (_id: string, _state: string, locale: string) => ({ locale, headline: HEADLINE[locale] }))
vi.stubGlobal('useResonans', () => ({ editor: { json } }))
const JsonPanel = (await import('./JsonPanel.vue')).default
beforeEach(resetNuxt)

it('is read again in the language that is chosen (AC-3)', async () => {
  const w = mount(JsonPanel, { props: { documentId: 'd1', slug: 'home', locale: 'en', version: 1 }, global: { plugins: [plugins] } })
  await flushPromises()
  expect(w.text()).toContain(HEADLINE.en)
  await w.setProps({ locale: 'da' })
  await flushPromises()
  expect(json).toHaveBeenLastCalledWith('d1', 'draft', 'da')
  expect(w.text()).toContain(HEADLINE.da)
  expect(w.text()).not.toContain(HEADLINE.en)
})
