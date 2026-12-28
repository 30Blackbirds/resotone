// Steps about comments on a page: a mention, a reply and resolving (US-R128).
import { expect, type Page } from '@playwright/test'
import { text } from '../../test/fake'
import { Then, When } from '../support/fixtures'
import { mailsTo, SUBJECTS } from '../support/mail'
import { signInInBrowser } from './accounts'

const COMMENT = text(3)
const REPLY = text(4)

const panel = (page: Page) => page.getByRole('tabpanel', { name: 'Comments', exact: true })
const comment = (page: Page, words: string) => panel(page).getByRole('article').filter({ hasText: words })
const activity = (page: Page) => page.getByRole('dialog').filter({ has: page.getByRole('heading', { name: 'Activity' }) })

async function openActivity(page: Page) {
  if (!(await activity(page).isVisible())) await page.getByRole('banner').getByRole('button', { name: 'Activity', exact: true }).click()
  await expect(activity(page).getByRole('tab', { name: 'Mentions', exact: true })).toBeVisible()
}

When('I write a comment that mentions {string} from the list of members', async ({ page, world }, who: string) => {
  const { name } = world.cast.get(who)
  const box = panel(page).getByRole('textbox', { name: /^Comment on banner/ })
  await box.pressSequentially(`@${name.slice(0, 3)}`)
  await page.getByRole('listbox', { name: 'People you can mention' }).getByRole('option', { name, exact: true }).click()
  await box.pressSequentially(COMMENT)
  await expect(box).toHaveValue(`@${name} ${COMMENT}`)
  await panel(page).getByRole('button', { name: 'Comment', exact: true }).click()
  await expect(comment(page, COMMENT)).toContainText(`@${name}`)
})

When('I sign in after them in this browser', async ({ page, world }) => {
  await page.context().clearCookies()
  await signInInBrowser(page, world, 'I')
})

Then('one comment is waiting for me', async ({ page }) => {
  await expect(activity(page).getByText('1 comment for you', { exact: true })).toBeVisible()
})

When('I open the mention in Activity', async ({ page }) => {
  await openActivity(page)
  await activity(page).getByRole('tab', { name: 'Mentions', exact: true }).click()
  await activity(page).getByRole('tabpanel', { name: 'Mentions' }).getByRole('link').filter({ hasText: COMMENT }).click()
  await expect(activity(page)).toHaveCount(0)
})

Then('the page has Comments open at the comment on {string}', async ({ page }, component: string) => {
  await expect(comment(page, COMMENT)).toBeFocused()
  await expect(panel(page).getByRole('textbox', { name: new RegExp(`^Comment on ${component}`) })).toBeVisible()
})

When('I reply to the comment', async ({ page, browserName }) => {
  await panel(page).getByRole('button', { name: 'Reply', exact: true }).click()
  const box = panel(page).getByRole('textbox', { name: /^Reply/ })
  await box.fill(REPLY)
  // On a Mac, Tab alone goes past the buttons in WebKit, as it does in Safari.
  await box.press(browserName === 'webkit' && process.platform === 'darwin' ? 'Alt+Tab' : 'Tab')
  await page.keyboard.press('Enter')
})

Then('the reply is under the comment', async ({ page }) => {
  await expect(panel(page).getByRole('listitem').filter({ hasText: COMMENT })).toContainText(REPLY)
})

Then('no comment is waiting for me', async ({ page }) => {
  await openActivity(page)
  await activity(page).getByRole('tab', { name: 'Mentions', exact: true }).click()
  await expect(activity(page).getByRole('link').filter({ hasText: COMMENT })).toBeVisible()
  await expect(activity(page).getByText('1 comment for you')).toHaveCount(0)
})

When('I resolve the comment', async ({ page }) => {
  await panel(page).getByRole('button', { name: 'Resolve', exact: true }).click()
})

Then('the comment is only shown with the resolved ones', async ({ page }) => {
  await expect(comment(page, COMMENT)).toHaveCount(0)
  await panel(page).getByRole('checkbox', { name: 'Show resolved (1)' }).check({ force: true })
  await expect(comment(page, COMMENT)).toBeVisible()
})

Then('I got no mail about the comment', async ({ world }) => {
  const subjects = (await mailsTo(world.cast.get('I').email)).map((m) => m.subject)
  expect(subjects.length).toBeGreaterThan(0)
  expect(subjects.filter((x) => !SUBJECTS.confirm.test(x) && !SUBJECTS.invitation.test(x))).toEqual([])
})
