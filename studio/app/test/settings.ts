// Opens a page of Project settings in a test, attached to the document so that
// focus and the dialogs work. The test stubs the API; the role is here.
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { vi } from 'vitest'
import { defineComponent, h, ref, Suspense, type Component } from 'vue'
import type { useLeaveQuestion } from '~/composables/useLeaveGuard'
import { band, organisation, person } from '../../test/fake'
import { plugins, resetNuxt, stubShell } from './nuxt'

export const project = { id: 'p1', name: band(0).name, orgId: 'o1', role: 'admin' as const }
export const org = { id: 'o1', name: organisation(0).name, role: 'member', canCreateProject: false, projects: [project] }
export const role = ref<string | null>('admin')
export const signedIn = ref(true)
export const loadMe = vi.fn(async () => {})

export async function stubSettings() {
  vi.stubGlobal('useWorkspace', () => ({ org: ref(org), orgs: ref([org]), project: ref(project), role, me: ref({ person: { id: 'me', displayName: person(0).name } }), projectOpen: ref(true), loadMe }))
  vi.stubGlobal('useAuth', () => ({ enabled: signedIn }))
  vi.stubGlobal('useAsyncData', async (_: string, get: () => Promise<unknown>) => {
    const [data, error] = [ref<unknown>(null), ref<unknown>(null)]
    const refresh = () => get().then((d) => ((data.value = d), (error.value = null)), (e) => ((data.value = null), (error.value = e)))
    await refresh()
    return { data, error, refresh }
  })
  await stubShell()
}

let w: VueWrapper | undefined
/** The question asked before unsaved changes are lost. */
export let leaving: ReturnType<typeof useLeaveQuestion>
export async function openPage(page: Component, components: Record<string, Component> = {}) {
  const guard = await import('~/composables/useLeaveGuard')
  const Shell = defineComponent({
    setup() {
      leaving = guard.useLeaveQuestion()
      return () => h(Suspense, null, { default: () => h(page) })
    },
  })
  w = mount(Shell, { attachTo: document.body, global: { plugins: [plugins], components } })
  await flushPromises()
  return w
}
/** What a page shows to who may not change it, by its label. */
export const facts = (w: VueWrapper) => Object.fromEntries(w.findAll('dt').map((d, i) => [d.text(), w.findAll('dd')[i]!.text()]))
export function resetSettings() {
  w?.unmount()
  document.body.innerHTML = ''
  resetNuxt()
  role.value = 'admin'
  signedIn.value = true
  loadMe.mockClear()
}
