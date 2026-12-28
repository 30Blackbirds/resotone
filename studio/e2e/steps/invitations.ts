// Steps about invitations: sending one (arranged through the API), and what
// the invited person sees and does on the invitation screen.
import { expect } from '@playwright/test'
import { age, SUBJECTS } from '../support/mail'
import { seed } from '../support/seed'
import { field } from '../support/fields'
import { Given, Then, When } from '../support/fixtures'
import { LINKS, openLink } from './accounts'
import { pressable } from './common'

/** The inviter invites "I" to each of its organisations, as an editor of its
 *  project, and waits for each mail. */
async function invite(world: import('../support/fixtures').World, inviter: string, count: number) {
  const me = world.cast.get('I')
  const sent = world.invitations.get(inviter) ?? []
  for (const { org, project } of (world.workspaces.get(inviter) ?? []).slice(0, count)) {
    const inv = await seed.invite(world.installation, world.session(inviter), org, me.email, project, 'editor')
    sent.push({ id: inv.id, org })
  }
  world.invitations.set(inviter, sent)
  await seed.linkToken(me.email, SUBJECTS.invitation, LINKS.invitation!.path, sent.length)
}

Given('{string} invited me as an editor of the project', async ({ world }, inviter: string) => {
  await invite(world, inviter, 1)
})

Given('{string} invited me as an editor in both organisations', async ({ world }, inviter: string) => {
  await invite(world, inviter, 2)
})

Given('the invitation is past its lifetime', async ({ world }) => {
  await age('invitations', world.cast.get('I').email)
})

Given('{string} withdrew the invitation', async ({ world }, inviter: string) => {
  const [first] = world.invitations.get(inviter) ?? []
  if (!first) throw new Error(`"${inviter}" sent no invitation`)
  await seed.withdraw(world.installation, world.session(inviter), first.org, first.id)
})

Given('I accepted the invitation', async ({ world }) => {
  const me = world.cast.get('I')
  const session = await seed.account(world.installation, me)
  world.sessions.set('I', session)
  const token = await seed.linkToken(me.email, SUBJECTS.invitation, LINKS.invitation!.path)
  await seed.accept(world.installation, session, token)
})

Then('I see the heading "Join" with the organisation\'s name', async ({ page, world }) => {
  await expect(page.getByRole('heading', { name: `Join ${world.workspace('the inviter').org.name}` })).toBeVisible()
})

Then('I see that {string} invited me to edit the project as an editor', async ({ page, world }, inviter: string) => {
  const who = world.cast.get(inviter).name
  const { project } = world.workspace(inviter)
  await expect(page.getByText(`${who} invited you to edit ${project.name} as an editor.`)).toBeVisible()
})

Then('I see my email on the invitation', async ({ page, world }) => {
  await expect(page.getByText(world.cast.get('I').email, { exact: true })).toBeVisible()
})

When('I enter my password and press {string}', async ({ page, world }, button: string) => {
  await field(page, 'Password').fill(world.cast.get('I').password)
  await pressable(page, button).click()
})

Then('I am an editor of the project', async ({ world }) => {
  const session = await seed.signIn(world.installation, world.cast.get('I'))
  const { org, project } = world.workspace('the inviter')
  const me = await seed.me(world.installation, session)
  const role = me.orgs.find((o) => o.id === org.id)?.projects.find((p) => p.id === project.id)?.role
  expect(role).toBe('editor')
})

Then('the {string} field holds my email and cannot be changed', async ({ page, world }, label: string) => {
  await expect(field(page, label)).toHaveValue(world.cast.get('I').email)
  await expect(field(page, label)).toBeDisabled()
})

When('I fill in my name and my password and press {string}', async ({ page, world }, button: string) => {
  const me = world.cast.get('I')
  await field(page, 'Name').fill(me.name)
  await field(page, 'Password').fill(me.password)
  await pressable(page, button).click()
})

Then('I am asked to switch account', async ({ page, world }) => {
  await expect(page.getByText(`You are signed in as ${world.cast.get(world.inBrowser ?? 'someone else').email}`, { exact: false })).toBeVisible()
  await expect(page.getByRole('button', { name: /switch account/i })).toBeVisible()
})

When('I open my pending invitations', async ({ page }) => {
  await page.getByRole('banner').getByRole('button', { name: /invitations/i }).click()
})

When('I decline the invitation of {string}', async ({ page, world }, inviter: string) => {
  const { org } = world.workspace(inviter)
  await page.getByRole('listitem').filter({ hasText: org.name }).getByRole('button', { name: 'Decline' }).click()
})

Then('the invitation of {string} is no longer pending', async ({ page, world }, inviter: string) => {
  await expect(page.getByRole('listitem').filter({ hasText: world.workspace(inviter).org.name })).toHaveCount(0)
})

When('{string} invites me as an editor of the project on the members page', async ({ page, world }, inviter: string) => {
  await page.getByRole('banner').getByRole('link', { name: 'Members' }).click()
  await pressable(page, 'Invite member').click()
  const dialog = page.getByRole('dialog')
  await dialog.getByLabel('Email').fill(world.cast.get('I').email)
  await dialog.getByLabel(world.workspace(inviter).project.name).selectOption('editor')
  await dialog.getByRole('button', { name: 'Send invitation' }).click()
})

Then('the members page shows me as invited, as an editor of the project of {string}', async ({ page, world }, inviter: string) => {
  const row = page.getByRole('row').filter({ hasText: world.cast.get('I').email })
  await expect(row).toContainText('Invited')
  await expect(row).toContainText(`${world.workspace(inviter).project.name}, editor`)
})

When('I open the invitation link', async ({ page, world }) => {
  await openLink(page, world, world.cast.get('I').email, 'invitation')
})
