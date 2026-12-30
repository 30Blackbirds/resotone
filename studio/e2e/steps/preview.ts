// Steps about the project's own site and the addresses the editor shows it
// from (US-R311, US-R312, US-R367, US-R375). Texts come from rockfaker (seed 42).
import { expect, type Page } from '@playwright/test'
import { text } from '../../test/fake'
import { seed, slug } from '../support/seed'
import { Given, Then, When, type World } from '../support/fixtures'
import type { Site } from '../support/site'
import { subject, SUMMARY, TYPE } from './content'
import { project } from './globals'

const OTHER_SUMMARY = text(2)
const NOT_THERE = 'This page is not on the site'

const PREVIEW = '/preview/{type}/{slug}?token={token}&locale={locale}'
const pagePath = (world: World) => slug(subject(world).title, world.tag)
/** The site's frame in the editor. */
const framed = (page: Page) => page.frameLocator('iframe[title^="Preview of"]')
const frameUrl = async (page: Page) => new URL((await page.locator('iframe[title^="Preview of"]').getAttribute('src')) ?? '')

async function know(world: World, site: Site, addresses: [name: string, rest: string][]) {
  const { s, p, inst } = project(world)
  const origin = await site.origin()
  await seed.previewAddresses(inst, s, p, addresses.map(([name, rest]) => ({ name, url: origin + rest })))
}

Given('the project\'s site is running', async ({ world, site }) => {
  const { s, p, inst } = project(world)
  await site.start(await seed.deliveryKey(inst, s, p, 'Site', 'preview'))
})

Given('the site is known as {string}', async ({ world, site }, name: string) => {
  await know(world, site, [[name, PREVIEW]])
})

Given('the site is known as {string} and, with the path of the page, as {string}', async ({ world, site }, first: string, second: string) => {
  await know(world, site, [[first, PREVIEW], [second, `${PREVIEW}&path={path}`]])
})

Given('the site is known by an address it has no page at', async ({ world, site }) => {
  await know(world, site, [['Production', '/nowhere/{slug}?token={token}']])
})

Given('the page has another summary that is not published', async ({ world }) => {
  const { s, p, inst } = project(world)
  await seed.saveDraft(inst, s, p, subject(world).id, { body: { summary: OTHER_SUMMARY } })
})

// --- Project settings --------------------------------------------------------------

const settings = (page: Page) => page.getByRole('dialog', { name: 'Project settings' })

When('I press {string} over the page', async ({ page }, name: string) => {
  await page.getByRole('main').getByRole('button', { name, exact: true }).click()
})

When('I add the address of the site as {string}', async ({ page, site }, name: string) => {
  await settings(page).getByRole('button', { name: 'Add preview URL' }).click()
  await settings(page).getByRole('textbox', { name: 'Name', exact: true }).fill(name)
  await settings(page).getByRole('textbox', { name: 'URL', exact: true }).fill((await site.origin()) + PREVIEW)
  await settings(page).getByRole('button', { name: 'Save', exact: true }).click()
})

Then('the preview settings say {string}', async ({ page }, words: string) => {
  await expect(settings(page).getByRole('status').filter({ hasText: words })).toBeVisible()
})

// --- The editor ---------------------------------------------------------------------

const picker = (page: Page) => page.getByRole('combobox', { name: 'Preview address' })

// The site is given 10 seconds before it counts as silent.
Then('the editor says {string}', async ({ page }, words: string) => {
  await expect(page.getByRole('main').getByText(words)).toBeVisible({ timeout: 20_000 })
})

Then('the editor no longer says {string}', async ({ page }, words: string) => {
  await expect(page.getByRole('main').getByText(words)).toHaveCount(0)
})

Then('the editor shows the site from {string}', async ({ page }, name: string) => {
  await expect(picker(page)).toHaveValue(name)
  await expect(framed(page).getByText(SUMMARY)).toBeVisible()
})

When('I pick the preview address {string}', async ({ page }, name: string) => {
  await picker(page).selectOption({ label: name })
})

Then('the site was asked for the path of the page', async ({ page, world }) => {
  expect((await frameUrl(page)).searchParams.get('path')).toBe(`/${pagePath(world)}`)
})

Then('I can choose {string} in its place', async ({ page }, name: string) => {
  await expect(page.getByRole('main').getByRole('button', { name, exact: true })).toBeVisible()
})

When('I write another summary', async ({ page }) => {
  await page.getByRole('main').getByRole('textbox', { name: /^Summary/ }).fill(OTHER_SUMMARY)
})

Then('the site shows the summary inside the editor', async ({ page }) => {
  await expect(framed(page).getByText(SUMMARY)).toBeVisible()
})

Then('the site shows the other summary inside the editor', async ({ page }) => {
  await expect(framed(page).getByText(OTHER_SUMMARY)).toBeVisible()
})

Then('the site says inside the editor that the page is not there', async ({ page }) => {
  await expect(framed(page).getByText(NOT_THERE)).toBeVisible()
})

// --- A visitor ------------------------------------------------------------------------

When('a visitor opens the preview address of the page without a token', async ({ page, world, site }) => {
  await page.goto(`${await site.origin()}/preview/${TYPE}/${pagePath(world)}`)
})

When('a visitor opens the preview address of the page with a token somebody made up', async ({ page, world, site }) => {
  await page.goto(`${await site.origin()}/preview/${TYPE}/${pagePath(world)}?token=made.up`)
})

Then('the visitor sees the published summary', async ({ page }) => {
  await expect(page.getByText(SUMMARY)).toBeVisible()
  await expect(page.getByText(OTHER_SUMMARY)).toHaveCount(0)
})

Then('a visitor sees the published summary on the site', async ({ context, world, site }) => {
  const visitor = await context.newPage()
  await visitor.goto(`${await site.origin()}/${TYPE}/${pagePath(world)}`)
  await expect(visitor.getByText(SUMMARY)).toBeVisible()
  await expect(visitor.getByText(OTHER_SUMMARY)).toHaveCount(0)
  await visitor.close()
})
