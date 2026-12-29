import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { focusField } from './focusField'

// The cursor in a field of a tab that is about to open (US-R132).
const field = (path: string) => `<div data-field-path="${path}"><input></div>`

describe('focusField', () => {
  const scrolled = vi.fn()
  beforeEach(() => {
    vi.useFakeTimers()
    Element.prototype.scrollIntoView = scrolled // jsdom has none
  })
  afterEach(() => {
    vi.useRealTimers()
    scrolled.mockReset()
    document.body.innerHTML = ''
  })

  it('waits for the field to be drawn', async () => {
    const done = focusField(() => document.body, 'body.0.title')
    await vi.advanceTimersByTimeAsync(100)
    expect(scrolled).not.toHaveBeenCalled()
    document.body.innerHTML = field('body.0.title')
    await vi.advanceTimersByTimeAsync(50)
    await done
    expect(document.activeElement).toBe(document.querySelector('input'))
  })

  it('moves the panel at once, not after the cursor is there', async () => {
    document.body.innerHTML = field('lead')
    await focusField(() => document.body, 'lead')
    expect(scrolled).toHaveBeenCalledWith({ block: 'center' })
  })

  it('goes to the field that was asked for last', async () => {
    const first = focusField(() => document.body, 'headline')
    await vi.advanceTimersByTimeAsync(10)
    const last = focusField(() => document.body, 'intro')
    await vi.advanceTimersByTimeAsync(10)
    document.body.innerHTML = field('headline') + field('intro')
    await vi.advanceTimersByTimeAsync(50)
    await Promise.all([first, last])
    expect(scrolled).toHaveBeenCalledTimes(1)
    expect(document.activeElement).toBe(document.querySelector('[data-field-path="intro"] input'))
  })

  it('gives nothing for a field that is not shown', async () => {
    const done = focusField(() => document.body, 'lead')
    await vi.advanceTimersByTimeAsync(2000)
    await done
    expect(document.activeElement).toBe(document.body)
  })
})
