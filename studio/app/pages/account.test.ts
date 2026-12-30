// My account tells the person when the link to their new address could not be
// delivered, also when it happens while the page is open (US-R380 AC-6).
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { navigateTo, plugins, resetNuxt, stubNuxt, stubShell } from '~/test/nuxt'
import type { Account } from '~/composables/useResonans'
import { person } from '../../test/fake'

stubNuxt()
const [OLD, NEW] = [person(0).email, person(1).email]
const account = (more: Partial<Account> = {}): Account => ({ provider: 'resotone', name: person(0).name, email: OLD, ...more })
const myAccount = vi.fn()
vi.stubGlobal('useResonans', () => ({ myAccount, changeAccount: vi.fn() }))
vi.stubGlobal('useAccounts', () => ({ config: ref({ email: true }), loadConfig: vi.fn() }))
const enabled = ref(true)
const signOut = vi.fn(async () => false)
vi.stubGlobal('useAuth', () => ({ enabled, user: ref(null), kind: ref('account'), signOut }))
vi.stubGlobal('useWorkspace', () => ({ projectOpen: ref(true) }))
const { useShell } = await stubShell()
vi.stubGlobal('useReread', (await import('~/composables/useReread')).useReread)
const Page = (await import('./account.vue')).default

let w: ReturnType<typeof mount>
async function open() {
  w = mount(Page, { global: { plugins: [plugins], stubs: { AccountSignInCodes: true } } })
  await flushPromises()
}
const FAILED = `The link to ${NEW} could not be delivered.`

beforeEach(() => {
  vi.useFakeTimers()
  resetNuxt()
  myAccount.mockReset().mockResolvedValue(account())
  signOut.mockReset().mockResolvedValue(false)
  enabled.value = true
})
afterEach(() => {
  w.unmount()
  vi.useRealTimers()
})

it('shows the address that waits, and tells when its mail is given up, without touching what is typed', async () => {
  myAccount.mockResolvedValue(account({ pendingEmail: NEW }))
  await open()
  expect(w.text()).toContain(NEW)
  expect(w.text()).not.toContain('could not be delivered')
  await w.get('input[name="name"]').setValue('Typed')

  myAccount.mockResolvedValue(account({ pendingEmail: NEW, pendingEmailFailed: true }))
  await vi.advanceTimersByTimeAsync(15_000)
  expect(w.get('[role="alert"]').text()).toContain(FAILED)
  expect(w.get<HTMLInputElement>('input[name="name"]').element.value).toBe('Typed')

  // It is over: nothing is asked for again.
  await vi.advanceTimersByTimeAsync(60_000)
  expect(myAccount).toHaveBeenCalledTimes(2)
})

it('follows an address that was confirmed meanwhile, and goes on when a read fails', async () => {
  myAccount.mockResolvedValue(account({ pendingEmail: NEW }))
  await open()
  myAccount.mockRejectedValueOnce(new Error('down'))
  await vi.advanceTimersByTimeAsync(15_000)
  expect(w.find('[role="alert"]').exists()).toBe(false)
  myAccount.mockResolvedValue(account({ email: NEW }))
  await vi.advanceTimersByTimeAsync(15_000)
  expect(w.get<HTMLInputElement>('input[name="email"]').element.value).toBe(NEW)
})

it('asks nothing again when no mail is on its way', async () => {
  myAccount.mockResolvedValue(account())
  await open()
  await vi.advanceTimersByTimeAsync(60_000)
  expect(myAccount).toHaveBeenCalledTimes(1)
})

// Log out is the shell's own: it asks about unsaved changes before the session
// ends (US-R010), and the menu bar says when it failed.
const logOut = async () => {
  await w.findAll('button').find((b) => b.text() === 'Log out')!.trigger('click')
  await flushPromises()
}

it('logs out', async () => {
  await open()
  await logOut()
  expect(navigateTo).toHaveBeenCalledWith('/login')
})

it('keeps the session until the person has answered for unsaved changes', async () => {
  await open()
  useShell().overlayDirty.value = true
  await logOut()
  expect(signOut).not.toHaveBeenCalled()
})

it('leaves it to the menu bar to say that logging out failed, and can be pressed again', async () => {
  await open()
  signOut.mockRejectedValue(new Error('down'))
  await logOut()
  expect(useShell().logoutFailed.value).toBe(true)
  expect(w.text()).not.toContain('Logout failed')
  expect(w.findAll('button').find((b) => b.text() === 'Log out')!.attributes('disabled')).toBeUndefined()
})

it('has no account to show in development mode', async () => {
  enabled.value = false
  await open()
  expect(w.text()).toContain('Development mode: nobody is signed in.')
  expect(myAccount).not.toHaveBeenCalled()
  expect(w.find('button').exists()).toBe(false)
})
