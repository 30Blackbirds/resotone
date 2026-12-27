// Forgot password: the link can be sent again (US-R005 AC-7), and without mail
// the page names who can help (US-R381 AC-4).
import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, expect, it, vi } from 'vitest'
import { answers, offers, press, raw, stubAccounts } from '~/test/accounts'
import { plugins, resetNuxt, stubNuxt } from '~/test/nuxt'
import { person } from '../../test/fake'

const toast = vi.hoisted(() => ({ success: vi.fn(), error: vi.fn() }))
vi.mock('@grundtone/vue', async (real) => ({ ...(await real<object>()), useToast: () => toast }))
stubNuxt()
const components = await stubAccounts()
const Page = (await import('./forgot-password.vue')).default
const EMAIL = person(0).email

async function open() {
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

it('sends the link again to the same address, and never says whether an account uses it', async () => {
  const w = await open()
  await w.get('input[type="email"]').setValue(EMAIL)
  answers(202)
  await w.get('form').trigger('submit')
  await flushPromises()
  expect(w.text()).toContain(`If an account uses ${EMAIL}`)
  answers(202)
  await press(w, 'Send again')
  expect(raw).toHaveBeenLastCalledWith('/auth/account/forgot-password', expect.objectContaining({ body: { email: EMAIL } }))
  expect(toast.success).toHaveBeenCalledWith('Sent again. Check your email.')
})

it('asks for the administrator where no mail can be sent, with the support address when there is one', async () => {
  offers({ email: false, supportAddress: person(2).email })
  const w = await open()
  expect(w.find('form').exists()).toBe(false)
  expect(w.text()).toContain('Ask the administrator of this installation')
  expect(w.text()).toContain(`Write to ${person(2).email}.`)
  resetNuxt()
  offers({ email: false })
  const bare = (await open()).text()
  expect(bare).toContain('Ask the administrator of this installation')
  expect(bare).not.toContain('Write to')
})
