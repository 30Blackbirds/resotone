// Following what the server works on, until it is done or nobody looks.
import { mount } from '@vue/test-utils'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { h } from 'vue'
import { stubNuxt } from '~/test/nuxt'

stubNuxt()
const { useFollow } = await import('./useFollow')
const ask = vi.fn<() => Promise<boolean>>()
const start = () => mount({ setup: () => (useFollow(ask)(), () => h('div')) })
const later = () => vi.advanceTimersByTimeAsync(2000)

beforeEach(() => {
  vi.useFakeTimers()
  ask.mockReset()
})
afterEach(() => vi.useRealTimers())

it('asks until it is done, also after an answer that failed', async () => {
  ask.mockResolvedValueOnce(true).mockRejectedValueOnce(new Error('down')).mockResolvedValue(false)
  start()
  expect(ask).not.toHaveBeenCalled()
  for (let i = 0; i < 5; i++) await later()
  expect(ask).toHaveBeenCalledTimes(3)
})

it('stops when the component is gone, also while it waits for an answer', async () => {
  let answer = (_: boolean) => {}
  ask.mockImplementation(() => new Promise((r) => (answer = r)))
  const w = start()
  await later()
  w.unmount()
  answer(true)
  await later()
  expect(ask).toHaveBeenCalledOnce()
})
