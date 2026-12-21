// What a test needs of Nuxt to run Studio's composables and components:
// Vue's own functions under the names Nuxt auto-imports, a router that only
// changes the address, useState, and the English useT. Everything else a test
// stubs itself, so it says what it stands on.
import * as vue from 'vue'
import { vi } from 'vitest'
import { GT_ICON_REGISTRY_KEY } from '@grundtone/vue'
import { STUDIO_ICONS } from '~/utils/icons'

const VUE = [
  'ref',
  'computed',
  'watch',
  'watchEffect',
  'reactive',
  'readonly',
  'shallowRef',
  'onMounted',
  'onBeforeUnmount',
  'nextTick',
  'inject',
  'provide',
  'useId',
] as const

export const route = vue.reactive({ path: '/content', query: {} as Record<string, unknown>, meta: {} as Record<string, unknown> })
export const router = {
  push: vi.fn(async (to: { path?: string; query?: Record<string, unknown> }) => {
    if (to.path) route.path = to.path
    route.query = { ...(to.query ?? {}) }
  }),
  replace: vi.fn(async (to: { path?: string; query?: Record<string, unknown> }) => {
    if (to.path) route.path = to.path
    route.query = { ...(to.query ?? {}) }
  }),
}
export const navigateTo = vi.fn(async (to: string | { path: string }) => {
  route.path = typeof to === 'string' ? to : to.path
  route.query = {}
})
export const track = vi.fn()
const states = new Map<string, vue.Ref<unknown>>()

/** English text with {params} filled in, as useT gives it with no Danish. */
export const t = (key: string, params?: Record<string, string | number>) =>
  key.replace(/\{(\w+)\}/g, (_, k: string) => String(params?.[k] ?? `{${k}}`))

export function stubNuxt() {
  for (const name of VUE) vi.stubGlobal(name, vue[name])
  vi.stubGlobal('useRoute', () => route)
  vi.stubGlobal('useRouter', () => router)
  vi.stubGlobal('navigateTo', navigateTo)
  vi.stubGlobal('track', track)
  vi.stubGlobal('useT', () => ({ locale: 'en', t }))
  vi.stubGlobal('useState', <T>(key: string, init: () => T) => {
    if (!states.has(key)) states.set(key, vue.ref(init()) as vue.Ref<unknown>)
    return states.get(key) as vue.Ref<T>
  })
}

/** A fresh address and fresh state for each test. */
export function resetNuxt() {
  states.clear()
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
