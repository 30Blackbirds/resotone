// Reading again while an outcome is open: every 15 seconds, for ten minutes at
// most, and only while somebody looks.
import { mount } from '@vue/test-utils'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { defineComponent, h, ref } from 'vue'
import { stubNuxt } from '~/test/nuxt'

stubNuxt()
const { useReread } = await import('./useReread')
const waiting = ref('')
const read = vi.fn()
const Page = defineComponent({ setup: () => (useReread(() => waiting.value, read), () => h('div')) })
let w: ReturnType<typeof mount>

beforeEach(() => {
  vi.useFakeTimers()
  read.mockClear()
  waiting.value = 'a'
  w = mount(Page)
})
afterEach(() => {
  w.unmount()
  vi.restoreAllMocks()
  vi.useRealTimers()
})

it('stops after ten minutes, and starts again for something new', async () => {
  await vi.advanceTimersByTimeAsync(60 * 60_000)
  expect(read).toHaveBeenCalledTimes(40)
  waiting.value = 'b'
  await vi.advanceTimersByTimeAsync(15_000)
  expect(read).toHaveBeenCalledTimes(41)
})

it('stops when the outcome is known, and when the page is left', async () => {
  await vi.advanceTimersByTimeAsync(15_000)
  waiting.value = ''
  await vi.advanceTimersByTimeAsync(60_000)
  expect(read).toHaveBeenCalledTimes(1)
  waiting.value = 'c'
  await vi.advanceTimersByTimeAsync(0)
  w.unmount()
  await vi.advanceTimersByTimeAsync(60_000)
  expect(read).toHaveBeenCalledTimes(1)
})

it('asks nothing while the page is out of view', async () => {
  const seen = vi.spyOn(document, 'visibilityState', 'get').mockReturnValue('hidden')
  await vi.advanceTimersByTimeAsync(30_000)
  expect(read).not.toHaveBeenCalled()
  seen.mockReturnValue('visible')
  await vi.advanceTimersByTimeAsync(15_000)
  expect(read).toHaveBeenCalledTimes(1)
})
