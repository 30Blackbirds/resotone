// Unsaved changes are asked about once, before anything is left or switched
// (US-R010, US-R101, US-R130): the page's, the window's over it, or both.
import { beforeEach, describe, expect, it } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { defineComponent, h, nextTick, ref } from 'vue'
import { navigateTo, resetNuxt, route, router, stubNuxt } from '~/test/nuxt'

stubNuxt()
const { mayLeavePage, stayOnPage, useLeaveGuard, useLeaveQuestion, useOverlayDirty } = await import('./useLeaveGuard')

const dirty = ref(false)
let question!: ReturnType<typeof useLeaveQuestion>
let guard!: ReturnType<typeof useLeaveGuard>
const Editor = defineComponent({ setup: () => ((guard = useLeaveGuard(dirty)), () => h('div')) })

/** Studio with a page in the editor. */
function studio() {
  const editor = ref(true)
  const w = mount(defineComponent({ setup: () => ((question = useLeaveQuestion()), () => (editor.value ? h(Editor) : null)) }))
  return { w, closeEditor: () => ((editor.value = false), nextTick()) }
}
let w: VueWrapper
let closeEditor: () => Promise<void>
const closeTab = () => window.dispatchEvent(new Event('beforeunload', { cancelable: true }))
async function answer(leave: boolean) {
  question.settle(leave)
  await flushPromises()
}

beforeEach(() => {
  w?.unmount()
  resetNuxt()
  route.path = '/page/1'
  dirty.value = false
  ;({ w, closeEditor } = studio())
})

describe('a page with unsaved changes', () => {
  it('asks nothing when nothing changed', async () => {
    expect(await mayLeavePage()).toBe(true)
    await navigateTo('/page/2')
    expect(route.path).toBe('/page/2')
  })

  it('stays or leaves as answered, and asks again next time', async () => {
    dirty.value = true
    for (const [leave, path] of [[false, '/page/1'], [true, '/page/2'], [false, '/page/2']] as const) {
      const going = navigateTo(path === '/page/2' && !leave ? '/page/3' : '/page/2')
      expect(question.asking.value).toBe('page')
      await answer(leave)
      await going
      expect(route.path).toBe(path)
      expect(question.asking.value).toBeNull()
    }
  })

  it('is not left by another view of it, or by a window opening over it', async () => {
    dirty.value = true
    await router.replace({ query: { view: 'form' } })
    await router.push({ query: { view: 'form', overlay: 'media' } })
    await router.push({ query: { view: 'form' } })
    expect(question.asking.value).toBeNull()
    expect(route.query).toEqual({ view: 'form' })
  })

  it('is asked about once when a project is switched', async () => {
    dirty.value = true
    const asked = mayLeavePage()
    await answer(true)
    expect(await asked).toBe(true)
    expect(closeTab()).toBe(true)
    await navigateTo('/content')
    expect(route.path).toBe('/content')
    // That was it: the next way out asks.
    void navigateTo('/')
    expect(question.asking.value).toBe('page')
    await answer(false)
  })

  it('is asked about again when it was not left after all', async () => {
    dirty.value = true
    const asked = mayLeavePage()
    await answer(true)
    await asked
    stayOnPage()
    void navigateTo('/')
    expect(question.asking.value).toBe('page')
    await answer(false)
  })

  it('takes one "stay" for every call that finds the project gone, until nothing is unsaved', async () => {
    dirty.value = true
    const asked = mayLeavePage({ askOnce: true })
    await answer(false)
    expect(await asked).toBe(false)
    expect(await mayLeavePage({ askOnce: true })).toBe(false)
    // A way out the person takes themselves still asks.
    void navigateTo('/')
    expect(question.asking.value).toBe('page')
    await answer(false)
    dirty.value = false
    await nextTick()
    dirty.value = true
    void mayLeavePage({ askOnce: true })
    expect(question.asking.value).toBe('page')
    await answer(false)
  })

  it('is asked about once however often the same way out is taken', async () => {
    dirty.value = true
    const first = mayLeavePage()
    await answer(true)
    expect(await first).toBe(true)
    expect(await mayLeavePage()).toBe(true)
    await navigateTo('/login')
    expect(route.path).toBe('/login')
  })

  it('is asked about again when the browser brings it back as it was left', async () => {
    dirty.value = true
    const asked = mayLeavePage()
    await answer(true)
    await asked
    window.dispatchEvent(new Event('pageshow'))
    expect(closeTab()).toBe(false)
  })

  it('takes a second way out as "stay" for the first', async () => {
    dirty.value = true
    const first = mayLeavePage()
    const second = mayLeavePage()
    await answer(true)
    expect(await first).toBe(false)
    expect(await second).toBe(true)
  })

  it('may go once it is released or closed', async () => {
    dirty.value = true
    guard.release()
    await navigateTo('/content')
    expect(route.path).toBe('/content')
    await closeEditor()
    expect(await mayLeavePage()).toBe(true)
  })
})

describe('a window with unsaved changes', () => {
  beforeEach(() => {
    route.query = { overlay: 'global', tab: 'site' }
    useOverlayDirty().value = true
  })

  it("is asked about when the browser's Back closes it", async () => {
    // Back is a change of address that no button of Studio started.
    void router.push({ query: {} })
    expect(question.asking.value).toBe('overlay')
    await answer(false)
    expect(route.query.overlay).toBe('global')
    void router.push({ query: {} })
    await answer(true)
    expect(route.query.overlay).toBeUndefined()
  })

  it('is not left by its own tabs', async () => {
    await router.replace({ query: { overlay: 'global', tab: 'footer' } })
    expect(route.query.tab).toBe('footer')
  })

  it('is asked about once together with the page under it', async () => {
    dirty.value = true
    const going = navigateTo('/content')
    expect(question.asking.value).toBe('page')
    await answer(true)
    await going
    expect(route.path).toBe('/content')
  })

  it('takes "stay" only until the window is discarded', async () => {
    const asked = mayLeavePage({ askOnce: true })
    await answer(false)
    expect(await asked).toBe(false)
    useOverlayDirty().value = false
    await nextTick()
    expect(await mayLeavePage({ askOnce: true })).toBe(true)
  })

  it('leaves the page under it out when only the window closes', async () => {
    dirty.value = true
    useOverlayDirty().value = false
    await router.push({ query: {} })
    expect(route.query).toEqual({})
  })
})

it.each([
  ['the page', () => (dirty.value = true)],
  ['the window over it', () => (useOverlayDirty().value = true)],
])('warns when the tab is closed, only while there are changes: %s', (_, change) => {
  expect(closeTab()).toBe(true)
  change()
  expect(closeTab()).toBe(false)
  w.unmount()
  expect(closeTab()).toBe(true)
})
