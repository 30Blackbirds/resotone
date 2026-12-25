// Steps about what a role is offered, losing access, and deleting a project or
// an organisation.
import { expect } from '@playwright/test'
import { seed } from '../support/seed'
import { Then, When } from '../support/fixtures'

When('I open the New menu', async ({ page }) => {
  await page.getByRole('banner').getByRole('button', { name: 'New', exact: true }).click()
})

Then('the New menu has {string}', async ({ page }, item: string) => {
  await expect(page.getByRole('menuitem', { name: item, exact: true })).toBeVisible()
})

Then('the New menu does not have {string}', async ({ page }, item: string) => {
  await expect(page.getByRole('menuitem').first()).toBeVisible()
  await expect(page.getByRole('menuitem', { name: item, exact: true })).toHaveCount(0)
})

When('{string} removes me from the organisation', async ({ world }, role: string) => {
  await seed.removeMember(world.installation, world.session(role), world.workspace(role).org, world.session('I'))
})

Then('I am asked to type the address of what I delete', async ({ page }) => {
  await expect(page.getByRole('dialog').getByRole('textbox', { name: /^Type \S+ to confirm$/ })).toBeVisible()
})
