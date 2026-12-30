// The frame of a page of Project settings (US-R321): one Save, what came of it,
// and the question before unsaved changes are lost.
import { flushPromises } from '@vue/test-utils'
import { beforeEach, expect, it, vi } from 'vitest'
import { h, ref } from 'vue'
import { router, stubNuxt, track } from '~/test/nuxt'
import { button, press } from '~/test/manage'
import { leaving, openPage, resetSettings, role, stubSettings } from '~/test/settings'

stubNuxt()
await stubSettings()
const SettingsPage = (await import('./SettingsPage.vue')).default
const dirty = ref(false)
const problem = ref('')
const values = ref<{ label: string; value: string }[]>()
const save = vi.fn<() => Promise<boolean | string>>()
const open = (withSave = true) =>
  openPage({ render: () => h(SettingsPage, { page: 'media', title: 'Media', dirty: dirty.value, problem: problem.value, values: values.value, ...(withSave && { save }) }, { default: ({ canChange }: { canChange: boolean }) => h('input', { 'aria-invalid': 'true', 'aria-label': 'Field', disabled: !canChange }) }) })
beforeEach(() => {
  resetSettings()
  dirty.value = false
  problem.value = ''
  values.value = undefined
  save.mockReset().mockImplementation(async () => {
    dirty.value = false
    return true
  })
})

it('saves what is changed, once, and says so', async () => {
  const w = await open()
  expect(button('Save')!.disabled).toBe(true)
  dirty.value = true
  await flushPromises()
  await press('Save')
  expect(save).toHaveBeenCalledOnce()
  expect(w.get('[role="status"]').text()).toBe('Saved')
  expect(track).toHaveBeenCalledWith('project.settings_saved', { page: 'media' })
  dirty.value = true
  await flushPromises()
  expect(w.get('[role="status"]').text()).toBe('')
})

it('goes to the field that is wrong, or says over the page why not', async () => {
  const w = await open()
  dirty.value = true
  save.mockResolvedValueOnce(false)
  await flushPromises()
  await press('Save')
  expect(document.activeElement?.getAttribute('aria-label')).toBe('Field')
  save.mockResolvedValueOnce('Someone else changed the settings, reload')
  await press('Save')
  expect(w.get('[role="alert"]').text()).toBe('Someone else changed the settings, reload')
  save.mockRejectedValueOnce({ statusCode: 403 })
  await press('Save')
  expect(w.get('[role="alert"]').text()).toBe('You do not have permission to do this')
  expect(track).not.toHaveBeenCalled()
})

it('has no Save when it could not be read, has nothing to save, or the role may not', async () => {
  problem.value = 'Down'
  const w = await open()
  expect(w.get('[role="alert"]').text()).toBe('Down')
  expect(button('Save')).toBeUndefined()
  expect(w.find('input').exists()).toBe(false)
  resetSettings()
  problem.value = ''
  await open(false)
  expect(button('Save')).toBeUndefined()
  resetSettings()
  role.value = 'editor'
  const seen = await open()
  expect(button('Save')).toBeUndefined()
  expect(seen.text()).toContain('Only an Admin or a Developer can change these settings')
  expect(seen.get('input').element.disabled).toBe(true)
})

it('shows the values in place of the fields to who may not change them', async () => {
  values.value = [{ label: 'Largest file', value: '25 MB' }]
  expect((await open()).find('input').exists()).toBe(true)
  resetSettings()
  role.value = 'viewer'
  const w = await open()
  expect(w.find('input, button').exists()).toBe(false)
  expect(w.get('dl').text()).toMatch(/Largest file\s*25 MB/)
})

it('asks before another page, or closing the window, loses changes', async () => {
  await router.push({ query: { overlay: 'settings', tab: 'media' } })
  await open()
  dirty.value = true
  await flushPromises()
  for (const query of [{ overlay: 'settings', tab: 'keys' }, {}]) {
    void router.push({ query })
    await flushPromises()
    expect(leaving.asking.value).toBe('overlay')
    leaving.settle(false)
    await flushPromises()
  }
  dirty.value = false
  await flushPromises()
  void router.push({ query: {} })
  await flushPromises()
  expect(leaving.asking.value).toBeNull()
})
