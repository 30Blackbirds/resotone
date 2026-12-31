// What a test needs of Nuxt to run Studio's composables and components:
// Vue's own functions under the names Nuxt auto-imports, a router that only
// changes the address, useState, and the English useT. Everything else a test
// stubs itself, so it says what it stands on.
import * as vue from 'vue'
import { vi } from 'vitest'
import { GT_ICON_REGISTRY_KEY } from '@grundtone/vue'
import { useCopyReady } from '~/composables/useCopyReady'
import { useFollow } from '~/composables/useFollow'
import { formatAgo, formatDate } from '~/composables/useT'
import { STUDIO_ICONS } from '~/utils/icons'

const VUE = [
  'ref',
  'computed',
  'watch',
  'watchEffect',
  'reactive',
  'readonly',
  'shallowRef',
  'shallowReactive',
  'toRaw',
  'toValue',
  'onMounted',
  'onBeforeUnmount',
  'nextTick',
  'inject',
  'provide',
  'useId',
  'useTemplateRef',
  'useAttrs',
  'defineAsyncComponent',
  'h',
] as const

export const route = vue.reactive({ path: '/content', query: {} as Record<string, unknown>, meta: {} as Record<string, unknown> })
type Address = { path?: string; query?: Record<string, unknown> }
type Target = Required<Address>
const before = new Set<(to: Target, from: Target) => unknown>()
const after = new Set<() => void>()
const listen = <T>(to: Set<T>) => (fn: T) => {
  to.add(fn)
  return () => void to.delete(fn)
}
/** Changes the address unless a guard says no; then, as vue-router does, it
 *  answers with the failure. */
async function go(address: Address) {
  const to = { path: address.path ?? route.path, query: { ...address.query } }
  const from = { path: route.path, query: { ...route.query } }
  let failure: Error | undefined
  for (const guard of before) if ((await guard(to, from)) === false) failure = new Error('navigation aborted')
  if (!failure) Object.assign(route, to)
  for (const done of after) done()
  return failure
}
export const router = { push: vi.fn(go), replace: vi.fn(go), beforeEach: listen(before), afterEach: listen(after) }
export const navigateTo = vi.fn((to: string | (Address & { path: string })) => go(typeof to === 'string' ? { path: to } : to))
export const track = vi.fn()
/** What the server says about signing in and mail; null until it is read. */
export const accounts = vue.ref<{ email: boolean } | null>(null)
const states = new Map<string, vue.Ref<unknown>>()

/** English text with {params} filled in, as useT gives it with no Danish. */
export const t = (key: string, params?: Record<string, string | number>) =>
  key.replace(/\{(\w+)\}/g, (_, k: string) => String(params?.[k] ?? `{${k}}`))

export function stubNuxt() {
  for (const name of VUE) vi.stubGlobal(name, vue[name])
  vi.stubGlobal('useFollow', useFollow)
  vi.stubGlobal('useCopyReady', useCopyReady)
  vi.stubGlobal('useRoute', () => route)
  vi.stubGlobal('useRouter', () => router)
  vi.stubGlobal('navigateTo', navigateTo)
  vi.stubGlobal('track', track)
  vi.stubGlobal('definePageMeta', vi.fn())
  // An installation in English and no project open; a test that needs more
  // stubs its own.
  vi.stubGlobal('useInstallation', () => ({ info: vue.ref({ defaultLocale: 'en' }) }))
  vi.stubGlobal('useAccounts', () => ({ config: accounts }))
  vi.stubGlobal('useWorkspace', () => ({ project: vue.ref(null), role: vue.ref(null) }))
  vi.stubGlobal('useT', () => ({ locale: vue.ref('en'), t, date: (iso?: string) => formatDate('en', iso), ago: (iso: string) => formatAgo('en', iso), dateTime: (iso?: string, zone?: string) => formatDate('en', iso, true, zone) }))
  vi.stubGlobal('useState', <T>(key: string, init: () => T) => {
    if (!states.has(key)) states.set(key, vue.ref(init()) as vue.Ref<unknown>)
    return states.get(key) as vue.Ref<T>
  })
}

/** What the API answers for a project's languages; none is one that never chose. */
export const readLanguages = (locales: string[] = []) => ({
  locales: locales.length ? locales : ['en'],
  defaultLocale: locales.length && !locales.includes('en') ? locales[0]! : 'en',
  fallback: true,
  chosen: locales.length > 0,
})

/** A fresh address and fresh state for each test. */
export function resetNuxt() {
  states.clear()
  accounts.value = null
  route.path = '/content'
  route.query = {}
  route.meta = {}
  router.push.mockClear()
  router.replace.mockClear()
  navigateTo.mockClear()
  track.mockClear()
}

/** The plugins a mounted component needs: grundtone's icons. */
export const plugins = {
  install(app: vue.App) {
    app.provide(GT_ICON_REGISTRY_KEY, STUDIO_ICONS)
  },
}

/** The real useShell and useEditorCommands as globals, for components that
 *  use them; the test stubs useWorkspace and useAuth under them. */
export async function stubShell() {
  const shell = await import('~/composables/useShell')
  vi.stubGlobal('useShell', shell.useShell)
  vi.stubGlobal('useEditorCommands', shell.useEditorCommands)
  return shell
}
