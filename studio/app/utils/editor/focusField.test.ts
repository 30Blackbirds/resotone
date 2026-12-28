import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { focusField } from './focusField'

// The cursor in a field of a tab that is about to open (US-R132).
const field = (path: string) => `<div data-field-path="${path}"><input></div>`
const panel = (inner: string) => `<div role="tabpanel">${inner}</div>`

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

  it('leaves the panel alone until the tab before it is gone, however deep the field is', async () => {
    document.body.innerHTML = `<div>${panel(field('body.0.address'))}${panel(`<div>${panel(field('body.0.text'))}</div>`)}</div>`
    const done = focusField(() => document.body, 'body.0.text')
    await vi.advanceTimersByTimeAsync(200)
    expect(scrolled).not.toHaveBeenCalled()
    expect(document.activeElement).toBe(document.body)

    document.querySelector('[role="tabpanel"]')!.remove()
    await vi.advanceTimersByTimeAsync(50)
    await done
    expect(scrolled).toHaveBeenCalledTimes(1)
    expect(document.activeElement).toBe(document.querySelector('[data-field-path="body.0.text"] input'))
  })

  it('moves the panel at once, not after the cursor is there', async () => {
    document.body.innerHTML = field('lead')
    await focusField(() => document.body, 'lead')
    expect(scrolled).toHaveBeenCalledWith({ block: 'center' })
  })

  it('goes to the field that was asked for last', async () => {
    document.body.innerHTML = `<div>${panel('')}${panel(field('headline') + field('intro'))}</div>`
    const first = focusField(() => document.body, 'headline')
    await vi.advanceTimersByTimeAsync(10)
    const last = focusField(() => document.body, 'intro')
    await vi.advanceTimersByTimeAsync(10)
    document.querySelector('[role="tabpanel"]')!.remove()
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
