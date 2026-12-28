// Steps about the review of a page: sending it, answering, and Publish while an
// approval is missing (US-R164 to US-R167).
import { expect, type Page } from '@playwright/test'
import { text } from '../../test/fake'
import { Given, Then, When, type World } from '../support/fixtures'
import { seed } from '../support/seed'
import { signInInBrowser } from './accounts'
import { escape } from './common'
import { inContent, inTree, subject } from './content'
import { project } from './globals'

const MESSAGE = text(3)
const CHANGE = text(4)

const button = (page: Page, name: string) => page.getByRole('main').getByRole('button', { name, exact: true })
const note = (page: Page) => page.getByRole('region', { name: 'Review', exact: true })
const heading = (page: Page, world: World) => page.getByRole('heading', { name: subject(world).title, level: 1 })

async function openProject(page: Page, world: World, who: string) {
  await page.context().clearCookies()
  await signInInBrowser(page, world, who)
  await page.goto('/')
  await page.getByRole('main').getByRole('link', { name: new RegExp(escape(project(world).p.name)) }).click()
  await expect(page.getByRole('banner').getByText(project(world).p.name)).toBeVisible()
}

Given('{string} has the role {string} in my project', async ({ world }, who: string, role: string) => {
  const { org, project: p } = world.workspace('I')
  world.sessions.set(who, await seed.member(world.installation, world.session('I'), org, p, world.cast.get(who), role))
})

Given('pages of the project must be approved before they are published', async ({ world }) => {
  const { s, p, inst } = project(world)
  await seed.requireApproval(inst, s, p, true)
})

async function openPage(page: Page, world: World, who: string) {
  await openProject(page, world, who)
  await inContent(page, subject(world).title).click()
  await expect(heading(page, world)).toBeVisible()
}

When('{string} opens the page', async ({ page, world }, who: string) => {
  await openPage(page, world, who)
})

When('{string} opens the page, which is among those that wait for review', async ({ page, world }, who: string) => {
  await openPage(page, world, who)
  await expect(page.getByRole('combobox', { name: 'Review', exact: true })).toHaveValue('waiting')
  await expect(inTree(page, subject(world).title)).toContainText('In review')
})

When('I send the page for review with a message', async ({ page }) => {
  await button(page, 'Send for review').click()
  const dialog = page.getByRole('dialog', { name: 'Send for review' })
  await dialog.getByLabel(/^Message/).fill(MESSAGE)
  await dialog.getByRole('button', { name: 'Send for review', exact: true }).click()
  await expect(dialog).toHaveCount(0)
})

When('I send the page back and say what should change', async ({ page }) => {
  await button(page, 'Send back').click()
  const dialog = page.getByRole('dialog', { name: 'Send the page back' })
  await dialog.getByLabel('What should change?').fill(CHANGE)
  await dialog.getByRole('button', { name: 'Send back', exact: true }).click()
  await expect(dialog).toHaveCount(0)
})

Then('the page is {string}', async ({ page }, state: string) => {
  await expect(page.getByRole('main').locator('header').getByText(state, { exact: true })).toBeVisible()
})

Then('I see the message of the one who sent it', async ({ page, world }) => {
  await expect(note(page)).toContainText(`${world.cast.get('the editor').name} sent this page for review`)
  await expect(note(page)).toContainText(MESSAGE)
})

Then('I see what should change, on the page and as a comment', async ({ page, world }) => {
  await expect(note(page)).toContainText(`${world.cast.get('the reviewer').name} sent this page back`)
  await expect(note(page)).toContainText(CHANGE)
  await page.getByRole('tab', { name: 'Comments', exact: true }).click()
  await expect(page.getByRole('tabpanel', { name: 'Comments', exact: true }).getByRole('article').filter({ hasText: CHANGE })).toBeVisible()
  await page.getByRole('tab', { name: 'Edit', exact: true }).click()
})

Then('I see that {string} approved it', async ({ page, world }, who: string) => {
  await expect(note(page)).toContainText(`Approved by ${world.cast.get(who).name}`)
})

Then('the page cannot be published', async ({ page }) => {
  await expect(button(page, 'Publish')).toBeDisabled()
})

Then('the page cannot be published, and says why', async ({ page }) => {
  await expect(note(page)).toContainText('This page is not approved')
  await expect(button(page, 'Publish')).toBeDisabled()
})
