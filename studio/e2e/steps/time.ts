// Steps about the clock of a project: its time zone in Settings (US-R041), a
// date with a time (US-R227) and Publish later (US-R133). The scenarios run in
// a browser in Lisbon (@in-lisbon), so the project's clock is never its own.
import { expect, type Page } from '@playwright/test'
import { seed } from '../support/seed'
import { Given, Then, When } from '../support/fixtures'
import { CAMPAIGN, delivered, makePage, subject, subjects } from './content'
import { project } from './globals'

// --- The time zone of the site --------------------------------------------------

const zone = (page: Page) => page.getByRole('combobox', { name: 'Time zone' })
const cities = (page: Page) => page.getByRole('listbox', { name: 'Time zone' }).getByRole('option')
async function lookFor(page: Page, text: string) {
  await page.goto('/settings')
  // Letter by letter, as a person types.
  await zone(page).click()
  await zone(page).pressSequentially(text)
  await expect(cities(page).first()).toBeVisible()
}
async function choose(page: Page, city: string) {
  await cities(page).filter({ hasText: new RegExp(`^${city} `) }).click()
  await expect(zone(page)).toHaveValue(city)
}
async function save(page: Page) {
  const form = page.getByRole('region', { name: 'The site' })
  await form.getByRole('button', { name: 'Save' }).click()
  await expect(form.getByRole('status').filter({ hasText: 'Saved' })).toBeVisible()
}

When('I look for the time zone {string} in the settings of the site', async ({ page }, text: string) => lookFor(page, text))
When('I choose the time zone {string}', async ({ page }, city: string) => choose(page, city))
When('I save the settings of the site', async ({ page }) => save(page))
When('I set the time zone of the site to {string}', async ({ page }, city: string) => {
  await lookFor(page, city)
  await choose(page, city)
  await save(page)
  await page.goto('/content')
})
Then('the time zone of the site is {string}', async ({ page }, city: string) => {
  await expect(zone(page)).toHaveValue(city)
})

// --- A date with a time ------------------------------------------------------------

const concert = (page: Page) => page.getByRole('main').getByLabel(/^Concert/)

Given('the project has a page with the time of a concert', async ({ world }) => {
  const { s, p, inst } = project(world)
  await seed.component(inst, s, p, CAMPAIGN, 'content_type', [{ name: 'concert', type: 'date', label: 'Concert', includeTime: true }])
  subjects.set(world, await makePage(world, CAMPAIGN, 0, false))
})

Then('the concert says {string}', async ({ page }, words: string) => {
  await expect(concert(page)).toHaveAccessibleDescription(words)
})

When('I type {string} as the time of the concert', async ({ page }, clock: string) => {
  await concert(page).fill(clock)
})

Then('the time of the concert is {string}', async ({ page }, clock: string) => {
  await expect(concert(page)).toHaveValue(clock)
})

Then('the site gets {string} as the time of the concert', async ({ world }, instant: string) => {
  await expect.poll(async () => (await delivered(world, CAMPAIGN))?.concert).toBe(instant)
})

// --- Publish later -------------------------------------------------------------------

const NEXT_YEAR = new Date().getUTCFullYear() + 1

When('I plan the page for 1 May next year at {string}', async ({ page }, time: string) => {
  await page.getByRole('button', { name: 'More publishing actions' }).click()
  await page.getByRole('menuitem', { name: 'Publish later…' }).click()
  const dialog = page.getByRole('dialog', { name: 'Publish later' })
  for (const [part, value] of [['Day', '1'], ['Month', '5'], ['Year', String(NEXT_YEAR)], ['Time', time]] as const) {
    await dialog.getByLabel(part, { exact: true }).fill(value)
  }
})

Then('the page is planned for 1 May next year at {string} in UTC', async ({ world }, time: string) => {
  const { s, p, inst } = project(world)
  const { publishAt } = await seed.schedule(inst, s, p, subject(world).id)
  expect(new Date(publishAt).toISOString()).toBe(`${NEXT_YEAR}-05-01T${time}:00.000Z`)
})
