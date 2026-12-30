// Steps about pages: creating one, saving and publishing it in the editor, and
// what stops a publish. The project's content types and pages are arranged
// through the API; titles and texts come from rockfaker (seed 42).
import { expect, type Locator, type Page } from '@playwright/test'
import { album, tag, text } from '../../test/fake'
import { seed, slug } from '../support/seed'
import { Given, Then, When, type World } from '../support/fixtures'
import { escape } from './common'
import { project } from './globals'

/** The content type most scenarios use: one plain text field. */
export const TYPE = 'release'
/** A content type whose page holds a component with two required fields. */
export const CAMPAIGN = 'campaign'

/** The page a scenario is about, and what was typed in it. */
interface Subject {
  id: string
  title: string
}
export const subjects = new WeakMap<World, Subject>()
export const subject = (world: World): Subject => {
  const s = subjects.get(world)
  if (!s) throw new Error('no page was made in this scenario')
  return s
}

export const NEW_TITLE = album(3).title
const TYPED = text(0)
export const SUMMARY = text(5)
const TYPED_LATER = text(1)

// --- Arranging the project ------------------------------------------------------

async function contentType(world: World) {
  const { s, p, inst } = project(world)
  await seed.component(inst, s, p, TYPE, 'content_type', [
    { name: 'summary', type: 'string', label: 'Summary' },
    { name: 'related', type: 'reference', label: 'Related release', ref: TYPE },
  ])
}

export async function makePage(world: World, type: string, index: number, publish: boolean, body?: Record<string, unknown>) {
  const { s, p, inst } = project(world)
  const title = album(index).title
  const { id } = await seed.page(inst, s, p, type, title, slug(title, world.tag), publish, body)
  return { id, title }
}

Given('the project has a content type', async ({ world }) => {
  await contentType(world)
})

Given('the project has no content types', async ({ world }) => {
  const { s, p, inst } = project(world)
  await seed.noContentTypes(inst, s, p)
})

Given('the project has a page that is a draft', async ({ world }) => {
  await contentType(world)
  subjects.set(world, await makePage(world, TYPE, 0, false))
})

Given('the project has {int} more pages', async ({ world }, count: number) => {
  const { s, p, inst } = project(world)
  await Promise.all(Array.from({ length: count }, (_, i) => seed.page(inst, s, p, TYPE, album(1 + (i % 5)).title, slug(`more ${i}`, world.tag), false)))
})

Given('the project has a page that is published', async ({ world }) => {
  await contentType(world)
  subjects.set(world, await makePage(world, TYPE, 0, true))
})

Given('the project has a page with a summary that is published', async ({ world }) => {
  await contentType(world)
  subjects.set(world, await makePage(world, TYPE, 0, true, { summary: SUMMARY }))
})

Given('that page is chosen as the home page', async ({ world }) => {
  const { s, p, inst } = project(world)
  await seed.homePage(inst, s, p, subject(world).id)
})

When('I click the project on the projects overview', async ({ page, world }) => {
  await page.goto('/')
  await page.getByRole('main').getByRole('link', { name: new RegExp(escape(world.workspace('I').project.name)) }).click()
})

Then('its home page is open in the editor', async ({ page, world }) => {
  const { id, title } = subject(world)
  await expect(page).toHaveURL(new RegExp(`/${TYPE}/${id}$`))
  await expect(page.getByRole('heading', { name: title, level: 1 })).toBeVisible()
})

Then('the menu bar names my organisation and the project', async ({ page, world }) => {
  const { org, project: p } = world.workspace('I')
  await expect(page.getByRole('banner').getByText(org.name)).toBeVisible()
  await expect(page.getByRole('banner').getByText(p.name)).toBeVisible()
})

Given('the project has a published page with unpublished changes', async ({ world }) => {
  await contentType(world)
  const page = await makePage(world, TYPE, 0, true)
  const { s, p, inst } = project(world)
  await seed.saveDraft(inst, s, p, page.id, { body: { summary: TYPED } })
  subjects.set(world, page)
})

Given('the project has a page that links to an unpublished page', async ({ world }) => {
  await contentType(world)
  const other = await makePage(world, TYPE, 1, false)
  subjects.set(world, await makePage(world, TYPE, 0, false, { related: other.id }))
})

Given('the project has a page with a banner whose required fields are empty', async ({ world }) => {
  const { s, p, inst } = project(world)
  await seed.component(inst, s, p, 'banner', 'nestable', [
    { name: 'headline', type: 'string', label: 'Headline', required: true },
    { name: 'intro', type: 'string', label: 'Intro', required: true },
  ])
  await seed.component(inst, s, p, CAMPAIGN, 'content_type', [{ name: 'sections', type: 'blocks', label: 'Sections', allow: ['banner'] }])
  subjects.set(world, await makePage(world, CAMPAIGN, 0, false, { sections: [{ _type: 'banner' }] }))
})

// The field is three components down, in the second tab of the last one.
Given('the project has a page with a required field in the second tab of a nested component', async ({ world }) => {
  const { s, p, inst } = project(world)
  await seed.component(inst, s, p, 'button', 'nestable', [
    { name: 'address', type: 'string', label: 'Address' },
    { name: 'button_text', type: 'string', label: 'Button text', required: true, group: 'SEO' },
  ])
  await seed.component(inst, s, p, 'panel', 'nestable', [{ name: 'action', type: 'component', label: 'Action', component: 'button' }])
  await seed.component(inst, s, p, 'grid', 'nestable', [{ name: 'panels', type: 'blocks', label: 'Panels', allow: ['panel'] }])
  await seed.component(inst, s, p, CAMPAIGN, 'content_type', [
    { name: 'lead', type: 'string', label: 'Lead', group: 'Page' },
    { name: 'sections', type: 'blocks', label: 'Sections', allow: ['grid'], group: 'Sections' },
  ])
  subjects.set(world, await makePage(world, CAMPAIGN, 0, false, { sections: [{ _type: 'grid', panels: [{ _type: 'panel', action: { _type: 'button' } }] }] }))
})

When('I press the tab {string}', async ({ page }, name: string) => {
  await page.getByRole('tab', { name, exact: true }).click()
})

Then('I do not see the field {string}', async ({ page }, label: string) => {
  await expect(input(page, label)).toHaveCount(0)
})

// --- Creating a page ----------------------------------------------------------------

When('I choose {string} in the New menu', async ({ page }, item: string) => {
  await page.getByRole('banner').getByRole('button', { name: 'New', exact: true }).click()
  await page.getByRole('menuitem', { name: item, exact: true }).click()
})

When('I run {string} from the command palette', async ({ page }, action: string) => {
  await page.getByRole('banner').getByRole('button', { name: /Search/ }).click()
  await page.getByRole('combobox', { name: 'Search pages, projects and actions' }).fill(action)
  await page.getByRole('option', { name: action, exact: true }).click()
})

export const newPage = (page: Page) => page.getByRole('dialog', { name: 'New document' })
const typeChoice = (page: Page) => newPage(page).getByRole('combobox', { name: /^Content type/ })
const newTitle = (page: Page) => newPage(page).getByRole('textbox', { name: /^Title/ })

Then('I can create a page', async ({ page }) => {
  await expect(typeChoice(page)).toBeVisible()
})

Then('I am no longer creating a page', async ({ page }) => {
  await expect(newPage(page)).toHaveCount(0)
})

When('I choose the content type', async ({ page }) => {
  await typeChoice(page).selectOption(TYPE)
})

When('I give the page a title', async ({ page }) => {
  await newTitle(page).fill(NEW_TITLE)
})

Then('the title is still there', async ({ page }) => {
  await expect(newTitle(page)).toHaveValue(NEW_TITLE)
})

Then('the dialog {string} asks for {string} and {string}', async ({ page }, title: string, a: string, b: string) => {
  const dialog = page.getByRole('dialog', { name: title })
  for (const label of [a, b]) await expect(dialog.getByLabel(label)).toBeVisible()
})

Then('the button {string} is disabled', async ({ page }, name: string) => {
  await expect(page.getByRole('button', { name, exact: true })).toBeDisabled()
})

Then('the button {string} is enabled', async ({ page }, name: string) => {
  await expect(page.getByRole('button', { name, exact: true })).toBeEnabled()
})

Then('the new page is open in the editor as {string}', async ({ page }, state: string) => {
  await expect(inTree(page, NEW_TITLE)).toHaveAttribute('aria-current', 'page')
  await expect(inTree(page, NEW_TITLE)).toContainText(state)
})

// --- The page tree and the editor ---------------------------------------------------

export const tree = (page: Page) => page.getByRole('navigation', { name: 'Pages' })
/** A page's row in the tree: its title and its lamp's word. */
export const inTree = (page: Page, title: string) => tree(page).getByRole('button', { name: new RegExp(`^${escape(title)}`) })

When('I open the page in the editor', async ({ page, world }) => {
  await inContent(page, subject(world).title).click()
  await expect(inTree(page, subject(world).title)).toHaveAttribute('aria-current', 'page')
})

Then('the page tree scrolls, and the editor does not', async ({ page }) => {
  // The first list is the pages; the last is what the lamps mean.
  const last = tree(page).getByRole('list').first().getByRole('listitem').last()
  await expect(last).not.toBeInViewport()
  const tooLong = () => page.evaluate(() => document.documentElement.scrollHeight - document.documentElement.clientHeight)
  expect(await tooLong()).toBe(0)
  await last.scrollIntoViewIfNeeded()
  await expect(last).toBeInViewport()
  expect(await page.evaluate(() => window.scrollY)).toBe(0)
})

Then('the page tree shows the page as {string}', async ({ page, world }, state: string) => {
  await expect(inTree(page, subject(world).title)).toContainText(state)
})

const input = (page: Page, label: string) => page.getByRole('main').getByRole('textbox', { name: new RegExp(`^${escape(label)}`) })

When('I change the page', async ({ page }) => {
  await input(page, 'Summary').fill(TYPED)
})

When('I change the page again', async ({ page }) => {
  await input(page, 'Summary').fill(TYPED_LATER)
})

Then('I see what was removed from the summary and what was added', async ({ page }) => {
  const changes = page.getByRole('region', { name: 'Changes', exact: true })
  await expect(changes.getByRole('status').filter({ hasText: /^1 change$/ })).toBeVisible()
  await expect(changes.getByRole('deletion').first()).toContainText(`removed: ${SUMMARY.split(' ')[0]}`)
  await expect(changes.getByRole('insertion').first()).toContainText(`added: ${TYPED.split(' ')[0]}`)
})

Then('my change is still on screen', async ({ page }) => {
  await expect(input(page, 'Summary')).toHaveValue(TYPED)
})

/** What the project's own copy of the page holds: a save that only looked
 *  like one is seen here. */
async function expectStored(world: World, summary: string, status?: string) {
  const { s, p, inst } = project(world)
  await expect
    .poll(async () => {
      const draft = await seed.draft(inst, s, p, subject(world).id)
      return { summary: draft.body.summary, status: draft.status }
    })
    .toMatchObject({ summary, ...(status && { status }) })
}

/** The page's fields as the delivery API gives them to a site; nothing while it
 *  is not published. */
export async function delivered(world: World, type: string): Promise<Record<string, unknown> | undefined> {
  const { s, p, inst } = project(world)
  world.deliveryKey ||= await seed.deliveryKey(inst, s, p, 'Site', 'published')
  const res = await fetch(`${inst.api}/delivery/v1/by-id/${type}/${subject(world).id}`, { headers: { authorization: `Bearer ${world.deliveryKey}` } })
  return res.ok ? ((await res.json()) as { data: Record<string, unknown> }).data : undefined
}

Then('my change is saved', async ({ world }) => {
  await expectStored(world, TYPED)
})

Then('my second change is saved', async ({ world }) => {
  await expectStored(world, TYPED_LATER)
})

Then('my change is published', async ({ world }) => {
  await expectStored(world, TYPED, 'published')
})

/** Presses a shortcut as this browser's Studio writes it: with ⌘ on a Mac, with
 *  Ctrl elsewhere. The Search button shows which. */
export async function shortcut(page: Page, keys: string) {
  const search = await page.getByRole('banner').getByRole('button', { name: 'Search' }).innerText()
  await page.keyboard.press(`${search.includes('Ctrl') ? 'Control' : 'Meta'}+${keys}`)
}

When('I press the keys for Save', async ({ page }) => {
  await shortcut(page, 's')
})

/** Each way to publish, as a scenario names it. */
When('I publish with {string}', async ({ page }, how: string) => {
  if (how === 'the button') await page.getByRole('button', { name: 'Publish', exact: true }).click()
  else if (how === 'the keyboard') await shortcut(page, 'Shift+p')
  else if (how === 'the command palette') {
    await page.getByRole('banner').getByRole('button', { name: /Search/ }).click()
    await page.getByRole('combobox', { name: 'Search pages, projects and actions' }).fill('Publish this page')
    await page.getByRole('option', { name: 'Publish this page', exact: true }).click()
  } else if (how === 'Publish later') {
    await page.getByRole('button', { name: 'More publishing actions' }).click()
    await page.getByRole('menuitem', { name: 'Publish later…' }).click()
    await page.getByRole('dialog', { name: 'Publish later' }).getByRole('button', { name: 'Schedule', exact: true }).click()
  } else throw new Error(`no way to publish called "${how}"`)
})

Then('I am not asked to confirm', async ({ page }) => {
  await expect(page.getByRole('dialog').or(page.getByRole('alertdialog'))).toHaveCount(0)
})

When('I open the publishing menu', async ({ page }) => {
  await page.getByRole('button', { name: 'More publishing actions' }).click()
})

When('I choose {string} in the publishing menu', async ({ page }, item: string) => {
  await page.getByRole('menuitem', { name: item, exact: true }).click()
})

Then('the publishing menu has {string}', async ({ page }, item: string) => {
  await expect(page.getByRole('menuitem', { name: item, exact: true })).toBeVisible()
})

Then('the publishing menu does not have {string}', async ({ page }, item: string) => {
  await expect(page.getByRole('menuitem').first()).toBeVisible()
  await expect(page.getByRole('menuitem', { name: item, exact: true })).toHaveCount(0)
})

// --- When something goes wrong --------------------------------------------------------

/** The calls a scenario can break, as the address and method they go to. */
const CALLS: Record<string, { url: string; method: string }> = {
  'creating a page': { url: '**/api/v1/documents', method: 'POST' },
  saving: { url: '**/api/v1/documents/*/draft', method: 'PUT' },
}

Given('the connection is lost while {string}', async ({ page }, what: string) => {
  const call = CALLS[what]
  if (!call) throw new Error(`no call for "${what}"; known: ${Object.keys(CALLS).join(', ')}`)
  await page.route(call.url, (route) => (route.request().method() === call.method ? route.abort('failed') : route.fallback()))
})

When('the connection is back', async ({ page }) => {
  await page.unrouteAll()
})

Given('the server fails to publish', async ({ page }) => {
  await page.route('**/api/v1/documents/*/publish', (route) => route.fulfill({ status: 500, json: { error: 'internal error' } }))
})

// --- Leaving with unsaved changes ----------------------------------------------------------

When('I choose {string} in the project menu', async ({ page, world }, item: string) => {
  const { name } = project(world).p
  await page.getByRole('banner').getByRole('button', { name: new RegExp(escape(name)) }).click()
  await page.getByRole('menuitem', { name: item, exact: true }).or(page.getByRole('menuitemcheckbox', { name: item, exact: true })).click()
})

Then('the browser asks before it closes the tab', async ({ page }) => {
  const asked = page.waitForEvent('dialog')
  await page.close({ runBeforeUnload: true })
  const dialog = await asked
  expect(dialog.type()).toBe('beforeunload')
  await dialog.dismiss()
})

// --- Required fields ------------------------------------------------------------------------

When('I fill in {string}', async ({ page }, label: string) => {
  await input(page, label).fill(TYPED)
})

When('I open the banner', async ({ page }) => {
  await page.getByRole('main').getByRole('button', { name: 'banner' }).click()
})

Then('the banner is open with the cursor in {string}', async ({ page }, label: string) => {
  await expect(input(page, label)).toBeFocused()
})

Then('the cursor is in {string}', async ({ page }, label: string) => {
  await expect(input(page, label)).toBeFocused()
})

Then('the page is not published', async ({ page, world }) => {
  const { s, p, inst } = project(world)
  await expect(inTree(page, subject(world).title)).toContainText('Draft')
  expect((await seed.draft(inst, s, p, subject(world).id)).status).toBe('draft')
})

Then('the list {string} has {string} and {string}', async ({ page }, heading: string, a: string, b: string) => {
  const list = page.getByRole('listitem').filter({ has: page.getByRole('button') })
  await expect(page.getByText(heading).filter({ visible: true }).first()).toBeVisible()
  for (const line of [a, b]) await expect(list.getByRole('button', { name: line, exact: true })).toBeVisible()
})

Then('the field {string} is marked {string}', async ({ page }, label: string, words: string) => {
  await expect(page.getByText(`${label} is required. ${words}`, { exact: false })).toBeVisible()
})

// --- The Bin --------------------------------------------------------------------------------

/** A page's row in Content. */
export const inContent = (page: Page, title: string) => page.getByRole('main').getByRole('link', { name: new RegExp(escape(title)) })

Given('the project has a {word} page in the Bin', async ({ world }, state: string) => {
  await contentType(world)
  const page = await makePage(world, TYPE, 0, state === 'published')
  const { s, p, inst } = project(world)
  await seed.binPage(inst, s, p, page.id)
  subjects.set(world, page)
})

Then('I am asked whether to move the page to the Bin', async ({ page, world }) => {
  const question = page.getByRole('dialog').or(page.getByRole('alertdialog'))
  await expect(question).toContainText(`Move ${subject(world).title} to the Bin?`)
  for (const name of ['Cancel', 'Move to Bin']) await expect(question.getByRole('button', { name, exact: true })).toBeVisible()
})

/** A page's menu, the same in its row of the tree and in the document bar. */
export const pageMenu = (where: Locator, title: string) => where.getByRole('button', { name: `Actions for ${title}`, exact: true })

When("I choose {string} in the page's menu", async ({ page, world }, item: string) => {
  // The last one: the tree is before the document bar.
  await pageMenu(page.getByRole('main'), subject(world).title).last().click()
  await page.getByRole('menuitem', { name: item, exact: true }).click()
})

When('I delete the page from the page tree', async ({ page, world }) => {
  await pageMenu(tree(page), subject(world).title).click()
  await page.getByRole('menuitem', { name: 'Move to Bin', exact: true }).click()
})

When('I delete the other page from the page tree', async ({ page }) => {
  await pageMenu(tree(page), album(1).title).click()
  await page.getByRole('menuitem', { name: 'Move to Bin', exact: true }).click()
})

Then('the page is not in Content', async ({ page, world }) => {
  await expect(page.getByRole('heading', { name: 'Content', exact: true })).toBeVisible()
  await expect(page.getByRole('heading', { name: 'No content yet' })).toBeVisible()
  await expect(inContent(page, subject(world).title)).toHaveCount(0)
})

Then('the page is in Content as {string}', async ({ page, world }, state: string) => {
  await expect(inContent(page, subject(world).title)).toContainText(state)
})

When('I press the page in Content', async ({ page, world }) => {
  await inContent(page, subject(world).title).click()
})

const bin = (page: Page) => page.getByRole('dialog', { name: 'Bin', exact: true })

Then('the page is in the Bin', async ({ page, world }) => {
  await expect(bin(page).getByText(subject(world).title, { exact: true })).toBeVisible()
  await expect(bin(page).getByRole('button', { name: `Restore ${subject(world).title}`, exact: true })).toBeVisible()
  await expect(inContent(page, subject(world).title)).toHaveCount(0)
})

When('I restore the page', async ({ page, world }) => {
  await bin(page).getByRole('button', { name: `Restore ${subject(world).title}`, exact: true }).click()
  await expect(bin(page).getByText('The Bin is empty')).toBeVisible()
})

When('I press "Delete for good" on the page', async ({ page, world }) => {
  await bin(page).getByRole('button', { name: `Delete for good: ${subject(world).title}`, exact: true }).click()
})

// --- Tags on a page ---------------------------------------------------------------------------

const TAG = tag(0)
const pageTags = (page: Page) => page.getByRole('main').getByRole('group', { name: 'Tags', exact: true })

Given('the project has another page and a tag', async ({ world }) => {
  await makePage(world, TYPE, 1, false)
  const { s, p, inst } = project(world)
  await seed.tag(inst, s, p, TAG)
})

When('I add the tag to the page', async ({ page }) => {
  await pageTags(page).getByRole('combobox', { name: 'Add a tag' }).selectOption({ label: TAG })
})

Then('the page has the tag', async ({ page }) => {
  await expect(pageTags(page).getByRole('button', { name: `Remove the tag ${TAG}` })).toBeVisible()
})

When('I choose the tag in the page tree', async ({ page }) => {
  await tree(page).getByRole('combobox', { name: 'Add a tag' }).selectOption({ label: TAG })
})

/** Two tags; the page has both, another page the first. */
const TAGS = [tag(1), tag(2)]
const others = new WeakMap<World, string>()
Given('the project has a page with two tags and a page with one of them', async ({ world }) => {
  await contentType(world)
  const { s, p, inst } = project(world)
  for (const label of TAGS) await seed.tag(inst, s, p, label)
  const [both, one] = [await makePage(world, TYPE, 0, false), await makePage(world, TYPE, 1, false)]
  const names = TAGS.map((label) => slug(label, 'tag'))
  await seed.setTags(inst, s, p, both.id, names)
  await seed.setTags(inst, s, p, one.id, names.slice(0, 1))
  subjects.set(world, both)
  others.set(world, one.title)
})
When(/^I choose the (first|second) tag in the page tree$/, async ({ page }, which: string) => {
  await tree(page).getByRole('combobox', { name: 'Add a tag' }).selectOption({ label: TAGS[which === 'first' ? 0 : 1]! })
})
Then('the page tree says {string}', async ({ page }, count: string) => {
  await expect(tree(page).getByRole('status').filter({ hasText: count })).toBeVisible()
})
Then('the page tree shows both pages', async ({ page, world }) => {
  for (const title of [subject(world).title, others.get(world)!]) await expect(inTree(page, title)).toBeVisible()
})

Then('the page tree shows only the page', async ({ page, world }) => {
  await expect(inTree(page, album(1).title)).toHaveCount(0)
  await expect(inTree(page, subject(world).title)).toBeVisible()
})
