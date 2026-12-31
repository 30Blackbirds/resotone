// Steps about the components of a page: choosing one in Layers, on the page or
// in the panel, and adding, copying and deleting one (US-R112 to US-R118).
import { expect, type Locator, type Page } from '@playwright/test'
import { band, richText, text, tour } from '../../test/fake'
import { seed } from '../support/seed'
import { Given, Then, When, type World } from '../support/fixtures'
import { CAMPAIGN, makePage, subject, subjects } from './content'
import { escape } from './common'
import { project } from './globals'

export const HEADLINE = band(0).name
export const CARDS: Record<string, string> = { first: band(1).name, second: tour(0).name }
export const PROSE = text(2)

interface Stored {
  _type: string
  _key?: string
  headline?: string
  items?: Stored[]
}

const cards = () => Object.values(CARDS).map((title) => ({ _type: 'card', title }))

Given('the project has a page with a banner, two cards in a grid and a text', async ({ world }) => {
  const { s, p, inst } = project(world)
  await seed.component(inst, s, p, 'banner', 'nestable', [{ name: 'headline', type: 'string', label: 'Headline', useAsTitle: true }])
  await seed.component(inst, s, p, 'card', 'nestable', [{ name: 'title', type: 'string', label: 'Title', useAsTitle: true }])
  await seed.component(inst, s, p, 'grid', 'nestable', [{ name: 'items', type: 'blocks', label: 'Items', allow: ['card'], minItems: 1, maxItems: 3 }])
  await seed.component(inst, s, p, 'prose', 'nestable', [{ name: 'words', type: 'richtext', label: 'Words' }])
  await seed.component(inst, s, p, CAMPAIGN, 'content_type', [{ name: 'body', type: 'blocks', label: 'Body', allow: ['banner', 'grid', 'prose'] }])
  const body = [{ _type: 'banner', headline: HEADLINE }, { _type: 'grid', items: cards() }, { _type: 'prose', words: richText(PROSE) }]
  subjects.set(world, await makePage(world, CAMPAIGN, 0, false, { body }))
})

Given('the project has another page', async ({ world }) => {
  await makePage(world, CAMPAIGN, 1, false, { body: [] })
})

// --- The parts of the editor --------------------------------------------------------

export const panel = (page: Page) => page.getByRole('tabpanel', { name: 'Edit', exact: true })
/** A list of components in the panel, by the name of its field. */
const list = (page: Page, field: RegExp) => panel(page).getByRole('list', { name: field })
const bodyList = (page: Page, world: World) => list(page, new RegExp(`^Body of ${escape(subject(world).title)}`))
const row = (within: Locator, name: string) => within.getByRole('button', { name: new RegExp(`^${escape(name)}( ·|$)`) })
const path = (page: Page) => panel(page).getByRole('navigation', { name: 'Path' })
/** The buttons of the selected component, apart from those of the page. */
const actions = (page: Page) => panel(page).getByRole('group').filter({ has: page.getByRole('button', { name: 'Move up' }) })
export const layer = (page: Page, name: string) => page.getByRole('tree', { name: 'Layers' }).getByRole('treeitem', { name, exact: true })
/** A component as the generic preview draws it, since the project has no site. */
const onPage = (page: Page, words: string) => page.frameLocator('iframe').locator('[data-resotone-path]').filter({ hasText: words }).last()

When('I open {string} beside the page', async ({ page }, name: string) => {
  await page.getByRole('group', { name: 'Side panel' }).getByRole('button', { name, exact: true }).click()
})

When('I open {string} about the page', async ({ page }, name: string) => {
  await page.getByRole('tablist', { name: 'Page details' }).getByRole('tab', { name, exact: true }).click()
})

// --- Choosing a component -------------------------------------------------------------

When('I choose the {word} card in Layers', async ({ page }, which: string) => {
  await layer(page, `card · ${CARDS[which]}`).click()
})

When('I click the {word} card on the page', async ({ page }, which: string) => {
  await onPage(page, CARDS[which]!).click()
})

When('I choose {string} in the list of components', async ({ page, world }, name: string) => {
  await row(bodyList(page, world), name).click()
  await expect(panel(page).getByRole('heading', { name, exact: true })).toBeVisible()
})

When('I go to {string} by the path', async ({ page }, name: string) => {
  await path(page).getByRole('button', { name, exact: true }).click()
})

Then('the {word} card is selected on the page, in Layers and in the panel', async ({ page }, which: string) => {
  const title = CARDS[which]!
  await expect(layer(page, `card · ${title}`)).toHaveAttribute('aria-selected', 'true')
  await expect(panel(page).getByRole('heading', { name: 'card', exact: true })).toBeVisible()
  await expect(panel(page).getByRole('textbox', { name: /^Title/ })).toHaveValue(title)
  // The mark is on the card, whichever of its parts was clicked.
  const marked = page.frameLocator('iframe').getByText('Selected component')
  await expect(marked).toHaveCount(1)
  await expect(marked.locator('..')).toContainText(title)
  for (const other of Object.values(CARDS).filter((c) => c !== title)) await expect(marked.locator('..')).not.toContainText(other)
})

Then('no component of the page is selected', async ({ page, world }) => {
  await expect(onPage(page, HEADLINE)).toBeVisible()
  await expect(page.frameLocator('iframe').getByText('Selected component')).toHaveCount(0)
  await expect(bodyList(page, world)).toBeVisible()
})

Then('the path is the page, {string} and {string}', async ({ page, world }, a: string, b: string) => {
  await expect(path(page)).toHaveText(new RegExp(`^\\s*${escape(subject(world).title)}\\s*/\\s*${a}\\s*/\\s*${b}\\s*$`))
})

// --- Adding, copying and deleting ------------------------------------------------------

/** A field that holds components, by its label. */
const field = (page: Page, label: string) => panel(page).locator('[data-field-path]').filter({ has: page.getByRole('list', { name: new RegExp(`^${label}`) }) })

When('I add a component under {string}', async ({ page }, label: string) => {
  await field(page, label).getByRole('button', { name: 'Add component' }).click()
})

Then('there is no way to add a component under {string}', async ({ page }, label: string) => {
  await expect(field(page, label)).toBeVisible()
  await expect(field(page, label).getByRole('button', { name: 'Add component' })).toHaveCount(0)
})

When('I choose {string} in the dialog', async ({ page }, name: string) => {
  await page.getByRole('dialog', { name: 'Add component' }).getByRole('button', { name, exact: true }).click()
})

When('I press {string} for the component', async ({ page }, name: string) => {
  await actions(page).getByRole('button', { name, exact: true }).click()
})

When('I undo the deletion', async ({ page }) => {
  await page.getByRole('status').getByRole('button', { name: 'Undo', exact: true }).click()
})

Then('the list of components has no {string}', async ({ page, world }, name: string) => {
  await expect(row(bodyList(page, world), 'banner')).toBeVisible()
  await expect(row(bodyList(page, world), name)).toHaveCount(0)
})

Then('the page is as it was, with {string} selected', async ({ page, world }, name: string) => {
  await expect(row(bodyList(page, world), name)).toHaveAttribute('aria-current', 'true')
  await expect(bodyList(page, world).getByRole('listitem')).toHaveCount(3)
  await expect(page.getByRole('button', { name: 'Save', exact: true })).toBeDisabled()
})

export const storedBody = async (world: World) => {
  const { s, p, inst } = project(world)
  return (await seed.draft(inst, s, p, subject(world).id)).body.body as Stored[]
}

Then('the page is saved with {int} cards in the grid', async ({ world }, n: number) => {
  await expect.poll(async () => (await storedBody(world))[1]!.items!.length).toBe(n)
})

Then('the page is saved with the grid twice, each component with a key of its own', async ({ world }) => {
  await expect.poll(async () => (await storedBody(world)).map((c) => c._type)).toEqual(['banner', 'grid', 'grid', 'prose'])
  const all = (await storedBody(world)).flatMap((c) => [c, ...(c.items ?? [])])
  expect(all).toHaveLength(8)
  expect(new Set(all.map((c) => c._key ?? '')).size).toBe(8)
})

Then('the page shows the banner and both cards', async ({ page }) => {
  for (const words of [HEADLINE, ...Object.values(CARDS)]) await expect(onPage(page, words)).toBeVisible()
})

// --- A viewer -----------------------------------------------------------------------------

Then('I can read {string} and not change it', async ({ page }, label: string) => {
  const input = panel(page).getByRole('textbox', { name: new RegExp(`^${label}`) })
  await expect(input).toHaveValue(HEADLINE)
  await expect(input).toBeDisabled()
})

Then('I can read the text without a toolbar, and not change it', async ({ page }) => {
  await expect(panel(page).getByText(PROSE)).toBeVisible()
  await expect(panel(page).locator('[contenteditable="true"]')).toHaveCount(0)
  await expect(panel(page).getByRole('button', { name: 'Bold', exact: true })).toHaveCount(0)
})

Then('there is nothing to add, move, copy or delete a component with', async ({ page }) => {
  for (const name of ['Add component', 'Move up', 'Move down', 'Duplicate', 'Delete']) await expect(page.getByRole('main').getByRole('button', { name, exact: true })).toHaveCount(0)
})
