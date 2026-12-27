// The sign-in screen: a mailed link that can be sent again (US-R005 AC-7), and
// what it says when single sign-on does not work (US-R382 AC-4).
import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { answers, offers, press, raw, stubAccounts } from '~/test/accounts'
import { plugins, resetNuxt, route, stubNuxt } from '~/test/nuxt'
import { organisation, person } from '../../../test/fake'

const toast = vi.hoisted(() => ({ success: vi.fn(), error: vi.fn() }))
vi.mock('@grundtone/vue', async (real) => ({ ...(await real<object>()), useToast: () => toast }))
stubNuxt()
const signIn = vi.fn()
vi.stubGlobal('useAuth', () => ({ enabled: ref(true), ready: ref(true), refresh: vi.fn(), signIn, signedIn: vi.fn() }))
const components = await stubAccounts()
const Page = (await import('./index.vue')).default
const EMAIL = person(0).email

async function open(query: Record<string, string> = {}) {
  route.query = query
  const w = mount(Page, { global: { plugins: [plugins], components } })
  await flushPromises()
  return w
}

beforeEach(() => {
  resetNuxt()
  vi.clearAllMocks()
  raw.mockReset()
  offers({})
})

describe('US-R005 AC-7: Check your email', () => {
  async function asked() {
    const w = await open()
    await w.get('input[type="email"]').setValue(EMAIL)
    answers(202)
    await press(w, 'Email me a sign-in link')
    expect(w.text()).toContain('Check your email')
    return w
  }

  it('sends the link again to the same address', async () => {
    const w = await asked()
    answers(202)
    await press(w, 'Send again')
    expect(raw).toHaveBeenCalledTimes(2)
    expect(raw).toHaveBeenLastCalledWith('/auth/account/email-link', expect.objectContaining({ body: { email: EMAIL } }))
    expect(toast.success).toHaveBeenCalledWith('Sent again. Check your email.')
    expect(w.text()).toContain('Check your email')
  })

  it('says how long to wait after too many, which is not about an account', async () => {
    const w = await asked()
    answers(429, { code: 'throttled' }, { 'retry-after': '600' })
    await press(w, 'Send again')
    expect(toast.error).toHaveBeenCalledWith('Too many attempts. Try again in 10 min.')
    expect(toast.success).not.toHaveBeenCalled()
  })
})

it('US-R382 AC-1: the button carries the provider\'s name when it has one', async () => {
  const buttons = async () => (await open()).findAll('button').map((b) => b.text())
  offers({ sso: true, ssoName: organisation(1).name })
  expect(await buttons()).toContain(`Continue with ${organisation(1).name}`)
  offers({ sso: true })
  resetNuxt()
  expect(await buttons()).toContain('Continue with single sign-on')
})

describe('US-R382 AC-4: the provider is down', () => {
  const alert = (w: Awaited<ReturnType<typeof open>>) => w.get('[role="alert"]').text()

  it('says so, and that a password still works, with the form for it', async () => {
    offers({ sso: true })
    const w = await open({ reason: 'provider', next: '/content' })
    expect(alert(w)).toContain('Single sign-on does not work right now')
    expect(alert(w)).toContain('Signing in with a password still works.')
    expect(w.find('input[type="password"]').exists()).toBe(true)
    await press(w, 'Continue with single sign-on')
    expect(signIn).toHaveBeenCalledWith('/content')
  })

  it('does not offer a password where there is none', async () => {
    offers({ sso: true, accounts: false })
    expect(alert(await open({ reason: 'provider' }))).not.toContain('password')
  })
})
