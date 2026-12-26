// Where the menu bar shows (US-R100): on every screen but the sign-in screens.
import { mount } from '@vue/test-utils'
import { beforeEach, expect, it, vi } from 'vitest'
import { readFileSync, readdirSync } from 'node:fs'
import { join } from 'node:path'
import { ref } from 'vue'
import { plugins, resetNuxt, route, stubNuxt } from '~/test/nuxt'

stubNuxt()
const enter = vi.fn(async () => {})
vi.stubGlobal('useAuth', () => ({ user: ref(null) }))
vi.stubGlobal('useWorkspace', () => ({ projectOpen: ref(false) }))
const inPlaceOfPage = ref(false)
vi.stubGlobal('useSecondStep', () => ({ inPlaceOfPage }))
vi.stubGlobal('useArrival', () => ({ enter }))
vi.stubGlobal('useHead', vi.fn())
vi.stubGlobal('useShellKeys', vi.fn())
const App = (await import('./app.vue')).default
const make = () =>
  mount(App, { global: { plugins: [plugins], config: { warnHandler: () => {} }, stubs: { NuxtPage: { template: '<p>the page</p>' }, ShellMenuBar: { template: '<header />' }, ShellOverlay: { template: '<aside />' }, ShellSecondStepScreen: { template: '<p>the step</p>' } } } })

beforeEach(() => {
  resetNuxt()
  inPlaceOfPage.value = false
  enter.mockClear()
})

it('US-R100 AC-1: the bar is over a page, and not over a sign-in screen', () => {
  const page = make()
  expect(page.find('header').exists()).toBe(true)
  expect(enter).toHaveBeenCalled()
  enter.mockClear()
  route.meta = { bare: true }
  const signIn = make()
  expect(signIn.text()).toContain('the page')
  expect(signIn.find('header').exists()).toBe(false)
  expect(enter).not.toHaveBeenCalled()
})

it('US-R100 AC-1: the screens without it are those for someone who is not signed in', () => {
  const dir = join(__dirname, 'pages')
  const bare = readdirSync(dir, { recursive: true, encoding: 'utf8' })
    .filter((f) => f.endsWith('.vue') && /definePageMeta\(\{[^}]*bare: true/.test(readFileSync(join(dir, f), 'utf8')))
    .sort()
  expect(bare).toEqual(['confirm-email.vue', 'confirm.vue', 'forgot-password.vue', 'invite.vue', 'login/code.vue', 'login/index.vue', 'login/link.vue', 'reset-password.vue', 'signup.vue'])
})

it('US-R015: the second sign-in step stands in place of the page and the window over it', () => {
  expect(make().find('aside').exists()).toBe(true)
  inPlaceOfPage.value = true
  const w = make()
  expect(w.text()).toContain('the step')
  expect(w.text()).not.toContain('the page')
  expect(w.find('aside').exists()).toBe(false)
  expect(w.find('header').exists()).toBe(true)
})
