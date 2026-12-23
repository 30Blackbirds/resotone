// Unsaved changes are asked about once, before anything is left or switched
// (US-R130).
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { defineComponent, h, nextTick, ref } from 'vue'
import { stubNuxt } from '~/test/nuxt'

type Guard = (to: { path: string }, from: { path: string }) => boolean | Promise<boolean>
let leave: Guard
let update: Guard
stubNuxt()
vi.stubGlobal('onBeforeRouteLeave', (fn: Guard) => (leave = fn))
vi.stubGlobal('onBeforeRouteUpdate', (fn: Guard) => (update = fn))
const { mayLeavePage, useLeaveGuard } = await import('./useLeaveGuard')

const dirty = ref(false)
const page = { path: '/page/1' }
const other = { path: '/page/2' }

function make() {
  let guard!: ReturnType<typeof useLeaveGuard>
  const w = mount(defineComponent({ setup: () => ((guard = useLeaveGuard(dirty)), () => h('div')) }))
  return { w, guard }
}
beforeEach(() => {
  dirty.value = false
})

describe('useLeaveGuard', () => {
  it('asks nothing when nothing changed', async () => {
    const { w, guard } = make()
    expect(await leave(other, page)).toBe(true)
    expect(await mayLeavePage()).toBe(true)
    expect(guard.asking.value).toBe(false)
    w.unmount()
  })

  it('stays or leaves as answered, and asks again next time', async () => {
    const { w, guard } = make()
    dirty.value = true
    for (const answer of [false, true, false]) {
      const asked = Promise.resolve(update(other, page))
      expect(guard.asking.value).toBe(true)
      guard.settle(answer)
      expect(await asked).toBe(answer)
      expect(guard.asking.value).toBe(false)
    }
    expect(await update(page, page)).toBe(true)
    w.unmount()
  })

  it('does not ask twice when a project is switched', async () => {
    const { w, guard } = make()
    dirty.value = true
    const asked = mayLeavePage()
    guard.settle(true)
    expect(await asked).toBe(true)
    expect(await leave(other, page)).toBe(true)
    w.unmount()
  })

  it('takes one "stay" for every call that finds the project gone, until nothing is unsaved', async () => {
    const { w, guard } = make()
    dirty.value = true
    const asked = mayLeavePage({ askOnce: true })
    guard.settle(false)
    expect(await asked).toBe(false)
    void mayLeavePage({ askOnce: true })
    expect(guard.asking.value).toBe(false)
    // A way out the person takes themselves still asks.
    void leave(other, page)
    expect(guard.asking.value).toBe(true)
    guard.settle(false)
    dirty.value = false
    await nextTick()
    dirty.value = true
    void mayLeavePage({ askOnce: true })
    expect(guard.asking.value).toBe(true)
    w.unmount()
  })

  it('takes a second way out as "stay" for the first', async () => {
    const { w, guard } = make()
    dirty.value = true
    const first = Promise.resolve(leave(other, page))
    const second = Promise.resolve(leave(other, page))
    guard.settle(true)
    expect(await first).toBe(false)
    expect(await second).toBe(true)
    w.unmount()
  })

  it('warns when the tab is closed, only while there are changes', () => {
    const { w } = make()
    const close = () => window.dispatchEvent(new Event('beforeunload', { cancelable: true }))
    expect(close()).toBe(true)
    dirty.value = true
    expect(close()).toBe(false)
    w.unmount()
    expect(close()).toBe(true)
  })

  it('lets a released or closed page go', async () => {
    const { w, guard } = make()
    dirty.value = true
    guard.release()
    expect(await leave(other, page)).toBe(true)
    w.unmount()
    expect(await mayLeavePage()).toBe(true)
  })
})
