// Steps at the single sign-on provider (internal/e2efake's test provider): a
// page that signs in whoever's address is typed, or cancels.
import { expect, type Page } from '@playwright/test'
import { stack } from '../support/stack'
import { Given, Then, When, type World } from '../support/fixtures'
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

When('I sign in at the provider with my email', async ({ page, world }) => {
  await atProvider(page, world)
  const me = world.cast.get('I')
  await page.getByLabel('Email').fill(me.email)
  await page.getByLabel('Name').fill(me.name)
  await page.getByRole('button', { name: 'Sign in' }).click()
  await backInStudio(page)
  world.inBrowser = 'I'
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
    await atProvider(page, world)
    const me = world.cast.get('I')
    await page.getByLabel('Email').fill(me.email)
    await page.getByLabel('Name').fill(me.name)
    await page.getByRole('button', { name: 'Sign in' }).click()
    await backInStudio(page)
    world.inBrowser = 'I'
  }
  await pressable(page, 'Accept').click()
  await expect(page.getByRole('heading', { name: 'Projects', exact: true, level: 1 })).toBeVisible()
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
