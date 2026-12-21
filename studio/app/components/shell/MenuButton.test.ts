// The menu bar's menus on GTOverflowMenu, one open at a time: ARIA menu button behaviour, and Esc that closes
// the menu without reaching the overlay under it (US-R101).
import { mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { plugins, resetNuxt, stubNuxt, stubShell } from '~/test/nuxt'

stubNuxt()
vi.stubGlobal('useWorkspace', () => ({ projectOpen: { value: false }, orgs: { value: [] } }))
await stubShell()
const MenuButton = (await import('./MenuButton.vue')).default

const items = [
  { id: 'a', label: 'Alpha', group: 'one', checked: true, hint: '3' },
  { id: 'b', label: 'Beta', group: 'one', checked: false },
  { id: 'c', label: 'Gamma', icon: 'plus', group: 'two' },
  { id: 'd', label: 'Docs', href: 'https://example.com/docs', group: 'three' },
  { id: 'm', label: 'Mail', href: 'mailto:help@example.com', group: 'three' },
]

function make(extra: Record<string, unknown> = {}) {
  return mount(MenuButton, {
    props: { menuId: 'test', label: 'Test menu', heading: 'Things', items, ...extra },
    slots: { trigger: 'Open', footer: 'v1.0' },
    global: { plugins: [plugins] },
    attachTo: document.body,
  })
}
const button = (w: ReturnType<typeof make>) => w.get('button[aria-haspopup="menu"]')
/** The menu is named by its button, the button by its text. */
const nameOf = (w: ReturnType<typeof make>) => {
  const id = w.get('[role="menu"]').attributes('aria-labelledby')
  return document.getElementById(id!)?.textContent?.trim()
}
const menuItems = (w: ReturnType<typeof make>) => w.findAll('[role^="menuitem"]')

beforeEach(() => {
  resetNuxt()
  document.body.innerHTML = ''
})

describe('a menu button', () => {
  it('is closed, then opens on a click with focus on the first item', async () => {
    const w = make()
    expect(button(w).attributes('aria-expanded')).toBe('false')
    expect(w.find('[role="menu"]').exists()).toBe(false)
    await button(w).trigger('click')
    expect(button(w).attributes('aria-expanded')).toBe('true')
    expect(nameOf(w)).toBe('Open')
    expect(document.activeElement?.textContent).toContain('Alpha')
    w.unmount()
  })

  it('draws the heading, a line between groups, checks, hints and the footer', async () => {
    const w = make()
    await button(w).trigger('click')
    expect(w.text()).toContain('Things')
    expect(w.findAll('[role="separator"]')).toHaveLength(2)
    const [a, b, c] = menuItems(w)
    expect(a!.attributes('role')).toBe('menuitemcheckbox')
    expect(a!.attributes('aria-checked')).toBe('true')
    expect(b!.attributes('aria-checked')).toBe('false')
    expect(c!.attributes('role')).toBe('menuitem')
    expect(a!.text()).toContain('3')
    expect(w.get('.gt-overflow-menu__footer').text()).toBe('v1.0')
    w.unmount()
  })

  it('opens links in a new tab, and mail in the mail program', async () => {
    const w = make()
    await button(w).trigger('click')
    const [docs, mail] = w.findAll('a[role="menuitem"]')
    expect(docs!.attributes()).toMatchObject({ href: 'https://example.com/docs', target: '_blank', rel: 'noopener noreferrer' })
    expect(mail!.attributes('target')).toBeUndefined()
    w.unmount()
  })

  it('moves with the arrows, Home and End, wrapping round', async () => {
    const w = make()
    await button(w).trigger('click')
    const menu = w.get('[role="menu"]')
    const focused = () => document.activeElement?.textContent?.trim()
    await menu.trigger('keydown', { key: 'ArrowUp' })
    expect(focused()).toBe('Mail')
    await menu.trigger('keydown', { key: 'ArrowDown' })
    expect(focused()).toContain('Alpha')
    await menu.trigger('keydown', { key: 'End' })
    expect(focused()).toBe('Mail')
    await menu.trigger('keydown', { key: 'Home' })
    expect(focused()).toContain('Alpha')
    w.unmount()
  })

  it('opens from the keyboard at the first or the last item', async () => {
    const w = make()
    await button(w).trigger('keydown', { key: 'ArrowUp' })
    await new Promise((r) => setTimeout(r))
    expect(document.activeElement?.textContent?.trim()).toBe('Mail')
    w.unmount()
  })

  it('closes on Esc, back on the button, and the Esc goes no further', async () => {
    const w = make()
    await button(w).trigger('click')
    const outside = vi.fn()
    document.addEventListener('keydown', outside)
    const esc = new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true })
    ;(document.activeElement as HTMLElement).dispatchEvent(esc)
    await w.vm.$nextTick()
    expect(w.find('[role="menu"]').exists()).toBe(false)
    expect(document.activeElement).toBe(button(w).element)
    expect(outside).not.toHaveBeenCalled()
    document.removeEventListener('keydown', outside)
    w.unmount()
  })

  it('chooses an item, closing the menu', async () => {
    const w = make()
    await button(w).trigger('click')
    await menuItems(w)[2]!.trigger('click')
    expect(w.emitted('select')?.[0]?.[0]).toMatchObject({ id: 'c' })
    expect(w.find('[role="menu"]').exists()).toBe(false)
    w.unmount()
  })

  it('closes on a click elsewhere and on Tab, and toggles on its button', async () => {
    const w = make()
    await button(w).trigger('click')
    document.body.click()
    await w.vm.$nextTick()
    expect(w.find('[role="menu"]').exists()).toBe(false)
    await button(w).trigger('click')
    await w.get('[role="menu"]').trigger('keydown', { key: 'Tab' })
    expect(w.find('[role="menu"]').exists()).toBe(false)
    await button(w).trigger('click')
    await button(w).trigger('click')
    expect(w.find('[role="menu"]').exists()).toBe(false)
    w.unmount()
  })

  it('is one of many: opening another menu closes this one', async () => {
    const w = make()
    await button(w).trigger('click')
    useState<string | null>('shell-menu', () => null).value = 'other'
    await w.vm.$nextTick()
    expect(w.find('[role="menu"]').exists()).toBe(false)
    w.unmount()
  })

  it('names an icon-only button, and marks it while open', async () => {
    const w = make({ iconOnly: true })
    expect(button(w).text()).toContain('Test menu')
    expect(w.get('.rz-menu--icon').classes()).not.toContain('gt-overflow-menu--open')
    await button(w).trigger('click')
    expect(w.get('.rz-menu--icon').classes()).toContain('gt-overflow-menu--open')
    w.unmount()
  })
})
