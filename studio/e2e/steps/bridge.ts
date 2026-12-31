// Steps about a site with the bridge in it: choosing a component on either side
// and typing on the page (US-R370, US-R371). The site is examples/visual-editing.
import { expect, type Page } from '@playwright/test'
import { band } from '../../test/fake'
import { Given, Then, When } from '../support/fixtures'
import { TYPE } from './content'
import { CARDS, HEADLINE, layer, panel, PROSE, storedBody } from './editor'
import { framed, pagePath } from './preview'

const TYPED = band(3).name
const TYPED_LATER = band(4).name

const SCRIPT = '**/bridge/v2/resotone-bridge.js*'
const onSite = (page: Page, words: string) => framed(page).getByText(words, { exact: true })
const card = (page: Page, which: string) => framed(page).locator('[data-resotone-component="card"]').filter({ hasText: CARDS[which]! })
const box = (page: Page) => page.getByRole('checkbox', { name: 'Edit text on the page' })
const headline = (page: Page) => panel(page).getByRole('textbox', { name: /^Headline/ })

Given('the site does not load the bridge', async ({ page }) => {
  await page.route(SCRIPT, (route) => route.abort())
})

/** The script of v1 as it is served, under the names the site uses for v2. */
Given('the site has the old bridge', async ({ page, world }) => {
  const old = await (await fetch(`${world.installation.api}/bridge/v1/resotone-bridge.js`)).text()
  const names = 'window.ResotoneBridge = { init: ResonansBridge.init, attrs: (o) => (o.path ? ResonansBridge.attr(o.path) : {}) }'
  await page.route(SCRIPT, (route) => route.fulfill({ contentType: 'text/javascript', body: `${old};${names}` }))
})

// --- Choosing a component --------------------------------------------------------------

When('I click the {word} card on the site', async ({ page }, which: string) => {
  await onSite(page, CARDS[which]!).click()
})

Then('the {word} card is selected on the site, in Layers and in the panel', async ({ page }, which: string) => {
  const title = CARDS[which]!
  await expect(layer(page, `card · ${title}`)).toHaveAttribute('aria-selected', 'true')
  await expect(panel(page).getByRole('textbox', { name: /^Title/ })).toHaveValue(title)
  // The outline with the component's name is around that card.
  const outline = framed(page).locator('[data-resotone-overlay]').filter({ hasText: /^card$/, visible: true })
  await expect(outline).toHaveCount(1)
  await expect.poll(async () => {
    const [a, b] = [await outline.boundingBox(), await card(page, which).boundingBox()]
    return a && b ? Math.max(Math.abs(a.x - b.x), Math.abs(a.y - b.y), Math.abs(a.width - b.width)) : Infinity
  }).toBeLessThan(2)
})

Then('the {word} card is selected in the panel', async ({ page }, which: string) => {
  await expect(panel(page).getByRole('textbox', { name: /^Title/ })).toHaveValue(CARDS[which]!)
})

When('I change the title of the selected card', async ({ page }) => {
  await panel(page).getByRole('textbox', { name: /^Title/ }).fill(TYPED)
})

Then('the site shows the new title at once', async ({ page }) => {
  await expect(onSite(page, TYPED)).toBeVisible()
})

// --- Typing on the page -------------------------------------------------------------------

When('I turn on typing on the page', async ({ page }) => {
  // The first drawing is the saved page; the open editor's own follows it, and
  // has the keys of components that were saved without one.
  await expect(framed(page).locator('[data-resotone-component="banner"]')).toHaveAttribute('data-resotone-key', /./)
  await box(page).check()
  await expect(onSite(page, HEADLINE)).toHaveAttribute('contenteditable', 'plaintext-only')
})

When('I type another headline on the site', async ({ page }) => {
  await onSite(page, HEADLINE).click()
  await page.keyboard.press('ControlOrMeta+a')
  await page.keyboard.insertText(TYPED) // at once, so that it is one step to undo
})

Then('the panel shows the headline I typed', async ({ page }) => {
  await expect(headline(page)).toHaveValue(TYPED)
  await expect(onSite(page, TYPED)).toBeVisible()
})

Then('the panel and the site show the headline from before', async ({ page }) => {
  await expect(headline(page)).toHaveValue(HEADLINE)
  await expect(onSite(page, HEADLINE)).toBeVisible()
  await expect(onSite(page, TYPED)).toHaveCount(0)
})

When('I open and close the search from the headline on the site', async ({ page }) => {
  await onSite(page, HEADLINE).click()
  await page.keyboard.press('ControlOrMeta+k')
  await expect(page.getByRole('dialog')).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(page.getByRole('dialog')).toHaveCount(0)
})

/** Without a click: the cursor is in the headline already. */
When('I go on with a headline of two lines', async ({ page }) => {
  await page.keyboard.press('ControlOrMeta+a')
  await page.keyboard.type(TYPED)
  await page.keyboard.press('Enter')
  await page.keyboard.type(TYPED_LATER)
})

Then('the headline is saved in the draft on one line, and is so on the site', async ({ page, world }) => {
  const line = `${TYPED} ${TYPED_LATER}`
  await expect.poll(async () => (await storedBody(world))[0]!.headline).toBe(line)
  await expect(framed(page).locator('h2')).toHaveText(line, { useInnerText: true })
})

Then('the rich text on the site cannot be typed in', async ({ page }) => {
  await onSite(page, PROSE).click()
  await expect(panel(page).getByRole('heading', { name: 'prose', exact: true })).toBeVisible()
  expect(await onSite(page, PROSE).evaluate((x) => (x as HTMLElement).isContentEditable)).toBe(false)
})

Then('I cannot turn on typing on the page', async ({ page }) => {
  await expect(page.getByRole('main').getByText('Connected', { exact: true })).toBeVisible()
  await expect(box(page)).toBeDisabled()
  await expect(framed(page).locator('[contenteditable]')).toHaveCount(0)
})

// --- A visitor ------------------------------------------------------------------------------

Then('the published page loads no preview or bridge code', async ({ context, world, site }) => {
  const visitor = await context.newPage()
  const asked: string[] = []
  visitor.on('request', (r) => asked.push(r.url()))
  const address = `${await site.origin()}/${TYPE}/${pagePath(world)}`
  const answer = await visitor.goto(address, { waitUntil: 'networkidle' })
  expect(answer!.status()).toBe(200)
  expect(asked.filter((url) => !url.endsWith('/favicon.ico'))).toEqual([address])
  expect(await answer!.text()).not.toMatch(/bridge|data-resotone/i)
  expect(await visitor.locator('main').innerHTML()).not.toContain('data-resotone')
  await visitor.close()
})
