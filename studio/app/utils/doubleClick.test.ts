import { GTConfirmDialog } from '@grundtone/vue'
import { mount } from '@vue/test-utils'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { h, nextTick, ref } from 'vue'
import { DOUBLE_CLICK_MS, guardDoubleClicks } from './doubleClick'

let stop: () => void
beforeEach(() => {
  vi.useFakeTimers()
  stop = guardDoubleClicks(document)
})
afterEach(() => {
  stop()
  document.body.innerHTML = ''
  vi.useRealTimers()
})

const spot = () => document.querySelector<HTMLElement>('[data-double-click]')
const click = (el: Element, detail = 1) => el.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true, detail, clientX: 300, clientY: 200 }))

/** A dialog that closes on its answer, unless `stays`. */
async function ask(stays = false) {
  const open = ref(true)
  const answered = vi.fn()
  const w = mount(
    () => h(GTConfirmDialog, { open: open.value, title: 'Delete?', confirmLabel: 'Delete', cancelLabel: 'Cancel', transition: 'none', onConfirm: () => { answered(); if (!stays) open.value = false } }),
    { attachTo: document.body },
  )
  await nextTick()
  const button = [...document.querySelectorAll('.gt-modal button')].find((b) => b.textContent?.trim() === 'Delete')!
  return { w, open, answered, button }
}

it('covers the spot that was clicked, for as long as a double-click takes after the dialog', async () => {
  const { w, answered, button } = await ask()
  click(button)
  await nextTick()
  await nextTick()
  expect(answered).toHaveBeenCalledOnce()
  expect(document.querySelector('.gt-modal')).toBeNull()
  expect(spot()!.style).toMatchObject({ position: 'fixed', left: '288px', top: '188px', width: '24px', height: '24px' })
  vi.advanceTimersByTime(DOUBLE_CLICK_MS - 1)
  expect(spot()).not.toBeNull()
  vi.advanceTimersByTime(1)
  expect(spot()).toBeNull()
  w.unmount()
})

it('lies under the dialog while it waits for an answer, however long that takes', async () => {
  const { w, open, button } = await ask(true)
  click(button)
  vi.advanceTimersByTime(5000)
  const under = spot()!
  expect(under.compareDocumentPosition(document.querySelector('.gt-modal')!)).toBe(Node.DOCUMENT_POSITION_FOLLOWING)
  click(button, 2)
  expect(document.querySelectorAll('[data-double-click]')).toHaveLength(1)
  open.value = false
  await nextTick()
  await nextTick()
  expect(spot()).not.toBeNull()
  vi.advanceTimersByTime(DOUBLE_CLICK_MS)
  expect(spot()).toBeNull()
  w.unmount()
})

it('takes no focus when it is pressed', async () => {
  const { w, button } = await ask()
  click(button)
  const press = new MouseEvent('mousedown', { bubbles: true, cancelable: true })
  spot()!.dispatchEvent(press)
  expect(press.defaultPrevented).toBe(true)
  w.unmount()
})

it('leaves the keyboard and clicks outside a dialog alone', async () => {
  const { w, button } = await ask(true)
  click(button, 0)
  expect(spot()).toBeNull()
  const outside = document.body.appendChild(document.createElement('button'))
  click(outside)
  expect(spot()).toBeNull()
  w.unmount()
})
