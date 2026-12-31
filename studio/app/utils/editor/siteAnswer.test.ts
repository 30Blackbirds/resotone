import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { SiteAnswer, siteAnswers } from './siteAnswer'

beforeEach(() => void vi.useFakeTimers())
afterEach(() => {
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

it('counts any answer, and a request that fails or takes too long as none', async () => {
  vi.stubGlobal('fetch', vi.fn(async () => ({ type: 'opaque', status: 0 })))
  expect(await siteAnswers('https://site.example')).toBe(true)
  vi.stubGlobal('fetch', vi.fn(async () => Promise.reject(new DOMException('timed out', 'TimeoutError'))))
  expect(await siteAnswers('https://site.example')).toBe(false)
})

it('asks one question at a time, and an answer to a question from before a stop is void', async () => {
  const answers: ((v: boolean) => void)[] = []
  const said: boolean[] = []
  const answered = vi.fn()
  const s = new SiteAnswer(() => new Promise((r) => answers.push(r)), (x) => said.push(x), answered)
  s.start()
  await vi.advanceTimersByTimeAsync(30_000)
  expect(answers).toHaveLength(1)
  s.stop()
  answers[0]!(false)
  await vi.advanceTimersByTimeAsync(0)
  expect(said).toEqual([])

  s.start()
  await vi.advanceTimersByTimeAsync(10_000)
  answers[1]!(false)
  await vi.advanceTimersByTimeAsync(5000)
  answers[2]!(true)
  await vi.advanceTimersByTimeAsync(60_000)
  expect(said).toEqual([true, false])
  expect(answered.mock.calls).toEqual([[true]]) // back after it was silent
  expect(answers).toHaveLength(3) // it answered: nothing more is asked

  s.start()
  await vi.advanceTimersByTimeAsync(10_000)
  answers[3]!(true)
  await vi.advanceTimersByTimeAsync(0)
  expect(answered).toHaveBeenLastCalledWith(false)
})
