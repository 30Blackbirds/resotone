// The page a project opens on and its languages, in Settings (US-R041).
import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { plugins, resetNuxt, stubNuxt } from '~/test/nuxt'
import type { HomePage } from '~/composables/useResonans'
import { album } from '../../../test/fake'

stubNuxt()
const role = ref('developer')
vi.stubGlobal('useWorkspace', () => ({ role, project: ref({ id: 'p1' }) }))
const pages = [0, 1].map((i) => ({ id: `d${i}`, type: 'page', title: album(i).title, slug: `s${i}` }))
const home = (documentId: string | null, source: HomePage['source'], i?: number): HomePage => ({ documentId, source, document: i === undefined ? null : pages[i]! })
const api = {
  homePage: vi.fn(async () => home(null, 'slug', 0)),
  setHomePage: vi.fn(async (id: string | null) => home(id, 'setting', 1)),
  timeZone: vi.fn(async () => 'Europe/Copenhagen'),
  setTimeZone: vi.fn(async (z: string) => z),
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
const tags = (w: Awaited<ReturnType<typeof open>>) => w.findAll('ul[aria-label="Languages"] li').map((li) => li.get('button').attributes('aria-label')!.replace('Remove ', ''))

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
  expect(w.get('.ps__save [role="status"]').text()).toBe('Saved')

  await w.get('input').setValue('en-GB')
  await w.get('input').trigger('keydown', { key: 'Enter' })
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
  const input = w.get('input')
  await input.setValue('sv')
  api.setLocales.mockRejectedValueOnce({ statusCode: 400, data: { code: 'invalid_locales' } })
  // Not entered: leaving the field to press Save takes it along.
  await input.trigger('focusout')
  await w.get('form').trigger('submit')
  await flushPromises()
  expect(w.text()).toContain('Use language codes such as da')
  expect(api.setLocales).toHaveBeenLastCalledWith(['da', 'sv'])
  expect(tags(w)).toEqual(['da', 'sv'])

  await w.get('select').setValue('d1')
  api.setHomePage.mockRejectedValueOnce({ statusCode: 422, data: { code: 'not_a_page' } })
  await w.get('form').trigger('submit')
  await flushPromises()
  expect(w.text()).toContain('That page is gone or in the bin.')
})

it('saves nothing while the field holds something that is no language code, and says why', async () => {
  const w = await open()
  const input = w.get('input')
  await input.setValue('en, dansk!')
  await input.trigger('focusout')
  expect(tags(w)).toEqual(['da', 'en'])
  expect(input.element.value).toBe('dansk!')
  expect(w.get('[role="alert"]').text()).toContain('Use language codes such as da')
  await w.get('form').trigger('submit')
  await flushPromises()
  expect(api.setLocales).not.toHaveBeenCalled()
  await input.setValue('')
  await w.get('form').trigger('submit')
  await flushPromises()
  expect(api.setLocales).toHaveBeenCalledExactlyOnceWith(['da', 'en'])
})

it('shows them to others, who cannot change them', async () => {
  role.value = 'publisher'
  const w = await open()
  expect(w.get('select').element.disabled).toBe(true)
  expect(w.get('input').element.disabled).toBe(true)
  expect(w.get<HTMLButtonElement>('[aria-label="Remove da"]').element.disabled).toBe(true)
  expect(w.find('button[type="submit"]').exists()).toBe(false)
})

it('takes languages with commas or spaces between, each once, and says what it did', async () => {
  const w = await open()
  await w.get('input').setValue('sv en-GB,da;')
  expect(tags(w)).toEqual(['da', 'sv', 'en-GB'])
  expect(w.get('.sr-only[role="status"]').text()).toBe('Added sv, en-GB')
  await w.get('[aria-label="Remove sv"]').trigger('click')
  expect(tags(w)).toEqual(['da', 'en-GB'])
  expect(w.get('.sr-only[role="status"]').text()).toBe('Removed sv')
  await w.get('input').setValue('da,')
  expect(w.get('.sr-only[role="status"]').text()).toBe('da is already added')
  await w.get('form').trigger('submit')
  await flushPromises()
  expect(api.setLocales).toHaveBeenCalledExactlyOnceWith(['da', 'en-GB'])
})

it('US-R041: saves the time zone, and says first what that does', async () => {
  const w = await open()
  expect(w.text()).not.toContain('No stored time is changed')
  const box = w.get('[role="combobox"]')
  await box.setValue('lisbon')
  await box.trigger('keydown', { key: 'Enter' })
  expect(w.text()).toContain('No stored time is changed, and the site gets the same times as before.')
  expect(w.text()).toContain('what is 19:30 in Copenhagen is shown as 18:30 in Lisbon. Pages that are planned go live at the same moment.')
  await w.get('form').trigger('submit')
  await flushPromises()
  expect(api.setTimeZone).toHaveBeenCalledExactlyOnceWith('Europe/Lisbon')
  expect(api.setLocales).not.toHaveBeenCalled()
  expect(w.text()).not.toContain('No stored time is changed')

  await w.get('[aria-label="Clear the time zone"]').trigger('click')
  expect(w.text()).toContain('Each person sees them in their own time zone.')
  api.setTimeZone.mockRejectedValueOnce({ statusCode: 400, data: { code: 'invalid_time_zone' } })
  await w.get('form').trigger('submit')
  await flushPromises()
  expect(w.text()).toContain('The server does not know this time zone. Choose another city.')
})
