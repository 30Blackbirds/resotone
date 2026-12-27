// What the page behind a mailed link offers when the link is past its time
// (US-R005).
import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { navigateTo, plugins, resetNuxt, stubNuxt } from '~/test/nuxt'
import type { AccountAction } from '~/composables/useAccounts'

const toast = vi.hoisted(() => ({ success: vi.fn(), error: vi.fn() }))
vi.mock('@grundtone/vue', async (real) => ({ ...(await real<object>()), useToast: () => toast }))
stubNuxt()
const { takeLinkToken, useAccountForm, useSendAgain } = await import('~/composables/useAccounts')
vi.stubGlobal('takeLinkToken', takeLinkToken)
// Studio's own server, which answers for the API.
const raw = vi.fn()
vi.stubGlobal('$fetch', Object.assign(vi.fn(), { raw }))
vi.stubGlobal('useAuth', () => ({ signedIn: vi.fn() }))
const answers = (status: number, data: object = {}) =>
  raw.mockResolvedValueOnce({ ok: status < 300, status, _data: data, headers: new Headers() })
vi.stubGlobal('useAccountForm', useAccountForm)
vi.stubGlobal('useSendAgain', useSendAgain)
const LinkLanding = (await import('./LinkLanding.vue')).default

const TOKEN = 'a'.repeat(43)
async function land(code: string, again?: AccountAction) {
  history.replaceState(null, '', `/login/link#${TOKEN}`)
  answers(410, { code })
  const w = mount(LinkLanding, { props: { action: 'redeem-link', heading: 'Sign in', again }, global: { plugins: [plugins], stubs: { AuthFrame: { template: '<div><slot /></div>' } } } })
  await flushPromises()
  return w
}
const sendAgain = (w: Awaited<ReturnType<typeof land>>) => w.findAll('button').find((b) => b.text() === 'Send again')

beforeEach(() => {
  resetNuxt()
  vi.clearAllMocks()
})

it('US-R016 AC-3: a link of an account with an app goes to the page that asks for the code', async () => {
  history.replaceState(null, '', `/login/link#${TOKEN}`)
  answers(200, { secondStep: true })
  const w = mount(LinkLanding, { props: { action: 'redeem-link', heading: 'Sign in' }, global: { plugins: [plugins], stubs: { AuthFrame: { template: '<div><slot /></div>' } } } })
  await flushPromises()
  expect(navigateTo.mock.calls).toEqual([[{ path: '/login/code', query: { next: '/' } }]])
  expect(w.emitted('done')).toBeUndefined()
})

describe('US-R005 AC-3: a sign-in link past its time', () => {
  it('says so, and is sent again to the address the old one was for', async () => {
    const w = await land('link_expired', 'email-link')
    expect(w.get('[role="alert"]').text()).toContain('This link has expired or was already used')
    answers(202)
    await sendAgain(w)!.trigger('click')
    await flushPromises()
    expect(raw).toHaveBeenLastCalledWith('/auth/account/email-link', expect.objectContaining({ body: { token: TOKEN } }))
    expect(toast.success).toHaveBeenCalledWith('Sent again. Check your email.')
  })

  it('says why when it could not be sent', async () => {
    const w = await land('link_expired', 'email-link')
    answers(501, { code: 'no_mail' })
    await sendAgain(w)!.trigger('click')
    await flushPromises()
    expect(toast.error).toHaveBeenCalledWith('This installation cannot send email.')
    expect(toast.success).not.toHaveBeenCalled()
  })

  it('is not offered for a link that is not one, or that cannot be sent again', async () => {
    expect(sendAgain(await land('link_invalid', 'email-link'))).toBeUndefined()
    expect(sendAgain(await land('link_expired'))).toBeUndefined()
  })
})
