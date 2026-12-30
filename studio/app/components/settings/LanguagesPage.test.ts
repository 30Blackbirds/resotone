// Project settings, Languages (US-R313).
import { flushPromises } from '@vue/test-utils'
import { beforeEach, expect, it, vi } from 'vitest'
import type { ProjectLanguages } from '~/composables/useResonans'
import { stubNuxt } from '~/test/nuxt'
import { button, dialogText, press, type } from '~/test/manage'
import { facts, openPage, resetSettings, role, stubSettings } from '~/test/settings'

stubNuxt()
await stubSettings()
let stored: ProjectLanguages & { chosen: boolean }
const setLanguages = vi.fn(async (l: ProjectLanguages) => (stored = { ...l, chosen: true }))
const languages = vi.fn(async () => stored)
vi.stubGlobal('useResonans', () => ({ languages, setLanguages }))
const Page = (await import('./LanguagesPage.vue')).default
const open = () => openPage(Page)
const input = () => document.querySelector<HTMLInputElement>('input[type="text"], input:not([type])')!
async function add(text: string) {
  input().value = text
  input().dispatchEvent(new Event('input', { bubbles: true }))
  input().dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }))
  await flushPromises()
}
beforeEach(() => {
  resetSettings()
  vi.clearAllMocks()
  stored = { locales: ['da', 'en'], defaultLocale: 'da', fallback: true, chosen: true }
})

it('saves the languages, the default and the fallback in one go', async () => {
  await open()
  await add('sv')
  await type('Default language', 'en')
  document.querySelector<HTMLInputElement>('input[name="fallback"]')!.click()
  await flushPromises()
  await press('Save')
  expect(setLanguages).toHaveBeenCalledExactlyOnceWith({ locales: ['da', 'en', 'sv'], defaultLocale: 'en', fallback: false })
  expect(document.querySelector('[role="status"].rz-field__hint')?.textContent).toBe('Saved')
})

it('asks before a language is hidden, and names it', async () => {
  await open()
  await press('Remove en')
  await press('Save')
  expect(dialogText()).toContain('Values in en will be hidden')
  expect(dialogText()).toContain('They are kept')
  await press('Cancel')
  expect(setLanguages).not.toHaveBeenCalled()
  expect(button('Save')!.disabled).toBe(false)
  await press('Save')
  await press('Hide them')
  expect(setLanguages).toHaveBeenCalledExactlyOnceWith({ locales: ['da'], defaultLocale: 'da', fallback: true })
})

it('makes another one the default when the default is taken away', async () => {
  await open()
  await press('Remove da')
  await press('Save')
  await press('Hide them')
  expect(setLanguages).toHaveBeenCalledWith({ locales: ['en'], defaultLocale: 'en', fallback: true })
})

it('needs at least one, and says which code is unknown', async () => {
  const w = await open()
  await press('Remove da')
  await press('Remove en')
  await press('Save')
  expect(w.text()).toContain('Choose at least one language')
  await add('da')
  await add('en')
  await add('xx')
  setLanguages.mockRejectedValueOnce({ statusCode: 422, data: { code: 'unknown_locale', locale: 'xx' } })
  await press('Save')
  expect(w.text()).toContain('Unknown language code: xx')
})

it('says when they could not be read, and has nothing to change then', async () => {
  languages.mockRejectedValueOnce(new Error('down'))
  expect((await open()).text()).toContain('Could not load the languages.')
  expect(button('Save')).toBeUndefined()
})

it('shows them to a role that may not change them', async () => {
  role.value = 'editor'
  const w = await open()
  expect(w.find('input, select, button').exists()).toBe(false)
  expect(facts(w)).toEqual({
    Languages: 'Danish (da), English (en)',
    'Default language': 'Danish (da)',
    'Fall back to the default language when a translation is missing': 'Yes',
  })
})
