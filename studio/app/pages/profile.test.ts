// Log out on the profile page is the shell's own: it asks about unsaved changes
// before the session ends (US-R010), and the menu bar says when it failed.
import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { navigateTo, resetNuxt, stubNuxt, stubShell } from '~/test/nuxt'
import { person } from '../../test/fake'

stubNuxt()
const me = person(0)
const signOut = vi.fn(async () => false)
vi.stubGlobal('useAuth', () => ({ enabled: ref(true), user: ref({ sub: 'u1', name: me.name, email: me.email }), kind: ref('account'), signOut }))
vi.stubGlobal('useWorkspace', () => ({ projectOpen: ref(true) }))
const userLabel = (u: { name: string }) => u.name
const { useShell } = await stubShell()
const Profile = (await import('./profile.vue')).default

beforeEach(() => {
  resetNuxt()
  signOut.mockReset().mockResolvedValue(false)
})
async function logOut() {
  const w = mount(Profile, { global: { mocks: { userLabel }, stubs: { SettingsTabs: true, NuxtLink: true } } })
  await w.get('button').trigger('click')
  await flushPromises()
  return w
}

it('logs out', async () => {
  await logOut()
  expect(navigateTo).toHaveBeenCalledWith('/login')
})

it('keeps the session until the person has answered for unsaved changes', async () => {
  useShell().overlayDirty.value = true
  await logOut()
  expect(signOut).not.toHaveBeenCalled()
})

it('leaves it to the menu bar to say that it failed, and can be pressed again', async () => {
  signOut.mockRejectedValue(new Error('down'))
  const w = await logOut()
  expect(useShell().logoutFailed.value).toBe(true)
  expect(w.text()).not.toContain('Logout failed')
  expect(w.get('button').attributes('disabled')).toBeUndefined()
})
