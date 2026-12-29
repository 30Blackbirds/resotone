// A session that ended (401) while something is unsaved: the person is asked
// before anything on screen is taken down, with the shell, the workspace and
// app.vue as they are in Studio.
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { defineComponent, h, onBeforeUnmount, onMounted, watch } from 'vue'
import { plugins, resetNuxt, route, stubNuxt, stubShell } from '~/test/nuxt'
import { band, organisation, person, text } from '../../test/fake'

stubNuxt()
vi.stubGlobal('useRuntimeConfig', () => ({ public: {} }))
vi.stubGlobal('useHead', vi.fn())
const { useAuth } = await import('./useAuth')
vi.stubGlobal('useAuth', useAuth)
vi.stubGlobal('useAccounts', () => ({ config: ref(null), loadConfig: async () => null }))
vi.stubGlobal('useSpaces', (await import('./useSpaces')).useSpaces)
const { useResonans } = await import('./useResonans')
vi.stubGlobal('useResonans', useResonans)
const { useSecondStep } = await import('./useSecondStep')
vi.stubGlobal('useSecondStep', useSecondStep)
const { useWorkspace } = await import('./useWorkspace')
vi.stubGlobal('useWorkspace', useWorkspace)
vi.stubGlobal('useArrival', (await import('./useArrival')).useArrival)
const { useShell, useShellKeys } = await stubShell()
vi.stubGlobal('useShellKeys', useShellKeys)
const App = (await import('~/app.vue')).default
const ShellLeaveDialog = (await import('~/components/shell/LeaveDialog.vue')).default

const me = {
  person: { id: 'u1', name: person(0).name },
  orgs: [{ id: 'o1', name: organisation(0).name, role: 'owner', projects: [{ id: 'p1', name: band(0).name, role: 'admin' }] }],
}
const refused = Object.assign(new Error('forbidden'), { statusCode: 403, data: { code: 'second_step_required' } })
const ended = Object.assign(new Error('unauthorised'), { statusCode: 401 })
const fetch = vi.fn(async (url: string): Promise<unknown> => {
  if (url.endsWith('/me')) return me
  if (url.endsWith('/installation')) throw refused
  throw ended
})
vi.stubGlobal('$fetch', fetch)

// A section with something typed in it, on screen for as long as its window is.
const Section = defineComponent({
  setup() {
    const { overlayDirty } = useShell()
    onMounted(() => (overlayDirty.value = true))
    onBeforeUnmount(() => (overlayDirty.value = false))
    return () => h('input', { class: 'section', value: text(0) })
  },
})
const ShellOverlay = defineComponent({
  setup() {
    const { overlay } = useShell()
    return () => (overlay.value ? h(Section) : null)
  },
})

// The sign-in screen stands alone, without the shell.
watch(() => route.path, (path) => (route.meta = { bare: path === '/login' }), { flush: 'sync' })

let w: VueWrapper
beforeEach(async () => {
  resetNuxt()
  localStorage.clear()
  document.body.innerHTML = ''
  route.path = '/page/1'
  route.query = { overlay: 'global' }
  useAuth().signedIn({ sub: 'u1', name: person(0).name })
  localStorage.setItem('resotone.activeProject', JSON.stringify({ id: 'p1', name: band(0).name }))
  const empty = { render: () => null }
  w = mount(App, {
    global: {
      plugins: [plugins],
      components: { ShellOverlay, ShellLeaveDialog },
      stubs: {
        NuxtPage: empty, GTToastContainer: empty, ShellMenuBar: empty, ShellCommandPalette: empty,
        ShellShortcutsDialog: empty, ShellApiReferenceDialog: empty, ShellCreateDialog: empty,
      },
    },
    attachTo: document.body,
  })
  await flushPromises()
  expect(w.find('.section').exists()).toBe(true)
})
afterEach(() => w.unmount())
async function press(name: string) {
  const b = [...document.querySelectorAll('button')].find((x) => x.textContent?.trim() === name)
  expect(b, name).toBeTruthy()
  b!.click()
  await flushPromises()
}

it('keeps a window with unsaved changes on screen while it asks, and when the person stays', async () => {
  const call = expect(useResonans().schema()).rejects.toBe(ended)
  await flushPromises()
  expect(w.find('.section').exists()).toBe(true)
  await press('Stay')
  await call
  expect(w.find('.section').exists()).toBe(true)
  expect(route.path).toBe('/page/1')
})

it('goes to the sign-in screen when the person leaves, and forgets who they were', async () => {
  const call = expect(useResonans().schema()).rejects.toBe(ended)
  await flushPromises()
  await press('Leave')
  await call
  expect(route.path).toBe('/login')
  expect(useAuth().user.value).toBeNull()
  expect(useWorkspace().me.value).toBeNull()
})

it('says over the page that the second sign-in step is needed, and keeps what was typed (US-R015)', async () => {
  await expect(useResonans().installation()).rejects.toBe(refused)
  await flushPromises()
  expect(useSecondStep().dialog.value).toBe(true)
  expect(w.find('.section').exists()).toBe(true)
  expect(route.path).toBe('/page/1')
})

it('says it for a refused upload too (US-R015)', async () => {
  class Refused {
    upload = {}
    status = 403
    responseText = JSON.stringify({ code: 'second_step_required' })
    onload = () => {}
    open() {}
    setRequestHeader() {}
    send() {
      this.onload()
    }
  }
  vi.stubGlobal('XMLHttpRequest', Refused)
  await expect(useResonans().uploadAsset(new File(['x'], 'x.png'))).rejects.toMatchObject({ status: 403 })
  expect(useSecondStep().dialog.value).toBe(true)
})

it('asks the page tree for several types and several documents (US-R235)', async () => {
  const answer = { documents: [], total: 0 }
  fetch.mockResolvedValueOnce(answer)
  await expect(useResonans().editor.findDocuments({ q: 'a b', type: ['album', 'page'], limit: 20, globals: true })).resolves.toEqual(answer)
  expect(fetch.mock.lastCall![0]).toMatch(/\/documents\/tree\?q=a\+b&type=album&type=page&limit=20&globals=true$/)
  fetch.mockResolvedValueOnce(answer)
  await expect(useResonans().editor.tree({ ids: ['1', '2'] })).resolves.toEqual([])
  expect(fetch.mock.lastCall![0]).toMatch(/\/documents\/tree\?id=1&id=2$/)
})
