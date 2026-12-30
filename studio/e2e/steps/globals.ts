// Steps about Global settings (US-R150–R156): the global components a project
// has, arranged through the API, and what a person does with them in the
// overlay. Names and values come from rockfaker (seed 42); component names
// are made of them with letters and digits only, as a component name must be.
import { expect, type Locator, type Page } from '@playwright/test'
import { album, band, text, venue } from '../../test/fake'
import { SUBJECTS } from '../support/mail'
import { seed, slug } from '../support/seed'
import { field } from '../support/fields'
import { Given, Then, When, type World } from '../support/fixtures'
import { LINKS } from './accounts'
import { escape, pressable } from './common'

const ident = (s: string) => s.normalize('NFKD').replace(/[^A-Za-z0-9]/g, '')

/** The navigation a scenario starts with, and the one it adds. */
export const NAV = ident(venue(0).name)
export const NEW_NAV = ident(venue(1).name)
export const RENAMED_NAV = ident(venue(2).name)

/** What the fields are filled with. */
const SITE_NAME = band(0).name
const OTHER_SITE_NAME = band(1).name
const FOOTER = text(0)

/** The general settings component of the prototype: the fields of US-R150. */
const GENERAL_FIELDS = [
  { name: 'siteName', type: 'string', label: 'Site name' },
  { name: 'logo', type: 'asset', label: 'Logo' },
  { name: 'contactEmail', type: 'string', label: 'Contact email', help: 'Where visitors write to' },
  { name: 'address', type: 'text', label: 'Address' },
  { name: 'footerText', type: 'string', label: 'Footer text', required: true },
]
const SEO_FIELDS = [
  { name: 'titlePattern', type: 'string', label: 'Title pattern', help: '{page} is the title of the page' },
  { name: 'defaultDescription', type: 'text', label: 'Default description', help: 'Used when a page has no description of its own' },
  { name: 'shareImage', type: 'asset', label: 'Default share image' },
]
const TRANSLATED_FIELDS = [{ name: 'tagline', type: 'string', label: 'Tagline', i18n: true }]

/** The part whose project the scenario is about: the inviter's when there is
 *  one, else mine. */
export function owner(world: World): string {
  return world.workspaces.has('the inviter') ? 'the inviter' : 'I'
}
export function project(world: World) {
  const who = owner(world)
  return { s: world.session(who), p: world.workspace(who).project, inst: world.installation }
}

/** Pages the navigation links to, by their part in the scenario. */
const pages = new WeakMap<World, Record<string, { id: string; title: string; slug: string }>>()

async function makePages(world: World) {
  const { s, p, inst } = project(world)
  // A new project may already have a content type "page".
  await seed.component(inst, s, p, 'page', 'content_type', [{ name: 'intro', type: 'string', label: 'Intro' }]).catch((e: Error) => {
    if (!/ 409:/.test(e.message)) throw e
  })
  const out: Record<string, { id: string; title: string; slug: string }> = {}
  for (const [part, i, publish] of [['published', 0, true], ['draft', 1, false], ['spare', 2, true]] as const) {
    const title = album(i).title
    const pageSlug = slug(title, world.tag)
    const d = await seed.page(inst, s, p, 'page', title, pageSlug, publish)
    out[part] = { id: d.id, title, slug: pageSlug }
  }
  pages.set(world, out)
  return out
}

// --- Arranging the project ------------------------------------------------------

Given('the project has the general settings component', async ({ world }) => {
  const { s, p, inst } = project(world)
  await seed.component(inst, s, p, 'General', 'global', GENERAL_FIELDS)
})

Given('the project has the SEO defaults component', async ({ world }) => {
  const { s, p, inst } = project(world)
  await seed.component(inst, s, p, 'SEO_defaults', 'global', SEO_FIELDS)
})

Given('the project has a global component with a translated field', async ({ world }) => {
  const { s, p, inst } = project(world)
  await seed.component(inst, s, p, 'Branding', 'global', TRANSLATED_FIELDS)
})

Given('the project has a navigation', async ({ world }) => {
  const { s, p, inst } = project(world)
  await seed.navigation(inst, s, p, NAV)
})

Given('the project has a navigation with three items', async ({ world }) => {
  const { s, p, inst } = project(world)
  const pg = await makePages(world)
  await seed.navigation(inst, s, p, NAV)
  await seed.globalDraft(inst, s, p, NAV, {
    items: [
      { _key: 'a', label: band(2).name, link: { kind: 'page', target: pg.published!.id } },
      { _key: 'b', label: band(3).name, link: { kind: 'url', target: 'https://example.com/tickets' } },
      { _key: 'c', label: band(4).name, link: { kind: 'page', target: pg.draft!.id } },
    ],
  })
})

Given('the navigation is published', async ({ world }) => {
  const { s, p, inst } = project(world)
  await seed.publishGlobal(inst, s, p, NAV)
})

Given('the project has pages', async ({ world }) => {
  await makePages(world)
})

Given('the general settings are published', async ({ world }) => {
  const { s, p, inst } = project(world)
  await seed.globalDraft(inst, s, p, 'General', { siteName: SITE_NAME, footerText: FOOTER })
  await seed.publishGlobal(inst, s, p, 'General')
})

Given('the general settings have changes that are not published', async ({ world }) => {
  const { s, p, inst } = project(world)
  await seed.globalDraft(inst, s, p, 'General', { siteName: SITE_NAME, footerText: FOOTER })
  await seed.publishGlobal(inst, s, p, 'General')
  await seed.globalDraft(inst, s, p, 'General', { siteName: OTHER_SITE_NAME, footerText: FOOTER })
})

Given('{string} gave me the role {string} in the project', async ({ world }, inviter: string, role: string) => {
  const me = world.cast.get('I')
  const { org, project: p } = world.workspace(inviter)
  await seed.invite(world.installation, world.session(inviter), org, me.email, p, role)
  await seed.linkToken(me.email, SUBJECTS.invitation, LINKS.invitation!.path)
})

When('an administrator adds the global component {string} in Components', async ({ world }, name: string) => {
  const { s, p, inst } = project(world)
  await seed.component(inst, s, p, name, 'global', [{ name: 'note', type: 'string', label: 'Note' }])
})

// --- Opening Global settings ----------------------------------------------------------

/** The overlay window and its parts. */
const overlay = (page: Page) => page.getByRole('dialog').filter({ has: page.getByRole('tablist') }).first()
const tab = (page: Page, name: string) => page.getByRole('tab', { name: new RegExp(`^${escape(name)}\\b`) })
const panel = (page: Page) => page.getByRole('tabpanel')
/** A field of the form by its label; SchemaField marks it with its path. */
const fieldBox = (page: Page, label: string): Locator =>
  panel(page).locator('.rz-field').filter({ has: page.locator('.rz-field__label', { hasText: new RegExp(`^\\s*${escape(label)}`) }) }).first()
const input = (page: Page, label: string) => fieldBox(page, label).locator('input, textarea').first()

Given('I open the project', async ({ page, world }) => {
  const { project: p } = world.workspace(owner(world))
  await page.goto('/')
  await page.getByRole('main').getByRole('link', { name: new RegExp(escape(p.name)) }).first().click()
  await expect(page).toHaveURL(/\/content/)
})

When('I open {string} from the menu bar', async ({ page }, section: string) => {
  await page.getByRole('banner').getByRole('button', { name: section, exact: true }).click()
})

When('I go to {string} from the command palette', async ({ page }, section: string) => {
  await page.getByRole('banner').getByRole('button', { name: /Search/ }).click()
  await page.getByRole('combobox', { name: 'Search pages, projects and actions' }).fill(section)
  await page.getByRole('option', { name: section, exact: true }).first().click()
})

When('I open Global settings', async ({ page }) => {
  await page.getByRole('banner').getByRole('button', { name: 'Global settings', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'Global settings', exact: true })).toBeVisible()
})

When('I close the window', async ({ page }) => {
  await page.keyboard.press('Escape')
})

Then('Global settings is open on the tab {string}', async ({ page }, name: string) => {
  await expect(page.getByRole('heading', { name: 'Global settings', exact: true })).toBeVisible()
  await expect(tab(page, name)).toHaveAttribute('aria-selected', 'true')
})

Then('the tabs are {string}', async ({ page }, list: string) => {
  const names = list.split(/,\s*|\s+and\s+/).map((n) => (n === 'the navigation' ? NAV : n))
  const tabs = page.getByRole('tab')
  await expect(tabs).toHaveCount(names.length)
  for (let i = 0; i < names.length; i++) await expect(tabs.nth(i)).toContainText(names[i]!)
})

Then('there is no tab {string}', async ({ page }, name: string) => {
  await expect(page.getByRole('tab').first()).toBeVisible()
  await expect(tab(page, name)).toHaveCount(0)
})

When('I open the tab {string}', async ({ page }, name: string) => {
  await tab(page, name === 'of the navigation' ? NAV : name).click()
})

When('I open the tab of the navigation', async ({ page }) => {
  await tab(page, NAV).click()
})

// --- Fields ---------------------------------------------------------------------------

Then('the tab shows the fields {string}', async ({ page }, list: string) => {
  for (const label of list.split(/,\s*|\s+and\s+/)) await expect(fieldBox(page, label)).toBeVisible()
})

Then('the field {string} is marked required', async ({ page }, label: string) => {
  await expect(fieldBox(page, label).locator('.rz-field__label .gt-input-label__required')).toBeVisible()
})

Then('the field {string} says {string}', async ({ page }, label: string, help: string) => {
  await expect(fieldBox(page, label)).toContainText(help)
})

When('I fill in the site name', async ({ page }) => {
  await input(page, 'Site name').fill(OTHER_SITE_NAME)
})

When('I fill in the site name and the footer text', async ({ page }) => {
  await input(page, 'Site name').fill(OTHER_SITE_NAME)
  await input(page, 'Footer text').fill(FOOTER)
})

When('I fill in the SEO defaults', async ({ page }) => {
  await input(page, 'Title pattern').fill(`{page} · ${SITE_NAME}`)
  await input(page, 'Default description').fill(text(1))
})

Then('the site name still holds what I typed', async ({ page }) => {
  await expect(input(page, 'Site name')).toHaveValue(OTHER_SITE_NAME)
})

Then('the site name is the published one', async ({ page }) => {
  await expect(input(page, 'Site name')).toHaveValue(SITE_NAME)
})

Then('the site name is the changed one', async ({ page }) => {
  await expect(input(page, 'Site name')).toHaveValue(OTHER_SITE_NAME)
})

Then('I can change the fields', async ({ page }) => {
  await expect(input(page, 'Site name')).toBeEditable()
})

Then('I cannot change the fields', async ({ page }) => {
  await expect(input(page, 'Site name')).toBeVisible()
  await expect(input(page, 'Site name')).not.toBeEditable()
})

When('I press {string} in the field {string}', async ({ page }, button: string, label: string) => {
  await fieldBox(page, label).getByRole('button', { name: button }).click()
})

Then('the media library opens to choose a file', async ({ page }) => {
  await expect(page.getByRole('heading', { name: /^Media over / })).toBeVisible()
})

When('I choose {string} in the language menu', async ({ page }, language: string) => {
  await panel(page).getByRole('combobox', { name: 'Language' }).selectOption({ label: language })
})

Then('the field {string} shows only the language {string}', async ({ page }, label: string, locale: string) => {
  const inputs = fieldBox(page, label).locator('input')
  await expect(inputs).toHaveCount(1)
  await expect(inputs.first()).toHaveAttribute('lang', locale)
})

// --- Saving and publishing -----------------------------------------------------------

Then('the general settings are saved as a draft through the API', async ({ world }) => {
  const { s, p, inst } = project(world)
  const g = await seed.global(inst, s, p, 'General')
  expect(g.document.body.siteName).toBe(OTHER_SITE_NAME)
  expect(g.document.status).toBe('draft')
})

Then('the API returns the new published values', async ({ world }) => {
  const { s, p, inst } = project(world)
  const g = await seed.global(inst, s, p, 'General')
  expect(g.document.status).toBe('published')
  expect(g.document.body.siteName).toBe(OTHER_SITE_NAME)
})

Then('the SEO defaults are published', async ({ world }) => {
  const { s, p, inst } = project(world)
  const g = await seed.global(inst, s, p, 'SEO_defaults')
  expect(g.document.status).toBe('published')
  expect(g.document.body.titlePattern).toBe(`{page} · ${SITE_NAME}`)
})

/** What Studio says after an action: a toast or an alert, whichever is on
 *  screen (a hidden lamp label with the same word does not count). */
Then('Studio says {string}', async ({ page }, words: string) => {
  await expect(page.getByText(words, { exact: true }).filter({ visible: true }).first()).toBeVisible()
})

Given('saving fails', async ({ page }) => {
  await page.route('**/api/v1/globals/*/draft', (route) => route.abort('failed'))
})

Then('the tab {string} shows the lamp {string}', async ({ page }, name: string, state: string) => {
  await expect(tab(page, name)).toContainText(state)
})

Then('the tab of the navigation shows the lamp {string}', async ({ page }, state: string) => {
  await expect(tab(page, NAV)).toContainText(state)
})

When('I open the history', async ({ page }) => {
  await panel(page).getByText('History', { exact: true }).click()
})

When('I restore the first version', async ({ page }) => {
  const history = panel(page).getByRole('region', { name: 'History' })
  const restore = history.getByRole('button', { name: 'Restore' })
  await expect(restore.first()).toBeVisible()
  await restore.last().click()
  await page.getByRole('dialog').last().getByRole('button', { name: 'Restore' }).click()
})

When('I press {string} in the dialog', async ({ page }, name: string) => {
  await page.getByRole('dialog').last().getByRole('button', { name, exact: true }).click()
})

// --- Navigation items ------------------------------------------------------------------

const table = (page: Page) => panel(page).getByRole('table')
const row = (page: Page, label: string) => table(page).getByRole('row').filter({ hasText: label })
const grip = (r: Locator) => r.getByRole('button', { name: 'Drag, or use the arrow keys' })
const labels = async (page: Page) => (await table(page).locator('tbody tr').allInnerTexts()).map((t) => t.split('\t').find((c) => c.trim())?.trim() ?? '')

Then('the tab shows the name of the navigation and the word {string}', async ({ page }, word: string) => {
  await expect(panel(page).getByRole('heading', { name: NAV })).toBeVisible()
  await expect(panel(page).getByText(word, { exact: true })).toBeVisible()
})

Then('the items table has the columns {string}', async ({ page }, list: string) => {
  for (const col of list.split(/,\s*|\s+and\s+/)) await expect(table(page).getByRole('columnheader', { name: col })).toBeAttached()
})

Then('every item has a grip and a menu', async ({ page }) => {
  const rows = table(page).locator('tbody tr')
  await expect(rows).toHaveCount(3)
  for (const r of await rows.all()) {
    await expect(grip(r)).toBeEnabled()
    await expect(r.getByRole('button', { name: /Actions for/ })).toBeVisible()
  }
})

Then('the item linking to a page shows the page and its slug', async ({ page, world }) => {
  const pg = pages.get(world)!.published!
  await expect(row(page, band(2).name)).toContainText(pg.title)
  await expect(row(page, band(2).name)).toContainText(`/${pg.slug}`)
})

Then('the item linking to an address shows it marked {string}', async ({ page }, word: string) => {
  await expect(row(page, band(3).name)).toContainText('https://example.com/tickets')
  await expect(row(page, band(3).name)).toContainText(word)
})

Then('the item linking to an unpublished page is flagged {string}', async ({ page }, flag: string) => {
  await expect(row(page, band(4).name)).toContainText(flag)
  await expect(table(page).locator('tbody tr')).toHaveCount(3)
})

Given('the page a menu item links to is in the Bin', async ({ world }) => {
  const { s, p, inst } = project(world)
  await seed.binPage(inst, s, p, pages.get(world)!.published!.id)
})

Then('the item linking to a binned page is flagged {string}', async ({ page }, flag: string) => {
  await expect(row(page, band(2).name)).toContainText(flag)
  await expect(table(page).locator('tbody tr')).toHaveCount(3)
})

When('I drag the last item to the top', async ({ page }) => {
  const rows = table(page).locator('tbody tr')
  await grip(rows.nth(2)).dragTo(grip(rows.nth(0)))
})

When('I move the first item down with the keyboard', async ({ page }) => {
  const menu = row(page, band(2).name).getByRole('button', { name: /Actions for/ })
  await menu.focus()
  await page.keyboard.press('Enter')
  await page.getByRole('menuitem', { name: 'Move down' }).focus()
  await page.keyboard.press('Enter')
})

Then('the items are in the order {string}', async ({ page }, order: string) => {
  const names = order.split(',').map((n) => band(Number(n.trim())).name)
  await expect.poll(() => labels(page)).toEqual(names)
})

When('I reopen Global settings on the navigation', async ({ page }) => {
  await page.reload()
  await tab(page, NAV).click()
})

/** The dialog, once it has the focus. It takes it a frame after it opens, and
 *  text typed before that is lost. */
export async function openDialog(page: Page, name: string): Promise<Locator> {
  const dialog = page.getByRole('dialog', { name })
  await expect(dialog.locator(':focus')).toHaveCount(1)
  return dialog
}

When('I add an item linking to a page', async ({ page, world }) => {
  const pg = pages.get(world)!.spare!
  await pressable(page, 'Add item').click()
  const dialog = await openDialog(page, 'Add item')
  await field(dialog, 'Label').fill(band(5).name)
  await dialog.getByRole('button', { name: 'Links to: Choose a link' }).click()
  await dialog.getByRole('combobox', { name: 'Search pages' }).fill(pg.title)
  await dialog.getByRole('listbox', { name: 'Search pages' }).getByRole('option').filter({ hasText: `/${pg.slug}` }).click()
  await dialog.getByRole('button', { name: 'Add', exact: true }).click()
})

When('I add an item linking to an address', async ({ page }) => {
  await pressable(page, 'Add item').click()
  const dialog = await openDialog(page, 'Add item')
  await field(dialog, 'Label').fill(album(3).title)
  await dialog.getByRole('button', { name: 'Links to: Choose a link' }).click()
  await dialog.getByRole('tab', { name: 'Web address' }).click()
  await dialog.getByRole('textbox', { name: 'Web address' }).fill('https://example.com/shop')
  await dialog.getByRole('button', { name: 'Add', exact: true }).click()
})

Then('the table has the new items', async ({ page, world }) => {
  await expect(row(page, band(5).name)).toContainText(`/${pages.get(world)!.spare!.slug}`)
  await expect(row(page, album(3).title)).toContainText('https://example.com/shop')
})

When('I choose {string} on the item {int}', async ({ page }, action: string, n: number) => {
  await row(page, band(n).name).getByRole('button', { name: /Actions for/ }).click()
  await page.getByRole('menuitem', { name: action, exact: true }).click()
})

When('I change its label', async ({ page }) => {
  const dialog = await openDialog(page, 'Edit item')
  await field(dialog, 'Label').fill(album(4).title)
  await dialog.getByRole('button', { name: 'Done' }).click()
})

Then('the item {int} is called by its new label', async ({ page }, _n: number) => {
  await expect(row(page, album(4).title)).toBeVisible()
})

Then('the item {int} is gone', async ({ page }, n: number) => {
  await expect(row(page, band(n).name)).toHaveCount(0)
})

// --- Adding and renaming navigations ------------------------------------------------------

When('I type the name of a new navigation', async ({ page }) => {
  const dialog = await openDialog(page, 'Add navigation')
  await dialog.getByLabel('Name').fill(NEW_NAV)
})

Then('the dialog {string} asks for {string} with the hint {string}', async ({ page }, title: string, label: string, hint: string) => {
  const dialog = page.getByRole('dialog', { name: title })
  await expect(dialog.getByLabel(label)).toBeVisible()
  await expect(dialog).toContainText(hint)
})

Then('the dialog {string} is closed', async ({ page }, title: string) => {
  await expect(page.getByRole('dialog', { name: title })).toHaveCount(0)
})

Then('a tab for the new navigation is open', async ({ page }) => {
  await expect(tab(page, NEW_NAV)).toHaveAttribute('aria-selected', 'true')
})

Then('there is no tab for the new navigation', async ({ page }) => {
  await expect(tab(page, NEW_NAV)).toHaveCount(0)
})

Then('the rename dialog holds the current name', async ({ page }) => {
  await expect(page.getByRole('dialog', { name: 'Rename navigation' }).getByLabel('Name')).toHaveValue(NAV)
})

/** What the site is answered when it asks for the navigation by name. */
async function askedFor(world: World): Promise<number> {
  const { s, p, inst } = project(world)
  world.deliveryKey ||= await seed.deliveryKey(inst, s, p, 'Site', 'published')
  return (await fetch(`${inst.api}/delivery/v1/singleton/${NAV}`, { headers: { authorization: `Bearer ${world.deliveryKey}` } })).status
}

Then('the site gets the navigation', async ({ world }) => {
  expect(await askedFor(world)).toBe(200)
})

Then('the site gets nothing for the navigation', async ({ world }) => {
  expect(await askedFor(world)).toBe(404)
})

Then('I am asked whether to remove the navigation, by its name', async ({ page }) => {
  await expect(page.getByRole('dialog', { name: `Remove the navigation ${NAV}?` })).toContainText(`A site that still asks for ${NAV} gets nothing.`)
})

Then('there is no tab for the navigation', async ({ page }) => {
  await expect(tab(page, 'General')).toHaveAttribute('aria-selected', 'true')
  await expect(tab(page, NAV)).toHaveCount(0)
})

When('I type a new name for the navigation', async ({ page }) => {
  const dialog = await openDialog(page, 'Rename navigation')
  await dialog.getByLabel('Name').fill(RENAMED_NAV)
})

Then('the navigation has its new name', async ({ page }) => {
  await expect(tab(page, RENAMED_NAV)).toHaveAttribute('aria-selected', 'true')
  await expect(panel(page).getByRole('heading', { name: RENAMED_NAV })).toBeVisible()
})

Then('the navigation still has its old name', async ({ page }) => {
  await expect(tab(page, NAV)).toBeVisible()
})
