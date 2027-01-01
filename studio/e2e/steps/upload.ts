// Steps about uploading files to Media and working with them there. The files
// are small real images named after rockfaker bands (seed 42).
import { expect, type FileChooser, type Page } from '@playwright/test'
import { band, person, text, venue } from '../../test/fake'
import { seed, slug } from '../support/seed'
import { Given, Then, When, type World } from '../support/fixtures'
import { escape } from './common'
import { delivered, subjects } from './content'
import { project } from './globals'
import { png } from '../../test/png'

const FOLDER = venue(0).name
const DESCRIPTION = text(0)

/** The files a scenario talks about: a name, and bytes of that kind. */
interface Sample {
  name: string
  mimeType: string
  buffer: Buffer
}
const image = (world: World, index: number): Sample => ({
  name: `${slug(band(index).name, world.tag)}.png`,
  mimeType: 'image/png',
  buffer: Buffer.from(png(64, 48, [40, 90 + index * 40, 160])),
})
export const first = (world: World) => image(world, 0)
export const second = (world: World) => image(world, 1)
/** One byte over the largest file of a new project, 50 MiB. */
const tooLarge = (world: World): Sample => ({ name: `${slug(band(2).name, world.tag)}.png`, mimeType: 'image/png', buffer: Buffer.alloc(50 * 1024 * 1024 + 1) })
const wrongType = (world: World): Sample => ({ name: `${slug(band(3).name, world.tag)}.exe`, mimeType: 'application/x-msdownload', buffer: Buffer.from('MZ') })

// --- Media, its files and folders --------------------------------------------------

const media = (page: Page) => page.getByRole('dialog', { name: 'Media' })
const inLibrary = (page: Page, file: Sample) => media(page).getByRole('option', { name: new RegExp(escape(file.name)) })
const details = (page: Page) => page.getByRole('complementary', { name: 'File details' })
const folder = (page: Page) => media(page).getByRole('list', { name: 'Folders' }).getByRole('button', { name: new RegExp(`^${escape(FOLDER)}`) })
/** The rows under Upload: a name with its progress, "Uploaded" or an error. */
const row = (page: Page, file: Sample) => media(page).getByRole('listitem').filter({ hasText: file.name })

When('I open Media', async ({ page }) => {
  await page.getByRole('banner').getByRole('button', { name: 'Media', exact: true }).click()
  await expect(media(page)).toBeVisible()
})

Then('Media is open', async ({ page }) => {
  await expect(media(page)).toBeVisible()
})

Given('the project has an image', async ({ world }) => {
  const { s, p, inst } = project(world)
  const file = first(world)
  await seed.file(inst, s, p, file.name, new Uint8Array(file.buffer))
})

Given('the project has a page that uses the image', async ({ world }) => {
  const { s, p, inst } = project(world)
  const file = first(world)
  const asset = await seed.usableFile(inst, s, p, file.name, new Uint8Array(file.buffer))
  await seed.component(inst, s, p, 'gig', 'content_type', [{ name: 'poster', type: 'asset', label: 'Poster' }])
  await seed.page(inst, s, p, 'gig', venue(1).name, slug(venue(1).name, world.tag), false, { poster: asset.id })
})

Given('the project has a folder in Media', async ({ world }) => {
  const { s, p, inst } = project(world)
  await seed.folder(inst, s, p, FOLDER)
})

When('I open the folder', async ({ page }) => {
  await folder(page).click()
  await expect(folder(page)).toHaveAttribute('aria-current', 'true')
})

When('I open All media', async ({ page }) => {
  await media(page).getByRole('button', { name: /^All media/ }).click()
})

Then('the folder has {int} file(s)', async ({ page }, n: number) => {
  await expect(folder(page)).toContainText(`${n} files`)
})

/** The open folder's own list, not the count beside its name. */
Then('the folder is empty', async ({ page, world }) => {
  await expect(media(page).getByText('No files yet. Upload the first one.')).toBeVisible()
  await expect(inLibrary(page, first(world))).toHaveCount(0)
})

When('I open the image', async ({ page, world }) => {
  await inLibrary(page, first(world)).click()
  await expect(details(page)).toBeVisible()
})

When('I search Media for the image', async ({ page, world }) => {
  await media(page).getByRole('searchbox', { name: 'Search media' }).fill(first(world).name)
})

Then('the image is in Media', async ({ page, world }) => {
  await expect(inLibrary(page, first(world))).toBeVisible()
})

Then('the image is not in Media', async ({ page, world }) => {
  await expect(details(page)).toHaveCount(0)
  await expect(media(page).getByText('No files yet. Upload the first one.')).toBeVisible()
  await expect(inLibrary(page, first(world))).toHaveCount(0)
})

// --- Uploading -----------------------------------------------------------------------

/** Drops files on the open library, as a drag from the desktop does. */
async function drop(page: Page, files: Sample[]) {
  const data = await page.evaluateHandle(
    (list) => {
      const transfer = new DataTransfer()
      for (const f of list) {
        const bytes = f.size === undefined ? Uint8Array.from(atob(f.base64!), (c) => c.charCodeAt(0)) : new Uint8Array(f.size)
        transfer.items.add(new File([bytes], f.name, { type: f.mimeType }))
      }
      return transfer
    },
    // A large file is all zeros: its size says enough.
    files.map((f) => ({ name: f.name, mimeType: f.mimeType, ...(f.buffer.length > 1e6 ? { size: f.buffer.length } : { base64: f.buffer.toString('base64') }) })),
  )
  const target = media(page).getByRole('listbox', { name: 'Files' })
  for (const type of ['dragenter', 'dragover', 'drop']) await target.dispatchEvent(type, { dataTransfer: data })
}

When('I drop two images on Media', async ({ page, world }) => {
  await drop(page, [first(world), second(world)])
})

When('I drop an image on Media', async ({ page, world }) => {
  await drop(page, [first(world)])
})

When('I drop a file that is too large, a program and an image on Media', async ({ page, world }) => {
  await drop(page, [tooLarge(world), wrongType(world), first(world)])
})

const choosers = new WeakMap<World, FileChooser>()

/** Runs what should open the browser's file picker, and keeps the picker. */
async function opensPicker(page: Page, world: World, act: () => Promise<void>) {
  const opened = page.waitForEvent('filechooser')
  await act()
  choosers.set(world, await opened)
}

When('I press Upload and the file picker opens', async ({ page, world }) => {
  await opensPicker(page, world, () => media(page).getByRole('button', { name: 'Upload', exact: true }).click())
})

When('I choose Upload media from {string} and the file picker opens', async ({ page, world }, from: string) => {
  await opensPicker(page, world, async () => {
    if (from === 'the New menu') {
      await page.getByRole('banner').getByRole('button', { name: 'New', exact: true }).click()
      await page.getByRole('menuitem', { name: 'Upload media', exact: true }).click()
    } else if (from === 'the command palette') {
      await page.getByRole('banner').getByRole('button', { name: /Search/ }).click()
      await page.getByRole('combobox', { name: 'Search pages, projects and actions' }).fill('Upload media')
      await page.getByRole('option', { name: 'Upload media', exact: true }).click()
    } else throw new Error(`no entry called "${from}"`)
  })
})

When('I pick an image', async ({ world }) => {
  await choosers.get(world)!.setFiles([first(world)])
})

When('I pick two images', async ({ world }) => {
  await choosers.get(world)!.setFiles([first(world), second(world)])
})

Then('the image is uploaded', async ({ page, world }) => {
  await expect(row(page, first(world))).toContainText('Uploaded')
  await expect(inLibrary(page, first(world))).toBeVisible()
})

Then('both images are uploaded', async ({ page, world }) => {
  for (const file of [first(world), second(world)]) {
    await expect(row(page, file)).toContainText('Uploaded')
    await expect(inLibrary(page, file)).toBeVisible()
  }
})

const UPLOADS = '**/api/v1/assets*'
const held = new WeakMap<World, () => void>()

Given('uploads take a while', async ({ page, world }) => {
  const go = new Promise<void>((resolve) => held.set(world, resolve))
  await page.route(UPLOADS, async (route) => {
    if (route.request().method() === 'POST') await go
    await route.fallback()
  })
})

When('the uploads are let through', async ({ world }) => {
  held.get(world)!()
})

Then('each image shows its own progress', async ({ page, world }) => {
  for (const file of [first(world), second(world)]) {
    await expect(media(page).getByRole('progressbar', { name: `Uploading ${file.name}` })).toBeVisible()
  }
})

Given('the first upload fails', async ({ page, world }) => {
  const { name } = first(world)
  let failed = false
  await page.route(UPLOADS, (route) => {
    const body = route.request().postDataBuffer()?.toString('latin1') ?? ''
    if (failed || route.request().method() !== 'POST' || !body.includes(name)) return route.fallback()
    failed = true
    return route.fulfill({ status: 500, json: { error: 'internal error' } })
  })
})

Then('the first image is not uploaded and the second is', async ({ page, world }) => {
  await expect(row(page, second(world))).toContainText('Uploaded')
  // Its details open once it is in the library, and move what is beside them.
  await expect(details(page)).toBeVisible()
  await expect(row(page, first(world)).getByRole('button', { name: /Try again/ })).toBeVisible()
  await expect(row(page, first(world))).not.toContainText('Uploaded')
})

When('I try the first image again', async ({ page, world }) => {
  await row(page, first(world)).getByRole('button', { name: /Try again/ }).click()
})

Then('the large file is refused as {string}', async ({ page, world }, words: string) => {
  await expect(row(page, tooLarge(world))).toContainText(words)
})

Then('the program is refused as {string}', async ({ page, world }, words: string) => {
  await expect(row(page, wrongType(world))).toContainText(words)
})

// --- A file's details ------------------------------------------------------------------

const alt = (page: Page) => details(page).getByRole('textbox', { name: /^Alt text/ })

/** A text is saved when the person leaves its field; there is no Save. */
async function leaveField(page: Page) {
  await page.keyboard.press('Tab')
  await expect(details(page).getByText('Saved', { exact: true })).toBeVisible()
}

/** The image Studio is asking about, by the heading of its details. */
const askedAbout = async (page: Page, world: World): Promise<Sample> => {
  await expect(details(page).getByText('This image has no alt text yet.')).toBeVisible()
  const name = await details(page).getByRole('heading', { level: 2 }).innerText()
  return [first(world), second(world)].find((f) => f.name === name)!
}
const asked = new WeakMap<World, Sample>()

Then('I am asked for the alt text of an image', async ({ page, world }) => {
  asked.set(world, await askedAbout(page, world))
})

Then('I am asked for the alt text of the other image', async ({ page, world }) => {
  const other = asked.get(world)!.name === first(world).name ? second(world) : first(world)
  await expect(details(page).getByRole('heading', { name: other.name })).toBeVisible()
  await expect(details(page).getByText('This image has no alt text yet.')).toBeVisible()
})

When('I describe the image', async ({ page }) => {
  await alt(page).fill(DESCRIPTION)
  await leaveField(page)
})

When('I go on to the next image', async ({ page }) => {
  await media(page).getByRole('button', { name: 'Next image' }).click()
})

When('I skip the alt text', async ({ page }) => {
  await details(page).getByRole('button', { name: 'Close details' }).click()
  await expect(details(page)).toHaveCount(0)
})

Then('the image is in Media, flagged {string}', async ({ page, world }, flag: string) => {
  await expect(inLibrary(page, first(world))).toContainText(flag)
})

When('I change the copyright of the image', async ({ page }) => {
  await details(page).getByRole('textbox', { name: /^Copyright/ }).fill(person(0).name)
  await leaveField(page)
})

When('I add a folder', async ({ page }) => {
  await media(page).getByRole('button', { name: 'New folder' }).click()
  await media(page).getByRole('textbox', { name: 'Folder name' }).fill(FOLDER)
  await page.keyboard.press('Enter')
  await expect(folder(page)).toBeVisible()
})

When('I replace the image', async ({ page, world }) => {
  await opensPicker(page, world, () => details(page).getByRole('button', { name: 'Replace file' }).click())
  const answered = page.waitForResponse((r) => r.request().method() === 'PUT' && r.url().endsWith('/content'))
  await choosers.get(world)!.setFiles([second(world)])
  expect((await answered).status()).toBe(200)
})

When('I delete the image', async ({ page }) => {
  await details(page).getByRole('button', { name: 'Delete', exact: true }).click()
  await page.getByRole('dialog', { name: 'Delete this file?' }).or(page.getByRole('alertdialog', { name: 'Delete this file?' })).getByRole('button', { name: 'Delete', exact: true }).click()
})

Then('I cannot change the details of the image', async ({ page }) => {
  const boxes = details(page).getByRole('textbox')
  await expect(boxes.first()).toBeVisible()
  for (const box of await boxes.all()) await expect(box).not.toBeEditable()
})

Then('Media offers me no {string}', async ({ page }, name: string) => {
  await expect(media(page).getByRole('button', { name, exact: true })).toHaveCount(0)
})

Then('I see that the image is used on the page', async ({ page }) => {
  await expect(details(page).getByRole('listitem').filter({ hasText: venue(1).name })).toBeVisible()
})

Then('I cannot delete the image', async ({ page }) => {
  await expect(details(page).getByRole('button', { name: 'Delete', exact: true })).toBeDisabled()
  await expect(details(page).getByText('A file that is used cannot be deleted.')).toBeVisible()
})

// --- Several files, and a file that is there already ------------------------------------

Given('the project has an image, and another that a page uses', async ({ world }) => {
  const { s, p, inst } = project(world)
  const [unused, used] = [first(world), second(world)]
  await seed.file(inst, s, p, unused.name, new Uint8Array(unused.buffer))
  const asset = await seed.usableFile(inst, s, p, used.name, new Uint8Array(used.buffer))
  await seed.component(inst, s, p, 'gig', 'content_type', [{ name: 'poster', type: 'asset', label: 'Poster' }])
  await seed.page(inst, s, p, 'gig', venue(1).name, slug(venue(1).name, world.tag), false, { poster: asset.id })
})

When('I select both images', async ({ page, world }) => {
  await media(page).getByRole('button', { name: 'Select several' }).click()
  for (const file of [first(world), second(world)]) await inLibrary(page, file).click()
})

When('I delete the selected images', async ({ page }) => {
  await media(page).getByRole('region', { name: 'Selected files' }).getByRole('button', { name: 'Delete', exact: true }).click()
  await page.getByRole('dialog', { name: 'Delete 2 files?' }).or(page.getByRole('alertdialog', { name: 'Delete 2 files?' })).getByRole('button', { name: 'Delete', exact: true }).click()
})

Then('only the image in use is left, and I am told why', async ({ page, world }) => {
  await expect(media(page).getByRole('alert')).toContainText(`Not deleted, because they are in use: ${second(world).name}`)
  await expect(inLibrary(page, second(world))).toBeVisible()
  await expect(inLibrary(page, first(world))).toHaveCount(0)
})

When('I drop a copy of the image under another name on Media', async ({ page, world }) => {
  await drop(page, [{ ...first(world), name: second(world).name }])
})

Then('I am told that the image is in Media already', async ({ page, world }) => {
  await expect(page.getByRole('dialog', { name: 'Already in Media' })).toContainText(first(world).name)
})

Then('Media has only the image that was there, with its details open', async ({ page, world }) => {
  await expect(details(page).getByRole('heading', { name: first(world).name })).toBeVisible()
  await expect(inLibrary(page, second(world))).toHaveCount(0)
})

// --- A field that takes several files ----------------------------------------------------

const GALLERY = 'Pictures'
const galleries = new WeakMap<World, string>()

Given('the project has two images and a page with a gallery of images', async ({ world }) => {
  const { s, p, inst } = project(world)
  for (const file of [first(world), second(world)]) await seed.usableFile(inst, s, p, file.name, new Uint8Array(file.buffer))
  await seed.component(inst, s, p, 'gig', 'content_type', [{ name: 'pictures', type: 'asset', label: GALLERY, multiple: true, assetKinds: ['images'] }])
  const { id } = await seed.page(inst, s, p, 'gig', venue(1).name, slug(venue(1).name, world.tag), false)
  galleries.set(world, id)
  subjects.set(world, { id, title: venue(1).name })
})

/** The files in the gallery, in order. */
const inGallery = (page: Page) => page.getByRole('main').getByRole('list', { name: GALLERY }).getByRole('listitem')

const openGallery = (page: Page, world: World) => page.goto(`/gig/${galleries.get(world)}`)
When('I open the page with the gallery', async ({ page, world }) => {
  await openGallery(page, world)
})

When('I set the fewest files of the gallery to {int} and the most to {int}', async ({ page }, fewest: number, most: number) => {
  await page.goto('/content?overlay=components&tab=gig')
  await page.getByRole('tab', { name: 'Rules' }).click()
  await page.getByRole('spinbutton', { name: 'Fewest' }).fill(String(fewest))
  await page.getByRole('spinbutton', { name: 'Most' }).fill(String(most))
  await page.getByRole('button', { name: 'Save', exact: true }).click()
  await expect(page.getByText('Saved', { exact: true }).first()).toBeVisible()
})

When('I add files to the gallery', async ({ page, world }) => {
  await openGallery(page, world)
  await page.getByRole('main').getByRole('button', { name: 'Add files' }).click()
  await expect(media(page)).toBeVisible()
})

Then('Media says that the field takes images only', async ({ page }) => {
  await expect(media(page).getByText('This field takes images only.')).toBeVisible()
  await expect(media(page).getByRole('button', { name: 'Documents' })).toHaveCount(0)
})

async function chooseBoth(page: Page, world: World) {
  for (const file of [first(world), second(world)]) await inLibrary(page, file).click()
  await media(page).getByRole('button', { name: 'Choose', exact: true }).click()
  await expect(media(page)).toHaveCount(0)
}
When('I choose both images', async ({ page, world }) => chooseBoth(page, world))
When('I add both images to the gallery', async ({ page, world }) => {
  await page.getByRole('main').getByRole('button', { name: 'Add files' }).click()
  await chooseBoth(page, world)
})

Then('the site gets both images of the gallery', async ({ world }) => {
  await expect.poll(async () => (await delivered(world, 'gig'))?.pictures).toHaveLength(2)
})

When('I move the second image up', async ({ page, world }) => {
  await inGallery(page).nth(1).getByRole('button', { name: `Actions for ${second(world).name}` }).click()
  await page.getByRole('menuitem', { name: 'Move up' }).click()
})

const shows = async (page: Page, files: Sample[]) => {
  await expect(inGallery(page)).toHaveCount(files.length)
  for (const [i, file] of files.entries()) await expect(inGallery(page).nth(i)).toContainText(file.name)
}

Then('the gallery has both images in the order I chose them', async ({ page, world }) => {
  await shows(page, [first(world), second(world)])
})

Then('the gallery has the second image first, also after I save and reload', async ({ page, world }) => {
  const order = [second(world), first(world)]
  await shows(page, order)
  const saved = page.waitForResponse((r) => r.request().method() === 'PUT' && r.url().includes('/draft') && r.ok())
  await page.getByRole('main').getByRole('button', { name: 'Save', exact: true }).click()
  await saved
  await page.reload()
  await shows(page, order)
})
