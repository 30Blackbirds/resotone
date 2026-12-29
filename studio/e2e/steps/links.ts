// Steps about links and references: choosing what one points to, and what is
// said when that is gone (US-R235).
import { expect, type Page } from '@playwright/test'
import { seed } from '../support/seed'
import { Given, Then, When } from '../support/fixtures'
import { CAMPAIGN, makePage, subject, subjects } from './content'
import { project } from './globals'
import { otherPage } from './richText'

/** What is chosen in a field: a group named by the field and its target. */
const row = (page: Page, field: string, title: string) => page.getByRole('group', { name: `${field}: ${title}`, exact: true })

Given('the project has a page with an empty link', async ({ world }) => {
  const { s, p, inst } = project(world)
  await seed.component(inst, s, p, CAMPAIGN, 'content_type', [{ name: 'cta', type: 'link', label: 'Link', linkKinds: ['page', 'url', 'email', 'asset'], newTab: true }])
  subjects.set(world, await makePage(world, CAMPAIGN, 0, false))
})

When('I search for the other page in the field {string}', async ({ page, world }, field: string) => {
  await page.getByRole('button', { name: `${field}: Choose a link` }).click()
  const box = page.getByRole('combobox', { name: 'Search pages' })
  await expect(box).toBeFocused()
  const found = page.getByRole('listbox', { name: 'Search pages' }).getByRole('option')
  await expect(found).toHaveCount(2) // before anything is typed
  await box.fill(otherPage(world).title)
  await expect(found).toHaveCount(1)
  await expect(found).toContainText(otherPage(world).title)
})

When('I choose it with the keys', async ({ page }) => {
  await page.keyboard.press('Enter')
})

Then('the field {string} shows the other page as {string}, with the cursor on Change', async ({ page, world }, field: string, state: string) => {
  const chosen = row(page, field, otherPage(world).title)
  await expect(chosen).toContainText(state)
  await expect(chosen.getByRole('button', { name: /^Change/ })).toBeFocused()
})

Then('the site reads a link to the other page', async ({ world }) => {
  const { inst } = project(world)
  const read = async () => {
    const res = await fetch(`${inst.api}/delivery/v1/by-id/${CAMPAIGN}/${subject(world).id}`, { headers: { authorization: `Bearer ${world.deliveryKey}` } })
    return res.ok ? ((await res.json()) as { data: { cta?: unknown } }).data.cta : undefined
  }
  const { id } = otherPage(world)
  await expect.poll(read).toMatchObject({ kind: 'page', target: id, page: { id, type: CAMPAIGN } })
})

When('the other page is moved to the bin', async ({ world }) => {
  const { s, p, inst } = project(world)
  await seed.binPage(inst, s, p, otherPage(world).id)
})

Then('the field {string} says that its page is deleted', async ({ page }, field: string) => {
  await expect(row(page, field, 'Deleted page')).toHaveAccessibleDescription(/^Choose another page, or remove the link\./)
})
