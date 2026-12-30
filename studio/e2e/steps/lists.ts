// Steps about Lists and the values option fields take from them. The values are
// rockfaker's genres and venues (seed 42).
import { expect, type Page } from '@playwright/test'
import { tag, venue } from '../../test/fake'
import { Given, Then, When, type World } from '../support/fixtures'
import { seed } from '../support/seed'
import { delivered, makePage, subjects } from './content'
import { project } from './globals'

const LIST = 'genres'
const TYPE = 'record'
const value = (name: string) => name.toLowerCase().replaceAll(/\W+/g, '-')
const named = (name: string) => ({ value: value(name), names: { en: name } })
/** The value a page has. */
const USED = named(tag(2))

const window = (page: Page) => page.getByRole('region', { name: 'Lists' })
const table = (page: Page) => window(page).getByRole('table')
const dialog = (page: Page) => page.getByRole('dialog').last()

/** A content type whose genre comes from the list, and a page of it. */
async function pageOfGenre(world: World, publish: boolean, genre?: string) {
  const { s, p, inst } = project(world)
  await seed.component(inst, s, p, TYPE, 'content_type', [{ name: 'genre', type: 'enum', label: 'Genre', list: LIST }])
  subjects.set(world, await makePage(world, TYPE, 0, publish, genre ? { genre } : undefined))
}
/** The names of the list's values as they are stored, in English. */
async function stored(world: World): Promise<Record<string, string | undefined>> {
  const { s, p, inst } = project(world)
  return Object.fromEntries((await seed.entries(inst, s, p, LIST)).map((e) => [e.value, e.names.en]))
}

Given('the project has a published page with a value from a list', async ({ world }) => {
  const { s, p, inst } = project(world)
  await seed.list(inst, s, p, LIST, [USED, named(tag(3))])
  await pageOfGenre(world, true, USED.value)
})

const OLD = [named(venue(0).name), named(venue(1).name)]
Given('the project has a list with two values', async ({ world }) => {
  const { s, p, inst } = project(world)
  await seed.list(inst, s, p, LIST, OLD)
})

When('I open Lists', async ({ page }) => {
  await page.goto('/content?overlay=lists')
  await expect(window(page)).toBeVisible()
})
When('I leave Lists', async ({ page }) => {
  await page.goto('/content')
})

When('I make the list {string}', async ({ page }, label: string) => {
  await page.getByRole('button', { name: 'New list' }).click()
  await dialog(page).getByRole('textbox', { name: 'Label' }).fill(label)
  await dialog(page).getByRole('button', { name: 'Save' }).click()
  await expect(window(page).getByRole('heading', { name: label })).toBeVisible()
})
When('I add the value {string} called {string}', async ({ page }, v: string, name: string) => {
  await page.getByRole('button', { name: 'Add value' }).click()
  await dialog(page).getByRole('textbox', { name: 'Value' }).fill(v)
  await dialog(page).getByRole('textbox', { name: 'Name (en)' }).fill(name)
  await dialog(page).getByRole('button', { name: 'Save' }).click()
})
Then('the list has the values {string}', async ({ page }, v: string) => {
  await expect(table(page).getByText(v, { exact: true })).toBeVisible()
})
When('a field of a page takes its choices from the list', async ({ world }) => pageOfGenre(world, false))

const genre = (page: Page) => page.getByRole('main').getByRole('combobox', { name: /^Genre/ })
Then('the genre offers {string}', async ({ page }, name: string) => {
  await expect(genre(page).getByRole('option', { name, exact: true })).toBeAttached()
})
Then('the genre says that the value is no longer a choice', async ({ page }) => {
  await expect(genre(page).locator('option:checked')).toHaveText(`${USED.value} (no longer a choice)`)
})

When('I delete the value of the page', async ({ page }) => {
  await table(page).getByRole('button', { name: `Actions for ${USED.value}` }).click()
  await page.getByRole('menuitem', { name: 'Delete' }).click()
})
Then('the list still has the value', async ({ world }) => {
  expect(await stored(world)).toHaveProperty(USED.value)
})
Then('the list no longer has the value', async ({ page, world }) => {
  await expect(table(page).getByText(USED.value, { exact: true })).toHaveCount(0)
  expect(await stored(world)).not.toHaveProperty(USED.value)
})
Then('the site still gets the value', async ({ world }) => {
  expect((await delivered(world, TYPE))?.genre).toBe(USED.value)
})

async function chooseFile(page: Page, rows: string[][]) {
  await page.getByRole('button', { name: 'Import CSV' }).click()
  const buffer = Buffer.from([['value', 'en'], ...rows].map((r) => r.join(',')).join('\n'))
  await dialog(page).locator('input[type=file]').setInputFiles({ name: 'venues.csv', mimeType: 'text/csv', buffer })
}
const NEW = named(venue(2).name)
const ANOTHER = `${venue(0).name} 2`
When('I choose a file that adds a value and gives one another name', async ({ page }) =>
  chooseFile(page, [[OLD[0]!.value, ANOTHER], [OLD[1]!.value, ''], [NEW.value, NEW.names.en]]),
)
When('I choose a file that has the same value twice', async ({ page }) => chooseFile(page, [[NEW.value, NEW.names.en], [NEW.value, ANOTHER]]))
Then('nothing can be imported', async ({ page }) => {
  await expect(dialog(page).getByRole('button', { name: 'Import', exact: true })).toBeDisabled()
})
Then('the list has two values', async ({ world }) => {
  expect(await stored(world)).toEqual(Object.fromEntries(OLD.map((e) => [e.value, e.names.en])))
})
Then('the list has the new value and the new name', async ({ page, world }) => {
  await expect(table(page).getByText(ANOTHER, { exact: true })).toBeVisible()
  expect(await stored(world)).toEqual({ [OLD[0]!.value]: ANOTHER, [OLD[1]!.value]: OLD[1]!.names.en, [NEW.value]: NEW.names.en })
})
