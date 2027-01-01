// Steps about Activity: what happened in the project and in the organisation,
// and what waits (US-R340 to US-R344, US-R348).
import { readFile } from 'node:fs/promises'
import { expect, type Page } from '@playwright/test'
import { Given, Then, When } from '../support/fixtures'
import { SUBJECTS } from '../support/mail'
import { seed } from '../support/seed'
import { inTree, subject } from './content'
import { LINKS } from './accounts'
import { project } from './globals'

export const activity = (page: Page) => page.getByRole('dialog').filter({ has: page.getByRole('heading', { name: 'Activity' }) })

Then('the first row of today says that I saved the page, which is {string}', async ({ page, world }, state: string) => {
  const first = activity(page).getByRole('region', { name: 'Today', exact: true }).getByRole('listitem').first()
  await expect(first).toContainText(`${world.cast.get('I').name} saved ${subject(world).title}`)
  await expect(first).toContainText(state)
})

Then('every tab in Activity is whole in a window {int} wide', async ({ page }, width: number) => {
  await page.setViewportSize({ width, height: 700 })
  for (const tab of await activity(page).getByRole('tab').all()) await expect(tab).toBeInViewport({ ratio: 1 })
})

When('I choose the kind {string} in Activity', async ({ page }, kind: string) => {
  await activity(page).getByRole('combobox', { name: 'Kind', exact: true }).selectOption({ label: kind })
})

Then('I get {string} with only my webhook {string} when I press {string}', async ({ page, world }, file: string, name: string, button: string) => {
  const [download] = await Promise.all([page.waitForEvent('download'), activity(page).getByRole('button', { name: button, exact: true }).click()])
  expect(download.suggestedFilename()).toBe(file)
  const [header, ...rows] = (await readFile(await download.path(), 'utf8')).trim().split('\n')
  expect(header).toBe('time,person,action,type,name,status')
  expect(rows.map((r) => r.split(',').slice(1).join())).toEqual([`${world.cast.get('I').name},webhook.created,webhook,${name},`])
})

When('I open the row that says that I published the page', async ({ page, world }) => {
  await activity(page).getByRole('link', { name: `${world.cast.get('I').name} published ${subject(world).title}` }).click()
  await expect(activity(page)).toHaveCount(0)
})

Then('History is open at the version that was published', async ({ page }) => {
  const version = page.getByRole('tabpanel', { name: 'History', exact: true }).getByRole('listitem').and(page.locator('[aria-current="true"]'))
  await expect(version).toContainText('Published')
  await expect(version).toBeFocused()
})

/** Its server takes a call by hand every ten seconds, so the next has to wait. */
Given('the build hook {string} of the project failed a while ago', async ({ world, receiver }, name: string) => {
  const { s, p, inst } = project(world)
  receiver.status = 502
  const { id } = await seed.buildHook(inst, s, p, name, receiver.url)
  await seed.runWebhook(inst, s, p, id)
  await expect.poll(() => receiver.calls.length, { timeout: 20_000 }).toBe(1)
  receiver.status = 200
  await new Promise((done) => setTimeout(done, 10_000))
})

Then('no build is waiting', async ({ page }) => {
  await expect(activity(page).getByText('Build hook failed')).toHaveCount(0)
})

Then('the changed page is open in the editor', async ({ page, world }) => {
  await expect(activity(page)).toHaveCount(0)
  await expect(inTree(page, subject(world).title)).toHaveAttribute('aria-current', 'page')
})

Given('somebody declined my invitation to the organisation', async ({ world }) => {
  const { org, project: p } = world.workspace('I')
  const { email } = world.cast.get('someone else')
  await seed.invite(world.installation, world.session('I'), org, email, p, 'editor')
  await seed.decline(world.installation, await seed.linkToken(email, SUBJECTS.invitation, LINKS.invitation!.path))
})

Then('the first row of today says that someone declined my invitation, with no address', async ({ page, world }) => {
  const today = page.getByRole('region', { name: 'Today', exact: true })
  await expect(today.getByRole('listitem').first()).toContainText(`Someone declined an invitation from ${world.cast.get('I').name}`)
  await expect(today).not.toContainText('@')
})

When('I choose the kind {string} on the organisation\'s page', async ({ page }, kind: string) => {
  await page.getByRole('combobox', { name: 'Kind', exact: true }).selectOption({ label: kind })
})

Then('the only row says that I created the project', async ({ page, world }) => {
  const row = page.getByRole('region', { name: 'Today', exact: true }).getByRole('listitem')
  await expect(row).toHaveCount(1)
  await expect(row).toContainText(`${world.cast.get('I').name} created the project ${world.workspace('I').project.name}`)
})

Then('the page has no tabs', async ({ page }) => {
  await expect(page.getByRole('tab')).toHaveCount(0)
})

// --- Usage (US-R347) ---

const figure = (page: Page, name: string) => activity(page).getByRole('button', { name })

Then('Usage is of this month so far, with {string}', async ({ page }, chart: string) => {
  await expect(activity(page).getByText(/^\w+ \d{4} so far$/)).toBeVisible()
  await expect(page).toHaveURL(/tab=usage/)
  await expect(activity(page).getByRole('heading', { name: chart, exact: true })).toBeVisible()
})

When('I choose the figure {string}, which says {string}', async ({ page }, name: string, said: string) => {
  await expect(figure(page, name)).toContainText(said)
  await figure(page, name).click()
  await expect(figure(page, name)).toHaveAttribute('aria-pressed', 'true')
})

When('I choose the period {string}', async ({ page }, name: string) => {
  await activity(page).getByRole('combobox', { name: 'Period', exact: true }).selectOption({ label: name })
})

Then('the chart of Usage is {string}', async ({ page }, name: string) => {
  await expect(activity(page).getByRole('heading', { name, exact: true })).toBeVisible()
  await expect(activity(page).getByRole('table', { name })).toBeAttached()
})

Then('the figure {string} says {string}', async ({ page }, name: string, said: string) => {
  await expect(figure(page, name)).toContainText(said)
})
