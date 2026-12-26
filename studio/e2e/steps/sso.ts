// Steps at the single sign-on provider (internal/e2efake's test provider): a
// page that signs in whoever's address is typed, or cancels.
import { expect, type Page } from '@playwright/test'
import { stack } from '../support/stack'
import { Given, Then, When, type World } from '../support/fixtures'
import { organisation } from '../../test/fake'
import { openLink } from './accounts'
import { pressable } from './common'

/** Counts every visit to the provider's sign-in page from here on. */
function countProviderVisits(page: Page, world: World) {
  page.on('framenavigated', (frame) => {
    if (frame === page.mainFrame() && frame.url().startsWith(`${stack.fake}/authorize`)) world.providerVisits++
  })
}

async function atProvider(page: Page, world: World) {
  await expect(page.getByRole('heading', { name: 'Test identity provider' })).toBeVisible()
  if (world.providerVisits === 0) {
    world.providerVisits = 1
    countProviderVisits(page, world)
  }
}

/** Types who I am at the provider and presses one of its buttons. */
async function signInAtProvider(page: Page, world: World, button: string) {
  await atProvider(page, world)
  const me = world.cast.get('I')
  await page.getByLabel('Email').fill(me.email)
  await page.getByLabel('Name').fill(me.name)
  await page.getByRole('button', { name: button, exact: true }).click()
  await backInStudio(page)
  world.inBrowser = 'I'
}

When('I sign in at the provider with my email', ({ page, world }) => signInAtProvider(page, world, 'Sign in'))
When('I sign in at the provider with a second step', ({ page, world }) => signInAtProvider(page, world, 'Sign in with a second step'))
When('I sign in at the provider without a second step', async ({ page, world }) => {
  // It is offered: the settings asked for it.
  await expect(page.getByRole('button', { name: 'Sign in with a second step' })).toBeVisible()
  await signInAtProvider(page, world, 'Sign in')
})

Given('I own an organisation where a second sign-in step is required', async ({ page, world }) => {
  const press = (name: string) => pressable(page, name).click()
  await page.goto('/login')
  await press('Continue with single sign-on')
  await signInAtProvider(page, world, 'Sign in')
  await press('New organisation')
  await press('Continue to sign-in')
  await signInAtProvider(page, world, 'Sign in with a second step')
  await press('New organisation')
  await page.getByRole('dialog').getByLabel('Name').fill(`${organisation(0).name} ${world.tag}`)
  await press('Create organisation')
  await expect(page.getByRole('dialog')).toHaveCount(0)
})

Given('I am signed in without the second step', async ({ page, world }) => {
  await page.context().clearCookies()
  await page.goto('/login')
  await pressable(page, 'Continue with single sign-on').click()
  await signInAtProvider(page, world, 'Sign in')
})

Then("I am on my organisation's page and can use it", async ({ page, world }) => {
  await expect(page).toHaveURL(/\/organization$/)
  await expect(page.getByRole('heading', { name: 'Members', exact: true })).toBeVisible()
  await expect(page.getByRole('main').getByText(`Everyone in ${organisation(0).name} ${world.tag}`)).toBeVisible()
})

/** Waits until the provider and Studio's callback have handed over to a
 *  rendered screen. A step that navigates sooner aborts Studio's own lookup of
 *  the session, which Studio's route guard reads as an unreachable server. */
async function backInStudio(page: Page) {
  await page.waitForURL((url) => !url.href.startsWith(stack.fake) && !url.pathname.startsWith('/auth/'))
  await expect(page.getByRole('banner').or(page.getByRole('heading', { level: 1 })).first()).toBeVisible()
}

/** Accepts the invitation on screen: the first time through the provider, after
 *  that as the person already signed in. */
async function acceptWithSingleSignOn(page: Page, world: World, which: 'first' | 'newest') {
  await openLink(page, world, world.cast.get('I').email, 'invitation', which)
  if (world.inBrowser !== 'I') {
    await pressable(page, 'Continue with single sign-on').click()
    await signInAtProvider(page, world, 'Sign in')
  }
  await pressable(page, 'Accept').click()
  // Accepting opens the project the invitation gave.
  await expect(page).toHaveURL(/\/content/)
}

Given('I joined through the invitation with single sign-on', async ({ page, world }) => {
  await acceptWithSingleSignOn(page, world, 'newest')
})

Given('I joined both organisations through single sign-on', async ({ page, world }) => {
  await acceptWithSingleSignOn(page, world, 'first')
  await acceptWithSingleSignOn(page, world, 'newest')
})

When('I cancel at the provider', async ({ page, world }) => {
  await atProvider(page, world)
  await page.getByRole('button', { name: 'Cancel' }).click()
})

Then('I did not go back to the provider', async ({ world }) => {
  expect(world.providerVisits).toBe(1)
})
