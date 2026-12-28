// The setting that asks for an approval (US-R166).
import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { plugins, resetNuxt, stubNuxt } from '~/test/nuxt'

stubNuxt()
const role = ref('admin')
vi.stubGlobal('useWorkspace', () => ({ role }))
const api = { approvalRequired: vi.fn(async () => false), setApprovalRequired: vi.fn(async (on: boolean) => on) }
vi.stubGlobal('useResonans', () => api)
const ReviewSettings = (await import('./ReviewSettings.vue')).default
const open = async () => {
  const w = mount(ReviewSettings, { global: { plugins: [plugins] } })
  await flushPromises()
  return w
}
const toggle = (w: Awaited<ReturnType<typeof open>>) => w.get('[role="switch"]')
const on = (w: Awaited<ReturnType<typeof open>>) => toggle(w).attributes('aria-checked') ?? String((toggle(w).element as HTMLInputElement).checked)
beforeEach(() => {
  resetNuxt()
  vi.clearAllMocks()
  role.value = 'admin'
})

it('AC-1: is off from the start, and an Admin turns it on', async () => {
  const w = await open()
  expect(on(w)).toBe('false')
  await (toggle(w).element as HTMLElement).click()
  await flushPromises()
  expect(api.setApprovalRequired).toHaveBeenCalledExactlyOnceWith(true)
  expect(on(w)).toBe('true')
  expect(w.get('[role="status"]').text()).toBe('Saved')
})

it('AC-1: anyone else sees it and cannot change it', async () => {
  role.value = 'developer'
  const w = await open()
  expect(toggle(w).attributes('disabled')).toBeDefined()
  expect(w.text()).toContain('Only an Admin can change this.')
})

it('AC-7: says that Global settings are not covered', async () => {
  expect((await open()).text()).toContain('Global settings are not pages, and are published without approval.')
})

it('goes back, and says why, when it could not be saved', async () => {
  api.setApprovalRequired.mockRejectedValueOnce({ statusCode: 403 })
  const w = await open()
  await (toggle(w).element as HTMLElement).click()
  await flushPromises()
  expect(on(w)).toBe('false')
  expect(w.get('[role="alert"]').text()).toContain('You do not have permission to do this')
})
