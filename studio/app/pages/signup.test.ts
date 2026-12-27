// The sign-up screen promises an organisation only where one can be made (US-R020).
import { mount } from '@vue/test-utils'
import { expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { plugins, stubNuxt } from '~/test/nuxt'

stubNuxt()
vi.stubGlobal('definePageMeta', vi.fn())
vi.stubGlobal('useHead', vi.fn())
vi.stubGlobal('nextPath', () => '/')
const config = ref<unknown>(null)
vi.stubGlobal('useAccounts', () => ({ config, loadConfig: vi.fn() }))
vi.stubGlobal('useSendAgain', () => ({ busy: ref(false), sendAgain: vi.fn() }))
const AuthFrame = (await import('~/components/auth/AuthFrame.vue')).default
const Page = (await import('./signup.vue')).default
const PROMISE = 'You can create an organisation once you are in'

it.each([
  [true, true],
  [false, false],
])('with creation open: %s, the promise is there: %s', (organisationCreation, there) => {
  config.value = { selfRegistration: true, organisationCreation }
  const w = mount(Page, { global: { plugins: [plugins], components: { AuthFrame }, stubs: { AuthSignUpForm: true } } })
  expect(w.text().includes(PROMISE)).toBe(there)
})
