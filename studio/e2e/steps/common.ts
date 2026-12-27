// Steps any screen uses: opening a screen, reading it, pressing and filling
// things, and the accessibility check. Steps find things the way a person
// does, by role and visible text, never by CSS class.
import AxeBuilder from '@axe-core/playwright'
import { expect, type Locator, type Page } from '@playwright/test'
import { Given, Then, When, type Options } from '../support/fixtures'

/** The screens a scenario opens by name, and where they are. */
export const SCREENS: Record<string, string> = {
  'Sign in': '/login',
  'Create an account': '/signup',
  'Forgot password': '/forgot-password',
  'My account': '/account',
  'Projects': '/',
  'Organisation': '/organization',
}

/** A button, or a link that looks like one: a person cannot tell them apart. */
export const pressable = (page: Page, name: string): Locator =>
  page
    .getByRole('button', { name, exact: true })
    .or(page.getByRole('link', { name, exact: true }))
    .or(page.getByRole('menuitem', { name, exact: true }))
    .first()

Given('I open {string}', async ({ page }, screen: string) => {
  const path = SCREENS[screen]
  if (!path) throw new Error(`no screen called "${screen}"; known: ${Object.keys(SCREENS).join(', ')}`)
  await page.goto(path)
})

When('I press {string}', async ({ page }, name: string) => {
  await pressable(page, name).click()
})

Then('I see {string}', async ({ page }, text: string) => {
  await expect(page.getByText(text, { exact: false }).first()).toBeVisible()
})

Then('I do not see {string}', async ({ page }, text: string) => {
  // Wait for the screen to have rendered before asserting an absence.
  await expect(page.getByRole('heading').first()).toBeVisible()
  await expect(page.getByText(text, { exact: false })).toHaveCount(0)
})

Then('I see a button {string}', async ({ page }, name: string) => {
  await expect(pressable(page, name)).toBeVisible()
})

Then('I see no button {string}', async ({ page }, name: string) => {
  await expect(page.getByRole('heading').first()).toBeVisible()
  await expect(pressable(page, name)).toHaveCount(0)
})

Then('I see the fields {string}, {string} and {string}', async ({ page }, a: string, b: string, c: string) => {
  for (const label of [a, b, c]) await expect(page.getByLabel(label, { exact: true })).toBeVisible()
})

Then('the {string} field says {string}', async ({ page }, label: string, text: string) => {
  await expect(page.getByLabel(label, { exact: true })).toHaveAccessibleDescription(new RegExp(escape(text)))
})

Then('I see the heading {string}', async ({ page }, text: string) => {
  await expect(page.getByRole('heading', { name: text })).toBeVisible()
})

Then('I am on the sign-in screen', async ({ page }) => {
  await expect(page).toHaveURL(/\/login(\?|$)/)
  await expect(page.getByRole('heading', { name: 'Sign in', exact: true })).toBeVisible()
})

/** The theme the page is drawn in, read from its background, so that a theme
 *  that was asked for but did not take effect is seen. */
const drawnTheme = (page: Page): Promise<Options['theme']> =>
  page.evaluate(() => {
    const [r = 0, g = 0, b = 0] = (getComputedStyle(document.body).backgroundColor.match(/\d+/g) ?? []).map(Number)
    return r + g + b < 384 ? 'dark' : 'light'
  })

/** The one thing axe finds that Grundtone (3.13.0) does on purpose: a media
 *  tile's name is its file name, and the badge drawn on it is its description. */
const badgeOnTile = (rule: string, html: string) => rule === 'label-content-name-mismatch' && html.includes('gt-media-tile')

/** WCAG 2.1 A and AA, as axe-core checks them, on the page or one part of it,
 *  in the theme of the project. */
async function expectAccessible(page: Page, theme: Options['theme'], include?: string) {
  expect(await drawnTheme(page), 'the theme the page is drawn in').toBe(theme)
  const axe = new AxeBuilder({ page }).withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa'])
  const result = await (include ? axe.include(include) : axe).analyze()
  const found = result.violations
    .map((v) => ({ ...v, nodes: v.nodes.filter((n) => !badgeOnTile(v.id, n.html)) }))
    .filter((v) => v.nodes.length)
    .map((v) => `${v.id} (${v.impact}): ${v.nodes.map((n) => n.target.join(' ')).join(', ')}`)
  expect(found, 'axe violations').toEqual([])
}

Then('the screen passes the accessibility check', async ({ page, theme }) => {
  await expect(page.getByRole('heading').first()).toBeVisible()
  await settle(page)
  await expectAccessible(page, theme)
})

Then('the dialog says {string}', async ({ page }, text: string) => {
  await expect(page.getByRole('dialog').or(page.getByRole('alertdialog')).last()).toContainText(text)
})

/** The open dialogs alone (a window may open over another), once the top one
 *  has finished appearing: colours measured halfway through its transition are
 *  not the ones a person reads. */
Then('the dialog passes the accessibility check', async ({ page, theme }) => {
  await expect(page.getByRole('dialog').or(page.getByRole('alertdialog')).last()).toBeVisible()
  await settle(page)
  await expectAccessible(page, theme, '[role="dialog"], [role="alertdialog"]')
})

/** The page at rest for a contrast check: no pointer over a control (a hover
 *  transition caught halfway has colours no one reads) and no animation running.
 *  The bar that counts down a toast runs until the toast is gone: not waited for,
 *  so the toast is checked too. */
export async function settle(page: Page): Promise<void> {
  await page.mouse.move(0, 0)
  await page.waitForFunction(() =>
    document.getAnimations().every((a) => a.playState !== 'running' || (a.effect as KeyframeEffect | null)?.target?.className.toString().includes('toast__countdown')),
  )
}

export function escape(text: string): string {
  return text.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
}

Then('I see the fields {string} and {string}', async ({ page }, a: string, b: string) => {
  for (const label of [a, b]) await expect(page.getByLabel(label, { exact: true })).toBeVisible()
})

Then('I am told the administrator must set up email', async ({ page }) => {
  await expect(page.getByText(/administrator.*(set up|configure).*e-?mail|e-?mail.*not (set up|configured)/i).first()).toBeVisible()
})

When('I choose {string} as the language of Studio', async ({ page }, language: string) => {
  await page.getByRole('radio', { name: language, exact: true }).check()
  await page.getByRole('dialog').getByRole('button', { name: /^(Close|Luk)$/ }).last().click()
})

Then('Studio is in Danish', async ({ page }) => {
  await expect(page.locator('html')).toHaveAttribute('lang', 'da')
  await expect(page.getByRole('link', { name: 'Projekter', exact: true })).toBeVisible()
})

When('I reload the page', async ({ page }) => {
  await page.reload()
})
