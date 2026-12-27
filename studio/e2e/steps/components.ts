// Steps about Components: a field of a saved component is changed on the
// screen, and what the site is served is read back. The files are the images of
// upload.ts, the page is named after a rockfaker venue (seed 42).
import { expect, type Page } from '@playwright/test'
import { venue } from '../../test/fake'
import { seed, slug } from '../support/seed'
import { Given, Then, When, type World } from '../support/fixtures'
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
