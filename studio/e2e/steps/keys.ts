// Steps about the keys a site reads content with. A key is compared, never
// printed: a failed step says what was wrong without the key in it.
import { expect } from '@playwright/test'
import { seed } from '../support/seed'
import { Given, Then, When } from '../support/fixtures'

Given('the project has a published key {string}', async ({ world }, name: string) => {
  world.deliveryKey = await seed.deliveryKey(world.installation, world.session('I'), world.workspace('I').project, name, 'published')
})

When('I name the key {string} and choose {string}', async ({ page }, name: string, access: string) => {
  const dialog = page.getByRole('dialog', { name: 'New key' })
  await dialog.getByRole('textbox', { name: /^Name/ }).fill(name)
  await dialog.getByRole('combobox', { name: /^Access/ }).selectOption({ label: access })
})

Then('I am shown a key that starts with {string}', async ({ page, world }, prefix: string) => {
  const shown = page.getByRole('dialog', { name: 'Copy your key' }).locator('.gt-copy-box__value')
  await expect(shown).toBeVisible()
  world.deliveryKey = (await shown.textContent())?.trim() ?? ''
  expect(world.deliveryKey.startsWith(prefix), `the key starts with ${prefix}`).toBe(true)
  expect(world.deliveryKey.length > 80, 'the whole key is shown').toBe(true)
})

Then('the keys list {string} with {string} and the key masked', async ({ page, world }, name: string, access: string) => {
  const row = page.getByRole('row').filter({ hasText: name })
  await expect(row).toContainText(access)
  const [prefix] = /^rk_[a-z]+_/.exec(world.deliveryKey) ?? ['']
  await expect(row.locator('code')).toHaveText(`${prefix}••••${world.deliveryKey.slice(-4)}`)
})

Then('the key I was shown is nowhere on the screen', async ({ page, world }) => {
  await expect(page.getByRole('dialog', { name: 'Copy your key' })).toHaveCount(0)
  const holds = async () => (await page.content()).includes(world.deliveryKey)
  await expect.poll(holds, { message: 'the page holds the key' }).toBe(false)
})

Then('the delivery API answers the key with {int}', async ({ world }, status: number) => {
  const res = await fetch(`${world.installation.api}/delivery/v1/schema`, { headers: { authorization: `Bearer ${world.deliveryKey}` } })
  expect(res.status).toBe(status)
})
