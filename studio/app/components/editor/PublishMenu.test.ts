// The menu next to Publish: what is in it for whom, the questions it asks, and
// "Publish later" (US-R133 to US-R135, US-R139, US-R140).
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { plugins, resetNuxt, stubNuxt } from '~/test/nuxt'
import type { EditorDocument } from '~/utils/editor/types'
import { album } from '../../../test/fake'

const { track } = vi.hoisted(() => ({ track: vi.fn() }))
vi.mock('~/utils/telemetry', () => ({ track }))
stubNuxt()
const PublishMenu = (await import('./PublishMenu.vue')).default

const TITLE = album(0).title
const LIVE = '2026-12-01T10:00:00Z'
let w: VueWrapper
beforeEach(() => {
  resetNuxt()
  track.mockClear()
})
afterEach(() => w.unmount())

async function open(doc: Partial<EditorDocument> = {}, props: Record<string, unknown> = {}) {
  const page: EditorDocument = { id: 'd1', type: 'page', title: TITLE, slug: 's', body: {}, status: 'published', publishedAt: LIVE, version: 4, createdAt: '', updatedAt: '', tags: [], ...doc }
  w = mount(PublishMenu, { props: { doc: page, title: TITLE, dirty: false, busy: '', canPublish: true, canEdit: true, ...props }, global: { plugins: [plugins] }, attachTo: document.body })
  w.find('[aria-haspopup="menu"]').element.dispatchEvent(new MouseEvent('click', { bubbles: true }))
  await flushPromises()
}
const items = () => [...document.body.querySelectorAll<HTMLElement>('[role="menuitem"]')]
const item = (name: string) => items().find((x) => x.textContent?.includes(name))
const isOff = (x?: HTMLElement) => x?.getAttribute('aria-disabled') === 'true' || (x as HTMLButtonElement | undefined)?.disabled === true
const dialog = () => document.body.querySelector<HTMLElement>('[role="dialog"]')
async function press(el?: HTMLElement) {
  el!.click()
  await flushPromises()
}
const button = (name: string) => [...dialog()!.querySelectorAll('button')].find((b) => b.textContent?.trim() === name)!

describe('what is in the menu', () => {
  it('follows the prototype: Publish later, Unpublish, a line, Discard changes', async () => {
    await open({ status: 'changed' })
    expect(w.get('[aria-haspopup="menu"]').text()).toBe('More publishing actions')
    expect(items().map((x) => x.textContent?.trim())).toEqual(['Publish later…', 'Send for review…', 'Unpublish', 'Discard changes'])
    const [first, second] = [item('Unpublish')!, item('Discard changes')!]
    const line = document.body.querySelector('[role="menu"] [role="separator"], [role="menu"] hr')!
    expect(first.compareDocumentPosition(line) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
    expect(line.compareDocumentPosition(second) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
  })

  it('US-R134 AC-1: does not offer Unpublish for a draft', async () => {
    await open({ status: 'draft' })
    expect(item('Publish later')).toBeDefined()
    expect(item('Unpublish')).toBeUndefined()
  })

  it('US-R133 AC-9, US-R134 AC-7: gives an Editor only Discard changes, and a Viewer no menu', async () => {
    await open({ status: 'changed' }, { canPublish: false })
    expect(items().map((x) => x.textContent?.trim())).toEqual(['Discard changes'])
    w.unmount()
    w = mount(PublishMenu, { props: { doc: { status: 'changed' } as EditorDocument, title: TITLE, dirty: false, busy: '', canPublish: false, canEdit: false }, global: { plugins: [plugins] } })
    expect(w.findAll('button')).toHaveLength(0)
  })

  it('US-R139 AC-2, AC-3: says when a planned page goes live, and can cancel that', async () => {
    await open({ schedule: { publishAt: '2027-01-15T08:00:00Z' } as EditorDocument['schedule'] })
    expect(w.text()).toContain('Publishes 15 Jan 2027')
    await press(item('Cancel schedule'))
    expect(dialog()!.textContent).toContain(`Cancel the schedule of ${TITLE}?`)
    await press(button('Cancel schedule'))
    expect(w.emitted('cancelSchedule')).toHaveLength(1)
  })

  it('US-R133 AC-7: says that a planned publish failed, instead of when it goes live', async () => {
    await open({ schedule: { publishAt: '2027-01-15T08:00:00Z', failedAt: '2027-01-15T08:00:01Z' } as EditorDocument['schedule'] })
    expect(w.get('.pm__when').text()).toMatch(/^Scheduled publish failed: ./)
  })
})

describe('Discard changes (US-R135)', () => {
  it.each([
    ['was never published', { status: 'draft', publishedAt: undefined }, false, 'Never published'],
    ['is taken off the site', { status: 'draft' }, true, 'Not published'],
    ['has no changes', { status: 'published' }, false, 'No changes'],
  ] as const)('is off with the reason in words when the page %s (AC-1, AC-5)', async (_, doc, dirty, why) => {
    await open(doc, { dirty })
    const discard = item('Discard changes')!
    expect(isOff(discard)).toBe(true)
    expect(document.getElementById(discard.getAttribute('aria-describedby')!)?.textContent).toBe(why)
  })

  it.each([
    ['saved changes', 'changed', false, 'The changes stay in History.'],
    ['changes that are not saved', 'published', true, 'The changes are not saved, so they are not in History.'],
    ['both', 'changed', true, 'The changes you saved stay in History, the others do not.'],
  ] as const)('asks first, and says what becomes of %s (AC-3, AC-4)', async (_, status, dirty, says) => {
    await open({ status }, { dirty })
    expect(isOff(item('Discard changes'))).toBe(false)
    await press(item('Discard changes'))
    expect(dialog()!.textContent).toContain(`Discard changes to ${TITLE}?`)
    expect(dialog()!.textContent).toContain(says)
    expect(w.emitted('discard')).toBeUndefined()
    await press(button('Discard changes'))
    expect(w.emitted('discard')).toHaveLength(1)
    expect(track.mock.calls).toEqual([['confirm.shown', { action: 'discard' }], ['confirm.accepted', { action: 'discard' }]])
  })
})

it('US-R134 AC-4, US-R140: Unpublish asks first, and Cancel leaves the page as it is', async () => {
  await open()
  await press(item('Unpublish'))
  expect(dialog()!.textContent).toContain(`Unpublish ${TITLE}?`)
  expect(dialog()!.textContent).toContain('Visitors can no longer see it. The draft stays.')
  await press(button('Cancel'))
  expect(w.emitted('unpublish')).toBeUndefined()
  w.unmount()
  await open()
  await press(item('Unpublish'))
  await press(button('Unpublish'))
  expect(w.emitted('unpublish')).toHaveLength(1)
})

it('US-R140 AC-4: Publish does not ask', async () => {
  await open({ status: 'changed' })
  await press([...document.body.querySelectorAll('button')].find((b) => b.textContent?.trim() === 'Publish'))
  expect(w.emitted('publish')).toHaveLength(1)
  expect(track).not.toHaveBeenCalled()
})

describe('Publish later (US-R133)', () => {
  const later = async () => {
    await open({ status: 'draft' })
    // The frame in which a dialog looks for its first control comes late on a
    // busy computer. What is typed until then must stay where it is typed.
    vi.stubGlobal('requestAnimationFrame', () => 0)
    await press(item('Publish later'))
  }
  const frame = globalThis.requestAnimationFrame
  afterEach(() => void vi.stubGlobal('requestAnimationFrame', frame))
  const day = () => [...dialog()!.querySelectorAll('label')].find((l) => l.textContent?.trim().startsWith('Day'))!.control as HTMLInputElement

  it('says what goes live (AC-1), and has the cursor in Day from the start', async () => {
    await later()
    expect(dialog()!.textContent).toContain(`${TITLE} goes live at the chosen time`)
    expect(document.activeElement).toBe(day())
  })

  it('plans the time that is chosen, and refuses one in the past in the dialog (AC-2, AC-3)', async () => {
    await later()
    const fill = async (el: HTMLInputElement, v: string) => {
      el.value = v
      el.dispatchEvent(new Event('input', { bubbles: true }))
      await flushPromises()
    }
    const year = [...dialog()!.querySelectorAll('input')].find((x) => /^\d{4}$/.test(x.value))!
    const next = Number(year.value) + 1
    await fill(year, '2001')
    await press(button('Schedule'))
    expect(dialog()!.textContent).toContain('Pick a time in the future')
    expect(w.emitted('schedule')).toBeUndefined()
    await fill(year, String(next))
    await press(button('Schedule'))
    expect((w.emitted('schedule')![0] as [Date])[0].getFullYear()).toBe(next)
  })

  it.each([
    ['Cancel', () => press(button('Cancel'))],
    ['Esc', async () => {
      day().dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }))
      await flushPromises()
    }],
  ])('closes without a plan on %s (AC-2)', async (_, close) => {
    await later()
    expect(dialog()).not.toBeNull()
    await close()
    expect(dialog()).toBeNull()
    expect(w.emitted('schedule')).toBeUndefined()
  })
})
