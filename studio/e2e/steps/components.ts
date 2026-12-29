// Steps about Components: a field of a saved component is changed on the
// screen, and what the site is served is read back. The files are the images of
// upload.ts, the pages are named after a rockfaker venue and album (seed 42).
import { expect, type Page } from '@playwright/test'
import { venue } from '../../test/fake'
import { seed, slug } from '../support/seed'
import { Given, Then, When, type World } from '../support/fixtures'
import { delivered, makePage, subjects } from './content'
import { project } from './globals'
import { first, second } from './upload'

interface Gig {
  id: string
  images: string[]
}
const gigs = new WeakMap<World, Gig>()
const TITLE = venue(1).name

Given('the project has two images and a published page with the first as its poster', async ({ world }) => {
  const { s, p, inst } = project(world)
  const images: string[] = []
  for (const file of [first(world), second(world)]) images.push((await seed.file(inst, s, p, file.name, new Uint8Array(file.buffer))).id)
  await seed.component(inst, s, p, 'gig', 'content_type', [{ name: 'poster', type: 'asset', label: 'Poster', assetKinds: ['images'] }])
  const { id } = await seed.page(inst, s, p, 'gig', TITLE, slug(TITLE, world.tag), true, { poster: images[0] })
  gigs.set(world, { id, images })
})

const dialog = (page: Page) => page.getByRole('dialog').or(page.getByRole('alertdialog')).last()

async function switchPoster(page: Page) {
  await page.goto('/content?overlay=components&tab=gig')
  await page.getByRole('tab', { name: 'Rules' }).click()
  await page.getByText('Several files', { exact: true }).click()
  await page.getByRole('button', { name: 'Save', exact: true }).click()
}
When('I switch the poster to several files and save', async ({ page }) => switchPoster(page))
When('I switch the poster to one file and save', async ({ page }) => switchPoster(page))

When('both images are in the published poster', async ({ world }) => {
  const { s, p, inst } = project(world)
  const { id, images } = gigs.get(world)!
  await seed.saveDraft(inst, s, p, id, { body: { poster: images } })
  await seed.publishPage(inst, s, p, id)
})

Then('the dialog says which image is taken out of the page', async ({ page, world }) => {
  for (const text of [TITLE, `Keeps ${first(world).name}`, `Takes out ${second(world).name}`, 'The site gets one file instead of a list']) {
    await expect(dialog(page)).toContainText(text)
  }
})

When('I save and confirm it', async ({ page }) => {
  await page.getByRole('button', { name: 'Save', exact: true }).click()
  await dialog(page).getByRole('button', { name: 'Take them out and save' }).click()
})

/** The poster as the site is served it, by the ids of its files. */
async function expectServed(world: World, want: (images: string[]) => unknown) {
  const { s, p, inst } = project(world)
  const { id, images } = gigs.get(world)!
  const ids = (v: unknown): unknown => (Array.isArray(v) ? v.map(ids) : (v as { id?: string } | null)?.id)
  await expect.poll(async () => ids((await seed.served(inst, s, p, id)).data.poster)).toEqual(want(images))
}
Then('the published page has a list with the first image', async ({ world }) => expectServed(world, ([a]) => [a]))
Then('the published page still has both images', async ({ world }) => expectServed(world, (both) => both))
Then('the published page has the first image alone', async ({ world }) => expectServed(world, ([a]) => a))

Then('both images are still in Media', async ({ world }) => {
  const { s, p, inst } = project(world)
  for (const id of gigs.get(world)!.images) expect(await seed.assetStatus(inst, s, p, id)).toBe(200)
})

// --- Typed choices (US-R231) ----------------------------------------------------------

const RECORD = 'record'

Given('the project has a published record on tape', async ({ world }) => {
  const { s, p, inst } = project(world)
  await seed.component(inst, s, p, RECORD, 'content_type', [
    { name: 'format', type: 'enum', label: 'Format', options: ['lp', 'tape'], optionNames: { lp: { en: 'Vinyl LP' }, tape: { en: 'Cassette tape' } } },
  ])
  subjects.set(world, await makePage(world, RECORD, 0, true, { format: 'tape' }))
})

async function openChoices(page: Page) {
  await page.goto(`/content?overlay=components&tab=${RECORD}`)
  await page.getByRole('tab', { name: 'Rules' }).click()
}
const saveComponent = (page: Page) => page.getByRole('button', { name: 'Save', exact: true }).click()

When('I add the choice {string} called {string} and save', async ({ page }, value: string, name: string) => {
  await openChoices(page)
  await page.getByRole('button', { name: 'Add choice' }).click()
  await page.getByRole('textbox', { name: 'Value' }).last().fill(value)
  await page.getByRole('textbox', { name: /^Name \(/ }).last().fill(name)
  await saveComponent(page)
  await expect(page.getByText('Saved', { exact: true }).first()).toBeVisible()
})

When('I remove the choice {string} and save', async ({ page }, value: string) => {
  await openChoices(page)
  await page.getByRole('button', { name: `Remove ${value}`, exact: true }).click()
  await saveComponent(page)
})

When('I leave Components', async ({ page }) => {
  await page.goto('/content')
})

/** The choices as they are saved. */
async function options(world: World): Promise<string[]> {
  const { s, p, inst } = project(world)
  return (await seed.fields(inst, s, p, RECORD)).find((f) => f.name === 'format')?.options ?? []
}
Then('the format can still be {string}', async ({ world }, value: string) => {
  expect(await options(world)).toContain(value)
})
Then('the format can no longer be {string}', async ({ world }, value: string) => {
  await expect.poll(() => options(world)).not.toContain(value)
})

const format = (page: Page) => page.getByRole('main').getByRole('combobox', { name: /^Format/ })
Then('the format offers {string}', async ({ page }, name: string) => {
  await expect(format(page).getByRole('option', { name, exact: true })).toBeAttached()
})
Then('the format says that {string} is no longer a choice', async ({ page }, value: string) => {
  await expect(format(page).locator('option:checked')).toHaveText(`${value} (no longer a choice)`)
  await expect(format(page)).toHaveAttribute('aria-invalid', 'true')
  await expect(page.getByText('Pick another choice. The page cannot be published until then.')).toBeVisible()
})
Then('the site still gets {string}', async ({ world }, value: string) => {
  expect((await delivered(world, RECORD))?.format).toBe(value)
})
