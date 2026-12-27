// The sign-in screens over a fake editor server: the real composables, the
// real frame and "Check your email", and the answers a test gives.
import { flushPromises } from '@vue/test-utils'
import { vi } from 'vitest'
import type { AuthConfig } from '~/composables/useAccounts'
import { organisation } from '../../test/fake'

/** One action posted to /auth/account/{action}, as `raw` gets it. */
export const raw = vi.fn()
const get = vi.fn()
let config: Partial<AuthConfig>

export const answers = (status: number, data: object = {}, headers: Record<string, string> = {}) =>
  raw.mockResolvedValueOnce({ ok: status < 300, status, _data: data, headers: new Headers(headers) })
/** What the installation offers, for the next page that is mounted. */
export const offers = (c: Partial<AuthConfig>) => {
  config = { installation: organisation(0).name, accounts: true, email: true, selfRegistration: false, sso: false, organisationCreation: false, minPasswordLength: 12, ...c }
}

export async function stubAccounts() {
  offers({})
  get.mockImplementation(async () => config)
  vi.stubGlobal('$fetch', Object.assign(get, { raw }))
  vi.stubGlobal('definePageMeta', vi.fn())
  vi.stubGlobal('useHead', vi.fn())
  for (const [name, fn] of Object.entries(await import('~/composables/useAccounts'))) vi.stubGlobal(name, fn)
  return {
    AuthFrame: (await import('~/components/auth/AuthFrame.vue')).default,
    AuthCheckEmail: (await import('~/components/auth/CheckEmail.vue')).default,
    AuthSignInForm: (await import('~/components/auth/SignInForm.vue')).default,
  }
}

type Page = { findAll: (s: string) => { text: () => string; trigger: (e: string) => Promise<unknown> }[] }
export async function press(w: Page, name: string) {
  await w.findAll('button').find((b) => b.text() === name)!.trigger('click')
  await flushPromises()
}
