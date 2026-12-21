// Steps about what a signed-in person sees around them: organisations and
// projects, the menu bar, the command palette, logging out.
import { expect, type Page } from '@playwright/test'
import { ROLES } from '../support/people'
import { seed } from '../support/seed'
import { Given, Then, When, type World } from '../support/fixtures'
import { escape } from './common'

/** Gives a part an account (if it has none yet) and n organisations with a
 *  project each. */
async function ownWorkspaces(world: World, role: string, n: number) {
  let s = world.sessions.get(role)
  if (!s) {
    s = await seed.account(world.installation, world.cast.get(role))
    world.sessions.set(role, s)
  }
  const list = world.workspaces.get(role) ?? []
  for (let i = 0; i < n; i++) {
    // The fixture holds three organisations: each part starts at its own one,
    // and the tag carries the part, so two parts never ask for the same slug.
    const at = (ROLES[role] ?? 0) + list.length
    const tag = `${world.tag}${ROLES[role]}${list.length}`
    const org = await seed.organisation(world.installation, s, at % 3, tag)
    const project = await seed.project(world.installation, s, org, at, tag)
    list.push({ org, project })
  }
  world.workspaces.set(role, list)
}

Given('I have an organisation with a project', async ({ world }) => {
  await ownWorkspaces(world, 'I', 1)
})

Given('{string} has an organisation with a project', async ({ world }, role: string) => {
  await ownWorkspaces(world, role, 1)
})

Given('{string} has two organisations with a project each', async ({ world }, role: string) => {
  await ownWorkspaces(world, role, 2)
})

/** The projects overview of an organisation: its name, its projects. */
async function expectOverview(page: Page, orgName: string, projectName: string) {
  await expect(page).toHaveURL(/\/$/)
  await expect(page.getByRole('heading', { name: 'Projects', exact: true, level: 1 })).toBeVisible()
  await expect(page.getByRole('banner').getByText(orgName)).toBeVisible()
  await expect(page.getByRole('main').getByText(projectName)).toBeVisible()
}

Then('I see the projects overview of my organisation', async ({ page, world }) => {
  const { org, project } = world.workspace('I')
  await expectOverview(page, org.name, project.name)
})

Then('I see the projects overview of the organisation of {string}', async ({ page, world }, role: string) => {
  const { org, project } = world.workspace(role)
  await expectOverview(page, org.name, project.name)
})

Then('I see the projects overview of the other organisation', async ({ page, world }) => {
  const other = world.switchedTo
  if (!other) throw new Error('no switch of organisation happened before this step')
  await expectOverview(page, other.org.name, other.project.name)
})

Then('I do not see the organisation of {string}', async ({ page, world }, role: string) => {
  await expect(page.getByRole('main')).toBeVisible()
  await expect(page.getByText(world.workspace(role).org.name)).toHaveCount(0)
})

Then('I see the project open in the editor', async ({ page, world }) => {
  const { project } = world.workspace('the inviter')
  await expect(page).toHaveURL(/\/content/)
  await expect(page.getByRole('banner').getByText(project.name)).toBeVisible()
})

Then('I do not see my projects', async ({ page, world }) => {
  await expect(page.getByText(world.workspace('I').project.name)).toHaveCount(0)
})

When('I switch to the other organisation in the menu bar', async ({ page, world }) => {
  const [first, second] = world.workspaces.get('the inviter') ?? []
  if (!first || !second) throw new Error('"the inviter" needs two organisations')
  // The menu button carries the organisation Studio has open; the other one
  // is the one to switch to.
  const button = page.getByRole('banner').getByRole('button', { name: new RegExp(`${escape(first.org.name)}|${escape(second.org.name)}`) })
  const current = (await button.getAttribute('aria-label')) ?? (await button.innerText())
  const other = current.includes(first.org.name) ? second : first
  await button.click()
  await page.getByRole('menuitemcheckbox', { name: new RegExp(escape(other.org.name)) }).click()
  world.switchedTo = other
})

// --- The user menu ---

/** The user menu's button: it carries the signed-in person's name. */
const userMenu = (page: Page, world: World) =>
  page.getByRole('banner').getByRole('button', { name: new RegExp(world.cast.get(world.inBrowser ?? 'I').name) })

When('I open the user menu', async ({ page, world }) => {
  await userMenu(page, world).click()
})

When('I close the menu', async ({ page }) => {
  await page.keyboard.press('Escape')
  await expect(page.getByRole('menu')).toHaveCount(0)
})

Then('the menu has {string}', async ({ page }, item: string) => {
  await expect(page.getByRole('menu').getByRole('menuitem', { name: item, exact: true })).toBeVisible()
})

Then('the menu is headed with my name', async ({ page, world }) => {
  await expect(page.getByRole('menu', { name: world.cast.get('I').name })).toBeVisible()
})

When('I log out', async ({ page, world }) => {
  await userMenu(page, world).click()
  await page.getByRole('menuitem', { name: 'Log out', exact: true }).click()
  await expect(page).toHaveURL(/\/login/)
  world.inBrowser = undefined
})

When('I go back in the browser', async ({ page }) => {
  await page.goBack()
})

Then('my old session no longer works', async ({ browser, baseURL, world }) => {
  // The cookies from while signed in, replayed in a fresh browser.
  const replay = await browser.newContext({ baseURL, storageState: { cookies: world.signedInCookies, origins: [] } })
  const other = await replay.newPage()
  await other.goto('/')
  await expect(other).toHaveURL(/\/login/)
  await replay.close()
})

// --- The command palette ---

When('I open the command palette', async ({ page }) => {
  await page.getByRole('banner').getByRole('button', { name: /Search/ }).click()
  await expect(page.getByRole('combobox', { name: 'Search pages, projects and actions' })).toBeVisible()
})

Then('the palette lists {string} under {string}', async ({ page }, item: string, group: string) => {
  const option = page.getByRole('option', { name: item, exact: true })
  await expect(option).toBeVisible()
  // The group heading is the nearest one above the option.
  await expect(option.locator('xpath=preceding-sibling::*[@role="presentation"][1]')).toHaveText(group)
})
