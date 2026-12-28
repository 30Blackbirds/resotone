// Steps about folders of pages and the addresses that follow them. The site is
// played by a delivery key: what it is answered is what a visitor gets.
import { expect, type Page } from '@playwright/test'
import { band } from '../../test/fake'
import { seed } from '../support/seed'
import { Given, Then, When, type World } from '../support/fixtures'
import { escape } from './common'
import { inTree, NEW_TITLE, newPage, pageMenu, subject, tree, TYPE } from './content'
import { project } from './globals'

const FOLDER = band(3).name
const RENAMED = band(4).name

/** The address visitors had of a scenario's page when it moved. */
const addresses = new WeakMap<World, string>()
const inFolders = (page: Page, name: string) => tree(page).getByRole('button', { name: `${name} Folder`, exact: true })

async function address(world: World) {
  const { s, p, inst } = project(world)
  return (await seed.draft(inst, s, p, subject(world).id)).slug
}

/** What the site is answered at an address. */
async function visit(world: World, slug: string) {
  const { s, p, inst } = project(world)
  world.deliveryKey ||= await seed.deliveryKey(inst, s, p, 'Site', 'published')
  const res = await fetch(`${inst.api}/delivery/v1/${TYPE}/${slug}`, { headers: { authorization: `Bearer ${world.deliveryKey}` } })
  return { status: res.status, slug: res.ok ? ((await res.json()) as { slug: string }).slug : '' }
}

Given('the project has a folder', async ({ world }) => {
  const { s, p, inst } = project(world)
  await seed.pageFolder(inst, s, p, FOLDER)
})

Given('the project has a folder with a published page in it', async ({ world }) => {
  const { s, p, inst } = project(world)
  const { id } = await seed.pageFolder(inst, s, p, FOLDER)
  await seed.movePage(inst, s, p, subject(world).id, id)
  await seed.publishPage(inst, s, p, subject(world).id)
  addresses.set(world, await address(world))
})

When('I make a folder in the page tree', async ({ page }) => {
  await tree(page).getByRole('button', { name: 'New folder', exact: true }).click()
  await page.getByRole('dialog', { name: 'New folder' }).getByRole('textbox', { name: /^Folder name/ }).fill(FOLDER)
})

When('I select the folder in the page tree', async ({ page }) => {
  await inFolders(page, FOLDER).click()
})

Then('the page tree shows the folder, open and empty', async ({ page }) => {
  await expect(inFolders(page, FOLDER)).toHaveAttribute('aria-expanded', 'true')
  await expect(tree(page).getByText('No pages in this folder')).toBeVisible()
})

Then('the dialog has the folder chosen', async ({ page }) => {
  await expect(newPage(page).getByRole('combobox', { name: /^Folder/ }).locator('option:checked')).toHaveText(FOLDER)
})

/** The page is a row in the list of the folder, which can be closed over it. */
async function expectInside(page: Page, title: string) {
  // The folder opens when the tree has read the move: until then the page is a
  // row at its old place.
  await expect(inFolders(page, FOLDER)).toHaveAttribute('aria-expanded', 'true')
  await expect(inTree(page, title)).toBeVisible()
  await inFolders(page, FOLDER).click()
  await expect(inTree(page, title)).toHaveCount(0)
  await inFolders(page, FOLDER).click()
  await expect(inTree(page, title)).toBeVisible()
}

Then('the new page is in the folder', async ({ page }) => {
  await expectInside(page, NEW_TITLE)
})

Then('the page is in the folder', async ({ page, world }) => {
  await expectInside(page, subject(world).title)
})

When('I move the page to the folder', async ({ page, world }) => {
  addresses.set(world, await address(world))
  await pageMenu(tree(page), subject(world).title).click()
  await page.getByRole('menuitem', { name: 'Move to folder', exact: true }).click()
  await page.getByRole('dialog').getByRole('combobox', { name: /^Folder/ }).selectOption({ label: FOLDER })
})

When('I choose the folder in Info', async ({ page, world }) => {
  addresses.set(world, await address(world))
  await page.getByRole('main').getByRole('combobox', { name: /^Folder/ }).selectOption({ label: FOLDER })
})

When("I choose {string} in the folder's menu", async ({ page }, item: string) => {
  await tree(page).getByRole('button', { name: `Actions for the folder ${FOLDER}`, exact: true }).click()
  await page.getByRole('menuitem', { name: item, exact: true }).click()
})

When('I give the folder another name', async ({ page }) => {
  await page.getByRole('dialog', { name: 'Rename the folder' }).getByRole('textbox', { name: /^Folder name/ }).fill(RENAMED)
})

Then('the page tree shows the folder with its new name', async ({ page }) => {
  await expect(inFolders(page, RENAMED)).toBeVisible()
  await expect(inFolders(page, FOLDER)).toHaveCount(0)
})

Then('the folder is not in the page tree', async ({ page }) => {
  await expect(inFolders(page, FOLDER)).toHaveCount(0)
})

Then('visitors still find the page at its old address', async ({ world }) => {
  const old = addresses.get(world)!
  expect(await address(world), 'the address of the draft').not.toBe(old)
  expect(await visit(world, old)).toEqual({ status: 200, slug: old })
})

Then('its old address leads visitors to the new one', async ({ world }) => {
  const old = addresses.get(world)!
  const now = await address(world)
  expect(now).toMatch(new RegExp(`^[a-z0-9-]+/${escape(old.split('/').pop()!)}$`))
  await expect.poll(() => visit(world, old)).toEqual({ status: 200, slug: now })
  expect(await visit(world, now)).toEqual({ status: 200, slug: now })
})
