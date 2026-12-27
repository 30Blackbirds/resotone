// Steps about one's own account: creating and confirming it, signing in,
// mailed links, resetting a password and the "My account" screen.
import { expect, type Page } from '@playwright/test'
import { age, editorLink, mailsTo, SUBJECTS, waitForMails } from '../support/mail'
import { passwordOf, tagged } from '../support/people'
import { organisation } from '../../test/fake'
import { appCode } from '../support/appCode'
import { seed } from '../support/seed'
import { Given, Then, When, type World } from '../support/fixtures'
import { pressable } from './common'

export const field = (page: Page, label: string) => page.getByLabel(label, { exact: true })

/** Mail kinds as a scenario names them, with where their link lands. */
export const LINKS: Record<string, { subject: RegExp; path: string }> = {
  confirmation: { subject: SUBJECTS.confirm, path: '/confirm' },
  'sign-in': { subject: SUBJECTS.signIn, path: '/login/link' },
  reset: { subject: SUBJECTS.reset, path: '/reset-password' },
  invitation: { subject: SUBJECTS.invitation, path: '/invite' },
  'address change': { subject: SUBJECTS.emailChange, path: '/confirm-email' },
}
const kind = (name: string) => {
  const k = LINKS[name]
  if (!k) throw new Error(`no mail kind "${name}"; known: ${Object.keys(LINKS).join(', ')}`)
  return k
}

/** Opens the first or newest link of a kind mailed to an address, as a new
 *  visit, the way a mail client opens it. */
export async function openLink(page: Page, world: World, email: string, name: string, which: 'first' | 'newest' = 'newest') {
  const k = kind(name)
  const mails = await waitForMails(email, k.subject)
  const link = editorLink(which === 'first' ? mails[0]! : mails[mails.length - 1]!, k.path)
  world.opened.push(link)
  await page.goto('about:blank')
  await page.goto(link)
}

/** Signs a part in through the sign-in screen. */
export async function signInInBrowser(page: Page, world: World, role: string) {
  const who = world.cast.get(role)
  await page.goto('/login')
  await field(page, 'Email').fill(who.email)
  await field(page, 'Password').fill(who.password)
  await pressable(page, 'Sign in').click()
  await expect(page.getByRole('banner').getByText(who.name)).toBeVisible()
  world.inBrowser = role
  world.signedInCookies = await page.context().cookies()
}

async function signInWith(page: Page, email: string, password: string) {
  await field(page, 'Email').fill(email)
  await field(page, 'Password').fill(password)
  await pressable(page, 'Sign in').click()
}

// --- Creating an account ---

When('I fill in my name, my email and a password of {int} characters', async ({ page, world }, n: number) => {
  const me = world.cast.get('I')
  await field(page, 'Name').fill(me.name)
  await field(page, 'Email').fill(me.email)
  await field(page, 'Password').fill(passwordOf(n, world.tag))
})

When('I create an account with my name, my email and a password of {int} characters', async ({ page, world }, n: number) => {
  const me = world.cast.get('I')
  await field(page, 'Name').fill(me.name)
  await field(page, 'Email').fill(me.email)
  await field(page, 'Password').fill(passwordOf(n, world.tag))
  await pressable(page, 'Create account').click()
})

Then('the {string} field still holds my name', async ({ page, world }, label: string) => {
  await expect(field(page, label)).toHaveValue(world.cast.get('I').name)
})

Then('the {string} field still holds my email', async ({ page, world }, label: string) => {
  await expect(field(page, label)).toHaveValue(world.cast.get('I').email)
})

Given('I have created an account in Studio', async ({ page, world }) => {
  const me = world.cast.get('I')
  await page.goto('/signup')
  await field(page, 'Name').fill(me.name)
  await field(page, 'Email').fill(me.email)
  await field(page, 'Password').fill(me.password)
  await pressable(page, 'Create account').click()
  await expect(page.getByRole('heading', { name: 'Check your email' })).toBeVisible()
  // The mail is in before anything else is asked for, so "my first mail" is
  // this one even when the outbox sends a later one first.
  await waitForMails(me.email, SUBJECTS.confirm)
})

Given('I signed up but did not confirm my address', async ({ world }) => {
  await seed.signUp(world.installation, world.cast.get('I'))
})

Given('I have a confirmed account', async ({ world }) => {
  world.sessions.set('I', await seed.account(world.installation, world.cast.get('I')))
})

Given('{string} has a confirmed account', async ({ world }, role: string) => {
  world.sessions.set(role, await seed.account(world.installation, world.cast.get(role)))
})

// --- Mailed links ---

When('I open the {word} link from my mail', async ({ page, world }, name: string) => {
  await openLink(page, world, world.cast.get('I').email, name)
})

When('I open the {word} link from my first mail', async ({ page, world }, name: string) => {
  await openLink(page, world, world.cast.get('I').email, name, 'first')
})

When('I open the same link again', async ({ page, world }) => {
  const link = world.opened[world.opened.length - 1]
  if (!link) throw new Error('no link was opened before')
  await page.goto('about:blank')
  await page.goto(link)
})

Given('my {word} link is past its lifetime', async ({ world }, name: string) => {
  // Wait for the link to exist before ageing it.
  await waitForMails(world.cast.get('I').email, kind(name).subject)
  await age('links', world.cast.get('I').email)
})

Then('I have received {int} {word} mails', async ({ world }, count: number, name: string) => {
  const mails = await waitForMails(world.cast.get('I').email, kind(name).subject, count)
  expect(mails).toHaveLength(count)
})

When('I choose a password of {int} characters and press {string}', async ({ page, world }, n: number, button: string) => {
  const me = world.cast.get('I')
  me.password = passwordOf(n, `${world.tag}c`)
  await field(page, 'Password').fill(me.password)
  await pressable(page, button).click()
})

Then('I can sign in with the password I chose', async ({ world }) => {
  await expect(seed.signIn(world.installation, world.cast.get('I'))).resolves.toHaveProperty('token')
})

// --- Signing in ---

When('I sign in with my email and password', async ({ page, world }) => {
  const me = world.cast.get('I')
  await signInWith(page, me.email, me.password)
})

When('I sign in with my email and the wrong password', async ({ page, world }) => {
  await signInWith(page, world.cast.get('I').email, passwordOf(14, `${world.tag}w`))
})

When('I sign in with my email and the wrong password {int} times', async ({ page, world }, times: number) => {
  for (let i = 0; i < times; i++) {
    await signInWith(page, world.cast.get('I').email, passwordOf(14, `${world.tag}w`))
    await expect(page.getByRole('alert')).toBeVisible()
  }
})

When('I sign in with an unknown email and a password', async ({ page, world }) => {
  await signInWith(page, world.cast.get('another person').email, passwordOf(14, world.tag))
})

When('I sign in with an unknown email and a wrong password {int} times', async ({ page, world }, times: number) => {
  for (let i = 0; i < times; i++) {
    await signInWith(page, world.cast.get('another person').email, passwordOf(14, `${world.tag}w`))
    await expect(page.getByRole('alert')).toBeVisible()
  }
})

Given('I am signed in in this browser', async ({ page, world }) => {
  await signInInBrowser(page, world, 'I')
})

Given('{string} is signed in in this browser', async ({ page, world }, role: string) => {
  await signInInBrowser(page, world, role)
})

Then('I am signed in', async ({ page, world }) => {
  // The menu bar names whoever is signed in.
  await expect(page.getByRole('banner').getByText(world.cast.get('I').name)).toBeVisible()
  world.inBrowser = 'I'
})

Then('I see that I am not in an organisation yet', async ({ page }) => {
  await expect(page.getByText('You are not in an organisation yet', { exact: false })).toBeVisible()
})

// --- Sign-in link ---

When('I ask for a sign-in link for my email', async ({ page, world }) => {
  await field(page, 'Email').fill(world.cast.get('I').email)
  await pressable(page, 'Email me a sign-in link').click()
})

When('I ask for a sign-in link for an unknown email', async ({ page, world }) => {
  await field(page, 'Email').fill(world.cast.get('another person').email)
  await pressable(page, 'Email me a sign-in link').click()
})

Then('nothing was mailed to that email', async ({ world }) => {
  expect(await mailsTo(world.cast.get('another person').email)).toEqual([])
})

Then('I am offered a new sign-in link', async ({ page }) => {
  await expect(
    page.getByRole('button', { name: /new (sign-in )?link|send again|email me a sign-in link/i }).or(
      page.getByRole('link', { name: /new (sign-in )?link|send again|email me a sign-in link/i }),
    ).first(),
  ).toBeVisible()
})

// --- Forgotten password ---

When('I ask for a reset link for my email', async ({ page, world }) => {
  await field(page, 'Email').fill(world.cast.get('I').email)
  await pressable(page, 'Send link').click()
})

When('I ask for a reset link for an unknown email', async ({ page, world }) => {
  await field(page, 'Email').fill(world.cast.get('another person').email)
  await pressable(page, 'Send link').click()
})

/** The one answer "Send link" gives, known address or not. */
const resetAnswer = (email: string) => `If an account uses ${email}, we sent it a link to choose a new password.`

Then('the answer names my email and says nothing about whether it has an account', async ({ page, world }) => {
  await expect(page.getByText(resetAnswer(world.cast.get('I').email))).toBeVisible()
})

Then('the answer names that email and says nothing about whether it has an account', async ({ page, world }) => {
  await expect(page.getByText(resetAnswer(world.cast.get('another person').email))).toBeVisible()
  // Nothing was mailed to an address without an account.
  expect(await mailsTo(world.cast.get('another person').email)).toEqual([])
})

Given('I asked for a reset link', async ({ world }) => {
  const before = (await mailsTo(world.cast.get('I').email)).filter((m) => SUBJECTS.reset.test(m.subject)).length
  await seed.forgotPassword(world.installation, world.cast.get('I').email)
  await waitForMails(world.cast.get('I').email, SUBJECTS.reset, before + 1)
})

When('I enter a new password of {int} characters twice', async ({ page, world }, n: number) => {
  const me = world.cast.get('I')
  me.password = passwordOf(n, `${world.tag}r${world.opened.length}`)
  await field(page, 'New password').fill(me.password)
  await field(page, 'Repeat it').fill(me.password)
})

When('I enter a new password of {int} characters and repeat a different one', async ({ page, world }, n: number) => {
  await field(page, 'New password').fill(passwordOf(n, `${world.tag}a`))
  await field(page, 'Repeat it').fill(passwordOf(n, `${world.tag}b`))
})

Then('I can sign in with the new password', async ({ world }) => {
  await expect(seed.signIn(world.installation, world.cast.get('I'))).resolves.toHaveProperty('token')
})

// --- My account ---

When('I change my name and press {string}', async ({ page, world }, button: string) => {
  const me = world.cast.get('I')
  me.name = world.cast.get('another person').name
  await field(page, 'Name').fill(me.name)
  await pressable(page, button).click()
})

Then('the menu bar shows my new name', async ({ page, world }) => {
  await expect(page.getByRole('banner').getByText(world.cast.get('I').name)).toBeVisible()
})

/** The address "I" moves to in a scenario that changes it. */
const newAddress = (world: World) => tagged(world.cast.get('another person').email, `${world.tag}n`)

When('I change my email, enter my current password and press {string}', async ({ page, world }, button: string) => {
  await field(page, 'Email').fill(newAddress(world))
  await field(page, 'Current password').fill(world.cast.get('I').password)
  await pressable(page, button).click()
  await expect(page.getByText('New address, not confirmed yet')).toBeVisible()
})

/** The value of a row in the account summary. */
const summary = (page: Page, label: string) =>
  page.getByRole('term').filter({ hasText: new RegExp(`^${label}$`) }).locator('xpath=following-sibling::*[1]')

Then('my account still shows my old email', async ({ page, world }) => {
  await expect(summary(page, 'Email')).toHaveText(world.cast.get('I').email)
})

Then('it shows the new address as not confirmed yet', async ({ page, world }) => {
  await expect(summary(page, 'New address, not confirmed yet')).toHaveText(newAddress(world))
})

When('I open the address change link sent to the new address', async ({ page, world }) => {
  await openLink(page, world, newAddress(world), 'address change')
  // The page goes to the account by itself once the address is confirmed;
  // opening another screen before that aborts one of the two navigations.
  await expect(page).toHaveURL(/\/account$/)
})

Then('my account shows the new email', async ({ page, world }) => {
  await expect(summary(page, 'Email')).toHaveText(newAddress(world))
})

When('I type a new password', async ({ page, world }) => {
  await field(page, 'New password (optional)').fill(passwordOf(14, `${world.tag}p`))
})

Then('I am asked for my current password', async ({ page }) => {
  await expect(field(page, 'Current password')).toBeVisible()
})

// --- Codes from an app ---

/** Fills the first of the six boxes, as a password manager does. */
const enterCode = (page: Page, code: string) => page.getByRole('group', { name: 'Code from your app' }).getByRole('textbox').first().fill(code)

Given('I have a confirmed account with an app set up', async ({ world }) => {
  const me = world.cast.get('I')
  world.app = await seed.app(world.installation, await seed.account(world.installation, me), me)
})

When('I set up an app with my password', async ({ page, world }) => {
  const dialog = page.getByRole('dialog', { name: 'Set up an app' })
  await field(page, 'Current password').fill(world.cast.get('I').password)
  await dialog.getByRole('button', { name: 'Continue' }).click()
  await expect(dialog.getByRole('img', { name: 'QR code with the key below' })).toBeVisible()
  world.app.secret = (await dialog.locator('code').innerText()).replace(/\s/g, '')
  await enterCode(page, appCode(world.app.secret))
  await dialog.getByRole('button', { name: 'Turn on' }).click()
})

Then('I see ten recovery codes', async ({ page }) => {
  await expect(page.getByRole('list', { name: 'Recovery codes' }).getByRole('listitem')).toHaveCount(10)
})

When('I enter a code from my app', async ({ page, world }) => {
  // The one that set the app up is used, so the next: a clock may be 30 seconds off.
  await enterCode(page, appCode(world.app.secret, 1))
})

When('I enter one of my recovery codes', async ({ page, world }) => {
  await field(page, 'Recovery code').fill(world.app.recoveryCodes[0]!)
})

Then('I can create an organisation', async ({ page, world }) => {
  const dialog = page.getByRole('dialog', { name: 'New organisation' })
  await dialog.getByLabel('Name').fill(`${organisation(0).name} ${world.tag}`)
  await dialog.getByRole('button', { name: 'Create organisation' }).click()
  await expect(page.getByRole('dialog')).toHaveCount(0)
  await expect(page.getByRole('banner').getByText(`${organisation(0).name} ${world.tag}`)).toBeVisible()
})
