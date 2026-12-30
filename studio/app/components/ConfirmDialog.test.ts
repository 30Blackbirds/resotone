// The one question of Studio (US-R140): what is asked, how it is answered, and
// what is counted of it.
import { readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { plugins, resetNuxt, stubNuxt } from '~/test/nuxt'
import { album } from '../../test/fake'

const { track } = vi.hoisted(() => ({ track: vi.fn() }))
vi.mock('~/utils/telemetry', () => ({ track }))
stubNuxt()
const ConfirmDialog = (await import('./ConfirmDialog.vue')).default

const TITLE = album(0).title
let w: VueWrapper
beforeEach(() => {
  resetNuxt()
  track.mockClear()
})
afterEach(() => w.unmount())
const open = (is = true) =>
  (w = mount(ConfirmDialog, {
    attachTo: document.body,
    props: { open: is, action: 'unpublish', title: `Unpublish ${TITLE}?`, message: 'Visitors can no longer see it.', confirmLabel: 'Unpublish', cancelLabel: 'Cancel', destructive: true } as never,
    global: { plugins: [plugins] },
  }))
const press = (name: string) => [...document.body.querySelectorAll('button')].find((b) => b.textContent?.trim() === name)!.click()
const counted = () => track.mock.calls.map(([name, data]) => [name, data])
const about = { action: 'unpublish' }

it('names the page, says what happens, and its button names the action (AC-2, AC-3, AC-6)', () => {
  open()
  const dialog = document.body.querySelector('[role="dialog"]')!
  expect(dialog.getAttribute('aria-modal')).toBe('true')
  expect(dialog.textContent).toContain(`Unpublish ${TITLE}?`)
  expect(dialog.textContent).toContain('Visitors can no longer see it.')
  const names = [...dialog.querySelectorAll('button')].map((b) => b.textContent?.trim())
  expect(names).toContain('Unpublish')
  expect(names).not.toContain('OK')
})

it('counts a question and its yes once, also when it is tried again, with the action and nothing else', async () => {
  open(false)
  expect(track).not.toHaveBeenCalled()
  await w.setProps({ open: true })
  press('Unpublish')
  press('Unpublish')
  expect(w.emitted('confirm')).toHaveLength(2)
  await w.setProps({ open: false })
  expect(counted()).toEqual([['confirm.shown', about], ['confirm.accepted', about]])
})

it.each([
  ['Cancel', () => press('Cancel')],
  ['Esc', () => document.body.querySelector('[role="dialog"]')!.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))],
])('%s says no and does nothing (AC-3)', async (_, no) => {
  open()
  no()
  await w.vm.$nextTick()
  expect(w.emitted('confirm')).toBeUndefined()
  expect(w.emitted('update:open')).toContainEqual([false])
  expect(counted()).toEqual([['confirm.shown', about], ['confirm.cancelled', about]])
})

it('is how every question in Studio is asked', () => {
  const app = join(__dirname, '..')
  const others = readdirSync(app, { recursive: true, encoding: 'utf8' })
    .filter((f) => f.endsWith('.vue') && f !== join('components', 'ConfirmDialog.vue'))
    .filter((f) => /<GTConfirmDialog|\bif \(!?confirm\(/.test(readFileSync(join(app, f), 'utf8')))
  expect(others).toEqual([])
})
