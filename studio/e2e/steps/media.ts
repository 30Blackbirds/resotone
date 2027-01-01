// Steps about the media library: a file in the bin (arranged through the
// API), opening it in the bin, and deleting it permanently.
import { expect, type Page } from '@playwright/test'
import { band } from '../../test/fake'
import { png } from '../../test/png'
import { seed, slug } from '../support/seed'
import { Given, Then, When, type World } from '../support/fixtures'
import { pressable } from './common'

/** Puts a file named after a rockfaker band in the bin of a part's project. */
async function fileInBin(world: World, role: string) {
  const { project } = world.workspace(role)
  const name = `${slug(band(2).name, world.tag)}.png`
  const asset = await seed.fileInBin(world.installation, world.session(role), project, name, png(64, 48, [40, 90, 160]))
  world.binned.set(role, asset)
}

Given('my project has a file in the bin', async ({ world }) => {
  await fileInBin(world, 'I')
})

Given('the project of {string} has a file in the bin', async ({ world }, role: string) => {
  await fileInBin(world, role)
})

/** The file a scenario put in the bin. */
function binned(world: World) {
  const [asset] = world.binned.values()
  if (!asset) throw new Error('no file was put in the bin in this scenario')
  return asset
}

/** Opens a part's project, its media, the bin, and the file there. */
async function openInBin(page: Page, world: World, role: string) {
  const { project } = world.workspace(role)
  await page.getByRole('main').getByText(project.name, { exact: true }).click()
  await expect(page).toHaveURL(/\/content/)
  await page.goto('/assets')
  // The box itself is drawn over a hidden input: a person clicks its label.
  await page.getByText('Bin', { exact: true }).click()
  await expect(page.getByRole('checkbox', { name: 'Bin', exact: true })).toBeChecked()
  await page.getByRole('option', { name: new RegExp(binned(world).filename) }).click()
  await expect(page.getByRole('complementary', { name: 'File details' })).toBeVisible()
}

When('I open the file in the bin of my project\'s media', async ({ page, world }) => {
  await openInBin(page, world, 'I')
})

When('I open the file in the bin of the media of {string}\'s project', async ({ page, world }, role: string) => {
  await openInBin(page, world, role)
})

const dialog = (page: Page) => page.getByRole('dialog').or(page.getByRole('alertdialog'))

Then('I am asked to confirm, and told it cannot be undone', async ({ page, world }) => {
  await expect(dialog(page)).toBeVisible()
  await expect(dialog(page)).toContainText(`Delete ${binned(world).filename} permanently?`)
  await expect(dialog(page)).toContainText('This cannot be undone.')
})

When('I confirm {string}', async ({ page }, name: string) => {
  await dialog(page).getByRole('button', { name, exact: true }).click()
})

/** What the clicks of a scenario on an answer asked the API to change. */
const sent = new WeakMap<World, string[]>()

/** Clicks an answer, and gives the click that comes after it on the same spot. */
async function clickAnswer(page: Page, world: World, name: string) {
  const changes: string[] = []
  sent.set(world, changes)
  page.on('request', (r) => {
    if (/\/api\/v1\/(documents|assets)\//.test(r.url()) && r.method() !== 'GET') changes.push(`${r.method()} ${new URL(r.url()).pathname}`)
  })
  const box = (await dialog(page).getByRole('button', { name, exact: true }).boundingBox())!
  await page.mouse.click(box.x + box.width / 2, box.y + box.height / 2)
  return async () => {
    await page.mouse.down({ clickCount: 2 })
    await page.mouse.up({ clickCount: 2 })
  }
}

/** `expect` looks too seldom to click right after the dialog closed. */
const closed = (page: Page, timeout?: number) => page.waitForFunction(() => !document.querySelector('[role="dialog"], [role="alertdialog"]'), undefined, { timeout })

When('I double-click {string} in the confirmation', async ({ page, world }, name: string) => {
  const again = await clickAnswer(page, world, name)
  // The second click comes as soon as the dialog no longer takes it, and in time
  // to be a double-click.
  await closed(page, 400).catch(() => {})
  await again()
})

Given('the API takes {int} ms to delete a page', async ({ page }, ms: number) => {
  await page.route(/\/api\/v1\/documents\//, async (route) => {
    if (route.request().method() === 'DELETE') await new Promise((done) => setTimeout(done, ms))
    await route.continue()
  })
})

When('I click {string} in the confirmation, and the same spot again once it closes', async ({ page, world }, name: string) => {
  const again = await clickAnswer(page, world, name)
  await closed(page, 10_000)
  await again()
})

Then('the answer was sent once', async ({ world }) => {
  expect(sent.get(world)).toHaveLength(1)
})

When('I cancel the confirmation', async ({ page }) => {
  await dialog(page).getByRole('button', { name: 'Cancel', exact: true }).click()
  await expect(dialog(page)).toHaveCount(0)
})

Then('the file is no longer in the bin', async ({ page, world }) => {
  await expect(page.getByRole('option', { name: new RegExp(binned(world).filename) })).toHaveCount(0)
  await expect(page.getByRole('complementary', { name: 'File details' })).toHaveCount(0)
})

Then('the file is still in the bin', async ({ page, world }) => {
  await expect(page.getByRole('option', { name: new RegExp(binned(world).filename) })).toBeVisible()
  await expect(pressable(page, 'Delete permanently')).toBeVisible()
})

Then('the file is gone from my project', async ({ world }) => {
  const { project } = world.workspace('I')
  expect(await seed.assetStatus(world.installation, world.session('I'), project, binned(world).id)).toBe(404)
})
