// The page a project opens on and its languages, in Settings (US-R041).
import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { plugins, resetNuxt, stubNuxt } from '~/test/nuxt'
import type { HomePage } from '~/composables/useResonans'
import { album } from '../../../test/fake'

stubNuxt()
const role = ref('developer')
vi.stubGlobal('useWorkspace', () => ({ role }))
const pages = [0, 1].map((i) => ({ id: `d${i}`, type: 'page', title: album(i).title, slug: `s${i}` }))
const home = (documentId: string | null, source: HomePage['source'], i?: number): HomePage => ({ documentId, source, document: i === undefined ? null : pages[i]! })
const api = {
  homePage: vi.fn(async () => home(null, 'slug', 0)),
  setHomePage: vi.fn(async (id: string | null) => home(id, 'setting', 1)),
  locales: vi.fn(async () => ['da']),
  setLocales: vi.fn(async (l: string[]) => l),
  editor: { tree: async () => pages },
}
vi.stubGlobal('useResonans', () => api)
const SiteSettings = (await import('./SiteSettings.vue')).default

async function open() {
  const w = mount(SiteSettings, { global: { plugins: [plugins] } })
  await flushPromises()
  return w
}
beforeEach(() => {
  resetNuxt()
  vi.clearAllMocks()
  role.value = 'developer'
})

it('chooses the page by its id, and saves only what was changed', async () => {
  const w = await open()
  const select = w.get('select')
  expect(select.element.value).toBe('')
  expect(select.findAll('option').map((o) => o.text()).filter(Boolean)).toEqual(['The page with the address "home"', pages[0]!.title, pages[1]!.title])
  await select.setValue('d1')
  await w.get('form').trigger('submit')
  await flushPromises()
  expect(api.setHomePage).toHaveBeenCalledExactlyOnceWith('d1')
  expect(api.setLocales).not.toHaveBeenCalled()
  expect(w.get('[role="status"]').text()).toBe('Saved')

  await w.get('input').setValue('da, en-GB')
  await select.setValue('')
  api.setHomePage.mockResolvedValueOnce(home(null, 'slug', 0))
  await w.get('form').trigger('submit')
  await flushPromises()
  expect(api.setHomePage).toHaveBeenLastCalledWith(null)
  expect(api.setLocales).toHaveBeenCalledExactlyOnceWith(['da', 'en-GB'])
})

it.each([
  ['the page with the slug home', home('gone', 'slug', 0), `so the project opens on "${pages[0]!.title}"`],
  ['the list of content', home('gone', 'none'), 'so the project opens on the list of content'],
])('says that the chosen page is in the bin, and that %s opens', async (_, answer, say) => {
  api.homePage.mockResolvedValueOnce(answer)
  const w = await open()
  expect(w.text()).toContain(say)
  expect(w.get('select').element.value).toBe('gone')
})

it('says under the field what was refused, and keeps what was typed', async () => {
  const w = await open()
  await w.get('input').setValue('dansk!')
  api.setLocales.mockRejectedValueOnce({ statusCode: 400, data: { code: 'invalid_locales' } })
  await w.get('form').trigger('submit')
  await flushPromises()
  expect(w.text()).toContain('Use language codes such as da')
  expect(w.get('input').element.value).toBe('dansk!')

  await w.get('select').setValue('d1')
  api.setHomePage.mockRejectedValueOnce({ statusCode: 422, data: { code: 'not_a_page' } })
  await w.get('form').trigger('submit')
  await flushPromises()
  expect(w.text()).toContain('That page is gone or in the bin.')
})

it('shows them to others, who cannot change them', async () => {
  role.value = 'publisher'
  const w = await open()
  expect(w.get('select').element.disabled).toBe(true)
  expect(w.get('input').element.disabled).toBe(true)
  expect(w.find('button').exists()).toBe(false)
})
