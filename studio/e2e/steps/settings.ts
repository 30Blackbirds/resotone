// Steps about Project settings: its pages, the project's name and languages,
// its members (US-R310 to US-R321) and its webhooks (US-R330 to US-R333). A
// secret is compared, never printed, as a key is (steps/keys.ts).
import { readFile } from 'node:fs/promises'
import { expect, type Page } from '@playwright/test'
import { band, text } from '../../test/fake'
import { Given, Then, When, type World } from '../support/fixtures'
import { signedWith } from '../support/receiver'
import { seed, slug } from '../support/seed'
import { CAMPAIGN, makePage, subject, subjects } from './content'
import { project } from './globals'

export const settings = (page: Page) => page.getByRole('dialog', { name: 'Project settings' })
const saved = (page: Page) => expect(settings(page).getByRole('status').filter({ hasText: 'Saved' })).toBeVisible()
const pressSave = (page: Page) => settings(page).getByRole('button', { name: 'Save', exact: true }).click()

export async function saveSettings(page: Page) {
  await pressSave(page)
  await saved(page)
}

When('I go to {string} in the settings', async ({ page }, name: string) => {
  await settings(page).getByRole('navigation', { name: 'Project settings' }).getByRole('link', { name, exact: true }).click()
  await expect(settings(page).getByRole('heading', { name, exact: true, level: 2 })).toBeVisible()
})
When('I save the settings', async ({ page }) => saveSettings(page))
Then('the settings are saved', async ({ page }) => saved(page))

// --- Project ------------------------------------------------------------------------

const NEW_NAME = `${band(5).name} Live`

When('I give the project another name', async ({ page }) => {
  await settings(page).getByRole('textbox', { name: /^Project name/ }).fill(NEW_NAME)
})

Then('the menu bar shows the project\'s new name', async ({ page }) => {
  await expect(page.getByRole('banner').getByText(NEW_NAME)).toBeVisible()
})

// --- Languages ----------------------------------------------------------------------

const HEADLINE = { da: text(0), en: text(1) }

Given('the project has a page in Danish and English that is published', async ({ world }) => {
  const { s, p, inst } = project(world)
  await seed.languages(inst, s, p, ['da', 'en'])
  await seed.component(inst, s, p, CAMPAIGN, 'content_type', [{ name: 'headline', type: 'string', label: 'Headline', i18n: true }])
  subjects.set(world, await makePage(world, CAMPAIGN, 0, true, { headline: HEADLINE }))
})

When('I remove the language {string} and press Save', async ({ page }, code: string) => {
  await settings(page).getByRole('button', { name: `Remove ${code}` }).click()
  await pressSave(page)
})

When('I add the language {string}', async ({ page }, code: string) => {
  const box = settings(page).getByRole('textbox', { name: 'Languages' })
  await box.fill(code)
  await box.press('Enter')
})

/** The headline a site gets when it asks for a language. */
async function headline(world: World, locale: string): Promise<unknown> {
  const { s, p, inst } = project(world)
  world.deliveryKey ||= await seed.deliveryKey(inst, s, p, 'Site', 'published')
  const res = await fetch(`${inst.api}/delivery/v1/by-id/${CAMPAIGN}/${subject(world).id}?locale=${locale}`, { headers: { authorization: `Bearer ${world.deliveryKey}` } })
  return ((await res.json()) as { data?: Record<string, unknown> }).data?.headline
}

// A language that is not the project's gets the default one's text.
Then('the site gets the headline in Danish only', async ({ world }) => {
  expect([await headline(world, 'da'), await headline(world, 'en')]).toEqual([HEADLINE.da, HEADLINE.da])
})
Then('the site gets the headline in Danish and English', async ({ world }) => {
  expect([await headline(world, 'da'), await headline(world, 'en')]).toEqual([HEADLINE.da, HEADLINE.en])
})

// --- Members ------------------------------------------------------------------------

const roleOf = async (world: World, who: string) => {
  const { org, project: p } = world.workspace('I')
  const { orgs } = await seed.me(world.installation, world.session(who))
  return orgs.find((o) => o.id === org.id)?.projects.find((x) => x.id === p.id)?.role
}

When('I choose the role {string} for {string}', async ({ page, world }, role: string, who: string) => {
  await settings(page).getByRole('combobox', { name: `Role for ${world.cast.get(who).name}` }).selectOption({ label: role })
})
When('I remove {string} from the project', async ({ page, world }, who: string) => {
  await settings(page).getByRole('button', { name: `Remove from project: ${world.cast.get(who).name}` }).click()
})
Then('{string} has the role of a {string} in my project', async ({ world }, who: string, role: string) => {
  expect(await roleOf(world, who)).toBe(role)
})
Then('{string} has no role in my project', async ({ world }, who: string) => {
  await expect.poll(() => roleOf(world, who)).toBeUndefined()
})

// --- Who only reads -------------------------------------------------------------------

Then("I read the project's settings", async ({ page, world }) => {
  await expect(settings(page).getByRole('definition').filter({ hasText: world.workspace('I').project.name })).toBeVisible()
})
Then('the settings have the pages {string}', async ({ page }, names: string) => {
  await expect(settings(page).getByRole('navigation', { name: 'Project settings' }).getByRole('link')).toHaveText(names.split(', '))
})
Then('the settings have nothing to change', async ({ page }) => {
  await expect(settings(page).getByRole('region').locator('input, select, textarea, button')).toHaveCount(0)
})

// --- Export -------------------------------------------------------------------------

/** Where the export was downloaded from. */
const exported = new WeakMap<World, { path: string; file: string }>()

Then('the export is ready, with the day it is deleted', async ({ page }) => {
  await expect(settings(page).getByText(/^Ready: .+ It is deleted on \d/)).toBeVisible({ timeout: 45_000 })
})

When('I download the export', async ({ page, world }) => {
  const link = settings(page).getByRole('link', { name: 'Download' })
  const [download] = await Promise.all([page.waitForEvent('download'), link.click()])
  exported.set(world, { path: (await link.getAttribute('href'))!, file: await download.path() })
})

// The names of the files stand in a zip as they are.
Then('the archive has the project and its media files', async ({ world }) => {
  const zip = await readFile(exported.get(world)!.file, 'latin1')
  expect(zip.startsWith('PK')).toBe(true)
  for (const name of ['manifest.json', 'project.json', 'documents.json', 'media.json']) expect(zip).toContain(name)
  expect(zip).toMatch(/media\/[\w-]+/)
})

// Another Admin of the same project, by the API: the page never gives them the link.
Then('{string} cannot download my export', async ({ world }, who: string) => {
  const path = new URL(exported.get(world)!.path, world.installation.api).pathname.replace(/^\/proxy/, '')
  const get = (whose: string) =>
    fetch(world.installation.api + path, { headers: { authorization: `Bearer ${world.session(whose).token}`, 'x-resotone-project': world.workspace('I').project.id } })
  expect([(await get('I')).status, (await get(who)).status]).toEqual([200, 404])
})

// --- Duplicate ----------------------------------------------------------------------

const COPY = `${band(4).name} Staging`

When('I name the copy and duplicate the project', async ({ page, world }) => {
  const dialog = page.getByRole('dialog', { name: /^Duplicate / })
  await dialog.getByRole('textbox', { name: /^Name/ }).fill(COPY)
  // The address follows the name; a scenario makes its own unlike the others'.
  await expect(dialog.getByRole('textbox', { name: /^Address in Studio/ })).toHaveValue(/-staging$/)
  await dialog.getByRole('textbox', { name: /^Address in Studio/ }).fill(slug('copy', world.tag))
  await dialog.getByRole('button', { name: 'Duplicate', exact: true }).click()
})

const ME = '**/api/v1/me'

// A small copy may be ready before Studio asks how far it is. Until "the copy is
// ready", the answer says that it is still being made.
Given('the copy takes a while', async ({ page, world }) => {
  const from = world.workspace('I').project.id
  await page.route(ME, async (route) => {
    const res = await route.fetch()
    const me = (await res.json()) as { orgs: { projects: { name: string; copying?: unknown }[] }[] }
    for (const copy of me.orgs.flatMap((o) => o.projects).filter((x) => x.name === COPY)) copy.copying = { from, percent: 40 }
    await route.fulfill({ response: res, json: me })
  })
})

When('I choose to copy the content too', async ({ page }) => {
  await page.getByRole('dialog', { name: /^Duplicate / }).getByRole('checkbox', { name: 'Copy the content too' }).check()
})

Then('the copy opens on how far it is', async ({ page }) => {
  await expect(page.getByRole('heading', { name: 'Copying', exact: true })).toBeVisible()
  await expect(page.getByRole('banner').getByText(COPY)).toBeVisible()
})

Then('the copy is ready', async ({ page }) => {
  await page.unroute(ME)
  await expect(page.getByText(`${COPY} is ready`)).toBeVisible({ timeout: 45_000 })
  await expect(page.getByRole('heading', { name: 'Copying', exact: true })).toBeHidden()
})

/** What my project holds, and what the copy of it does. */
async function both(world: World) {
  const { s, p, inst } = project(world)
  const copy = (await seed.projects(inst, s, world.workspace('I').org)).find((x) => x.name === COPY)!
  return { inst, s, copy, from: await seed.contents(inst, s, p), to: await seed.contents(inst, s, copy) }
}

Then('the copy has the components of my project, and no pages or files', async ({ page, world }) => {
  const { from, to } = await both(world)
  expect(to).toEqual({ components: from.components, documents: [], assets: [] })
  await expect(page.getByRole('heading', { name: 'No content yet' })).toBeVisible()
})

Then('the copy has the page as a draft, with its own copy of the poster', async ({ page, world }) => {
  const { inst, s, copy, from, to } = await both(world)
  const gig = to.documents.find((d) => d.type === 'gig')!
  expect(gig.status).toBe('draft')
  await expect(page.getByRole('main').getByText(gig.title).first()).toBeVisible()
  const { poster } = (await seed.draft(inst, s, copy, gig.id)).body
  expect(to.assets.map((a) => a.id)).toContain(poster)
  expect([gig.id, ...to.assets.map((a) => a.id)].filter((id) => JSON.stringify(from).includes(id))).toEqual([])
  expect(to.assets.map((a) => a.filename).sort()).toEqual(from.assets.map((a) => a.filename).sort())
})

// --- Webhooks -----------------------------------------------------------------------

const secrets = new WeakMap<World, string>()

Given('I have a receiver', async ({ receiver }) => receiver.start())

Given('the project has the build hook {string} to my receiver', async ({ world, receiver }, name: string) => {
  const { s, p, inst } = project(world)
  await seed.buildHook(inst, s, p, name, receiver.url)
})

async function addWebhook(page: Page, name: string, url: string, kind?: RegExp) {
  const dialog = page.getByRole('dialog', { name: 'Add webhook' })
  await dialog.getByRole('textbox', { name: /^Name/ }).fill(name)
  if (kind) await dialog.getByRole('combobox', { name: /^Kind/ }).selectOption({ label: (await dialog.getByRole('option', { name: kind }).textContent())!.trim() })
  await dialog.getByRole('textbox', { name: /^URL/ }).fill(url)
  await dialog.getByRole('button', { name: 'Add webhook' }).click()
}
When('I add the build hook {string}', async ({ page }, name: string) => addWebhook(page, name, 'https://hooks.example.test/build'))
When('I add the Signed JSON webhook {string} to my receiver', async ({ page, receiver }, name: string) => addWebhook(page, name, receiver.url, /^Signed JSON/))

Then('the webhook {string} says {string} and {string}', async ({ page }, name: string, one: string, other: string) => {
  const row = settings(page).getByRole('row').filter({ hasText: name })
  for (const words of [one, other]) await expect(row).toContainText(words, { timeout: 20_000 })
})

Then('I am shown the secret of the webhook', async ({ page, world }) => {
  const shown = page.getByRole('dialog', { name: /^The secret of/ }).locator('.gt-copy-box__value')
  await expect(shown).toBeVisible()
  const secret = (await shown.textContent())!.trim()
  expect(secret.length >= 32, 'the whole secret is shown').toBe(true)
  secrets.set(world, secret)
})

Then('the secret I was shown is nowhere on the screen', async ({ page, world }) => {
  const holds = async () => (await page.content()).includes(secrets.get(world)!)
  await expect.poll(holds, { message: 'the page holds the secret' }).toBe(false)
})

When('the page is published', async ({ world }) => {
  const { s, p, inst } = project(world)
  await seed.publishPage(inst, s, p, subject(world).id)
})

Then('my receiver gets the change, signed with the secret', async ({ world, receiver }) => {
  await expect.poll(() => receiver.calls.length, { timeout: 20_000 }).toBe(1)
  const [call] = receiver.calls
  expect(JSON.parse(call!.body)).toMatchObject({ type: 'published', status: 'published', documentId: subject(world).id })
  expect(signedWith(call!, secrets.get(world)!), 'the signature matches the body and the secret').toBe(true)
})

Then('the address of my receiver is nowhere on the screen', async ({ page, receiver }) => {
  expect(await page.content()).not.toContain(new URL(receiver.url).host)
})

Then('my receiver was called once, with an empty body', async ({ receiver }) => {
  expect(receiver.calls.map((c) => c.body)).toEqual([''])
})
