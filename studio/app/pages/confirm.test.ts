// A confirmation link that no longer works offers the next step (US-R002).
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { beforeEach, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { navigateTo, plugins, resetNuxt, stubNuxt } from '~/test/nuxt'

const toast = vi.hoisted(() => ({ success: vi.fn(), error: vi.fn() }))
vi.mock('@grundtone/vue', async (real) => ({ ...(await real<object>()), useToast: () => toast }))
stubNuxt()
vi.stubGlobal('definePageMeta', vi.fn())
vi.stubGlobal('useHead', vi.fn())
vi.stubGlobal('takeLinkToken', () => 'token')
const answers: Record<string, unknown> = {}
const act = vi.fn(async (action: string, _body: unknown) => answers[action])
const accounts = await import('~/composables/useAccounts')
vi.stubGlobal('useAccounts', () => ({ config: ref({ minPasswordLength: 12 }), loadConfig: vi.fn() }))
vi.stubGlobal('useAccountForm', () => {
  const answer = ref<{ ok: boolean; status: number; code?: string } | null>(null)
  const error = ref('')
  return {
    busy: ref(false), error, answer, formError: error, fieldError: () => '',
    submit: async (action: string, body: unknown) => {
      const a = (await act(action, body)) as { ok: boolean; status: number; code?: string }
      answer.value = a
      error.value = a.ok ? '' : accounts.refusalText((k) => k, a)
      return a
    },
  }
})
const AuthFrame = (await import('~/components/auth/AuthFrame.vue')).default
const Page = (await import('./confirm.vue')).default

let w: VueWrapper
async function confirm(answer: unknown) {
  answers.confirm = answer
  w = mount(Page, { global: { plugins: [plugins], components: { AuthFrame }, mocks: { navigateTo } } })
  await flushPromises()
  await w.get('form').trigger('submit')
  await flushPromises()
}
const button = (name: string) => w.findAll('button').find((b) => b.text() === name)
beforeEach(() => {
  w?.unmount()
  resetNuxt()
  vi.clearAllMocks()
})

it('goes on to Studio once the address is confirmed', async () => {
  await confirm({ ok: true, status: 200, user: { sub: 'u1' } })
  expect(navigateTo).toHaveBeenCalledWith('/')
})

it('offers a new link when this one expired', async () => {
  await confirm({ ok: false, status: 410, code: 'link_expired' })
  expect(w.text()).toContain('This link has expired or was already used.')
  expect(button('Confirm and sign in')).toBeUndefined()
  answers['resend-confirmation'] = { ok: true, status: 202 }
  await button('Send again')!.trigger('click')
  await flushPromises()
  expect(act).toHaveBeenLastCalledWith('resend-confirmation', { token: 'token' })
  expect(toast.success).toHaveBeenCalledWith('Sent again. Check your email.')
})

it('offers to sign in when the link was used', async () => {
  await confirm({ ok: false, status: 410, code: 'link_used' })
  expect(w.text()).toContain('This link was already used. Sign in with the password you chose.')
  expect(button('Send again')).toBeUndefined()
  await button('Sign in')!.trigger('click')
  expect(navigateTo).toHaveBeenCalledWith('/login')
})

it('keeps the form when the password was refused', async () => {
  await confirm({ ok: false, status: 429, code: 'throttled' })
  expect(button('Confirm and sign in')).toBeDefined()
})
