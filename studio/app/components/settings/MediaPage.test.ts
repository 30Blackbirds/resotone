// Project settings, Media (US-R314).
import { flushPromises } from '@vue/test-utils'
import { beforeEach, expect, it, vi } from 'vitest'
import type { MediaRules } from '~/utils/media'
import { stubNuxt } from '~/test/nuxt'
import { button, field, press, type } from '~/test/manage'
import { facts, openPage, resetSettings, role, stubSettings } from '~/test/settings'

stubNuxt()
await stubSettings()
const MB = 1024 ** 2
const limit = { maxBytes: 50 * MB, allowedTypes: ['image/png', 'image/jpeg', 'application/pdf'], requireAlt: false }
const rules = { maxBytes: 25 * MB, allowedTypes: ['image/png', 'image/jpeg'], requireAlt: false }
const setMediaRules = vi.fn(async (r: MediaRules) => ({ ...r, limit }))
const mediaRules = vi.fn(async () => ({ ...rules, limit }))
vi.stubGlobal('useResonans', () => ({ mediaRules, setMediaRules }))
const Page = (await import('./MediaPage.vue')).default
const open = () => openPage(Page)
async function add(text: string) {
  await type('Allowed file types', text)
  field('Allowed file types').dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }))
  await flushPromises()
}
beforeEach(() => {
  resetSettings()
  vi.clearAllMocks()
})

it('shows the rules as people write them, and saves them as the API has them', async () => {
  const w = await open()
  expect(field('Largest file').value).toBe('25 MB')
  expect(w.text()).toContain('At most 50 MB on this installation')
  await type('Largest file', '40 MB')
  await add('.PDF')
  document.querySelector<HTMLInputElement>('input[name="require-alt"]')!.click()
  await flushPromises()
  await press('Save')
  expect(setMediaRules).toHaveBeenCalledExactlyOnceWith({ maxBytes: 40 * MB, allowedTypes: ['image/png', 'image/jpeg', 'application/pdf'], requireAlt: true })
  expect(button('Save')!.disabled).toBe(true)
})

it('shows the rules to a role that may not change them', async () => {
  role.value = 'viewer'
  const w = await open()
  expect(w.find('input, select, button').exists()).toBe(false)
  expect(facts(w)).toEqual({ 'Largest file': '25 MB', 'Allowed file types': 'png, jpg', 'Require alt text on images': 'No' })
})

it.each([
  ['a lot', 'Write a size, such as 50 MB'],
  ['60 MB', 'At most 50 MB on this installation'],
])('refuses "%s" at the field', async (size, why) => {
  await open()
  await type('Largest file', size)
  await press('Save')
  expect(setMediaRules).not.toHaveBeenCalled()
  expect(document.activeElement).toBe(field('Largest file'))
  expect(document.getElementById(field('Largest file').getAttribute('aria-describedby')!.split(' ').at(-1)!)?.textContent).toContain(why)
})

it('says that a type cannot be uploaded here, and needs at least one', async () => {
  const w = await open()
  await add('svg')
  expect(w.text()).toContain('svg cannot be uploaded here. Choose from png, jpg, pdf.')
  await press('Save')
  expect(setMediaRules).not.toHaveBeenCalled()
  await type('Allowed file types', '')
  await press('Remove png')
  await press('Remove jpg')
  await press('Save')
  expect(w.text()).toContain('Allow at least one type of file')
})

it('says when the rules could not be read', async () => {
  mediaRules.mockRejectedValueOnce(new TypeError('Failed to fetch'))
  expect((await open()).find('[role="alert"]').exists()).toBe(true)
  expect(button('Save')).toBeUndefined()
})
