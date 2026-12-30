// Steps about the fields of a page: a rule that is broken while typing
// (US-R113), the languages (US-R120), and undo (US-R122). Texts come from
// rockfaker (seed 42).
import { expect, type Page } from '@playwright/test'
import { band, tour } from '../../test/fake'
import { seed } from '../support/seed'
import { Given, Then, When } from '../support/fixtures'
import { CAMPAIGN, delivered, makePage, shortcut, subject, subjects } from './content'
import { project } from './globals'

const field = (page: Page, label: string) => page.getByRole('main').getByRole('textbox', { name: new RegExp(`^${label}`) })
const HEADLINE = { en: tour(0).name, da: band(0).name }

Given('the project has a page whose code must be three capital letters', async ({ world }) => {
  const { s, p, inst } = project(world)
  await seed.component(inst, s, p, CAMPAIGN, 'content_type', [{ name: 'code', type: 'string', label: 'Code', pattern: '[A-Z]{3}' }])
  subjects.set(world, await makePage(world, CAMPAIGN, 0, false))
})

When('I type {string} as the code', async ({ page }, value: string) => {
  await field(page, 'Code').fill(value)
})

Then('the code says {string}', async ({ page }, words: string) => {
  await expect(field(page, 'Code')).toHaveAccessibleDescription(new RegExp(words))
  await expect(page.getByText(words).first()).toBeVisible()
})

Then('the code says nothing', async ({ page }) => {
  await expect(field(page, 'Code')).toHaveAccessibleDescription('')
})

Given('the project has a page with a headline in English, and Danish as its other language', async ({ world }) => {
  const { s, p, inst } = project(world)
  await seed.languages(inst, s, p, ['en', 'da'])
  await seed.component(inst, s, p, CAMPAIGN, 'content_type', [{ name: 'headline', type: 'string', label: 'Headline', i18n: true }])
  subjects.set(world, await makePage(world, CAMPAIGN, 0, false, { headline: { en: HEADLINE.en } }))
})

When('I choose {string} as the language of the content', async ({ page }, language: string) => {
  await page.getByRole('main').getByRole('combobox', { name: 'Language' }).selectOption({ label: language })
})

When('I write the headline in Danish', async ({ page }) => {
  await field(page, 'Headline').fill(HEADLINE.da)
})

Then('the headline is empty', async ({ page }) => {
  await expect(field(page, 'Headline')).toHaveValue('')
})

Then('the headline is the English one', async ({ page }) => {
  await expect(field(page, 'Headline')).toHaveValue(HEADLINE.en)
})

// --- A Yes or no that has to be answered (US-R226) -----------------------------

Given('the project has a page that asks whether the concert is sold out', async ({ world }) => {
  const { s, p, inst } = project(world)
  await seed.component(inst, s, p, CAMPAIGN, 'content_type', [{ name: 'sold_out', type: 'boolean', label: 'Sold out', required: true }])
  subjects.set(world, await makePage(world, CAMPAIGN, 0, false))
})

const soldOut = (page: Page, answer: string) => page.getByRole('radiogroup', { name: /^Sold out/ }).getByRole('radio', { name: answer, exact: true })

Then('neither Yes nor No is chosen', async ({ page }) => {
  for (const answer of ['Yes', 'No']) await expect(soldOut(page, answer)).not.toBeChecked()
})

When('I choose No with the keyboard', async ({ page }) => {
  await soldOut(page, 'Yes').focus()
  await page.keyboard.press('ArrowDown')
  await expect(soldOut(page, 'No')).toBeChecked()
})

Then('the site is told that the concert is not sold out', async ({ world }) => {
  await expect.poll(async () => (await delivered(world, CAMPAIGN))?.sold_out).toBe(false)
})

const onPage = (page: Page, words: string) => page.frameLocator('iframe').getByText(words).first()

Then('the page shows the headline in {word}', async ({ page }, language: string) => {
  await expect(onPage(page, language === 'Danish' ? HEADLINE.da : HEADLINE.en)).toBeVisible()
})

Then('both languages of the headline are saved', async ({ world }) => {
  const { s, p, inst } = project(world)
  await expect.poll(async () => (await seed.draft(inst, s, p, subject(world).id)).body.headline).toEqual(HEADLINE)
})

When('I press the keys for Undo', async ({ page }) => {
  await shortcut(page, 'z')
})

Then('my change is gone from the screen', async ({ page }) => {
  await expect(field(page, 'Summary')).toHaveValue('')
})

Then('the page is saved without my change', async ({ world }) => {
  const { s, p, inst } = project(world)
  await expect.poll(async () => (await seed.draft(inst, s, p, subject(world).id)).body.summary ?? '').toBe('')
})
