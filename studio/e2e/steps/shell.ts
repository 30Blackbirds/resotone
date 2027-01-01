// Steps about the menu bar (US-R100, US-R163) and Getting started (US-R300,
// US-R302, US-R306). The code it shows is
// read from the screen and run against the installation: with real keys in the
// place of the ones that are left out.
import { execFile } from 'node:child_process'
import { mkdtemp, rm, writeFile } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { promisify } from 'node:util'
import { expect, type Page } from '@playwright/test'
import { band, text } from '../../test/fake'
import { FRAMEWORKS, KITS } from '../../app/utils/siteSnippets'
import { seed, slug } from '../support/seed'
import { Then, When } from '../support/fixtures'
import { escape } from './common'
import { subject, SUMMARY, TYPE } from './content'
import { project } from './globals'

const run = promisify(execFile)
const guide = (page: Page) => page.getByRole('dialog', { name: /^Getting started over/ })
const menuItem = (page: Page, name: string) => page.getByRole('banner').getByRole('button', { name, exact: true })

When('I create a project from the New menu', async ({ page, world }) => {
  await menuItem(page, 'New').click()
  await page.getByRole('menuitem', { name: 'Project', exact: true }).click()
  await page.getByRole('dialog').getByRole('textbox', { name: 'Name', exact: true }).fill(`${band(4).name} ${world.tag}`)
  await page.getByRole('dialog').getByRole('button', { name: 'Create project', exact: true }).click()
})

Then('Getting started is open for the new project', async ({ page, world }) => {
  await expect(guide(page).getByRole('heading', { name: `Connect a site to ${band(4).name} ${world.tag}` })).toBeVisible()
})

When('I tick {string} as done', async ({ page }, step: string) => {
  const saved = page.waitForResponse((r) => r.url().endsWith('/getting-started') && r.request().method() === 'PATCH')
  await guide(page).getByRole('checkbox', { name: `Done: ${step}` }).check()
  expect((await saved).ok()).toBe(true)
})

Then('the menu bar has {string}', async ({ page }, name: string) => {
  await expect(menuItem(page, name)).toBeVisible()
})

Then('the menu bar has no {string}', async ({ page }, name: string) => {
  await expect(menuItem(page, 'Media')).toBeVisible()
  await expect(menuItem(page, name)).toHaveCount(0)
})

When('I choose {string} in the Help menu', async ({ page }, name: string) => {
  await menuItem(page, 'Help and resources').click()
  await page.getByRole('menuitem', { name, exact: true }).click()
})

// --- The menu bar ---

Then('the menu bar has every section uncut and both names readable in a window {int} wide', async ({ page, world }, width: number) => {
  await page.setViewportSize({ width, height: 900 })
  const bar = page.getByRole('banner')
  await expect(menuItem(page, 'Tags')).toBeVisible()
  for (const name of ['Getting started', 'Media', 'Global settings', 'Components', 'Lists', 'Tags']) {
    expect(await menuItem(page, name).evaluate((b) => b.scrollWidth - b.clientWidth), `${name} is cut off by`).toBeLessThanOrEqual(0)
  }
  const { org, project: p } = world.workspace('I')
  for (const name of [org.name, p.name]) {
    expect((await bar.getByRole('button', { name: new RegExp(escape(name)) }).boundingBox())!.width, `the room for ${name}`).toBeGreaterThan(75)
  }
  expect(await bar.evaluate((b) => b.scrollWidth - b.clientWidth), 'the bar runs out of the window by').toBeLessThanOrEqual(0)
})

Then('the sections are one menu in a window {int} wide', async ({ page }, width: number) => {
  await page.setViewportSize({ width, height: 900 })
  await expect(menuItem(page, 'Tags')).toBeHidden()
  await menuItem(page, 'Menu').click()
  for (const name of ['Getting started', 'Media', 'Global settings', 'Components', 'Lists', 'Tags']) {
    await expect(page.getByRole('menuitemcheckbox', { name, exact: true })).toBeInViewport()
  }
  await page.keyboard.press('Escape')
})

Then('I can select the version at the foot of the Help menu', async ({ page }) => {
  await menuItem(page, 'Help and resources').click()
  const version = page.getByText(/^Resotone v\S+ · self-hosted$/)
  await version.selectText()
  expect(await page.evaluate(() => getSelection()?.toString())).toMatch(/^Resotone v\S+ · self-hosted$/)
  expect(await version.evaluate((e) => getComputedStyle(e).userSelect || getComputedStyle(e).webkitUserSelect)).toBe('text')
})

/** The code of a step, by the number of the step. */
const codeOf = (page: Page, step: number) => guide(page).getByRole('listitem').filter({ has: page.getByRole('heading', { name: new RegExp(`^${step}\\. `) }) }).locator('pre').allInnerTexts()

/** What runs in the place of the framework: how it gives a setting to the code, and our package from its source. */
const withoutFramework = (code: string) =>
  code
    .replace(/^import \{ getSecret \} from 'astro:env\/server'$/m, 'const getSecret = (name) => process.env[name]')
    .replace(/^import (\{.*\}) from '\$app\/env\/private'$/m, 'const $1 = process.env')
    .replace("'@resotone/client'", JSON.stringify(new URL('../../../packages/client/src/index.ts', import.meta.url).href))

Then('the code for Nuxt installs our module and shows the pages of the type', async ({ page }) => {
  await guide(page).getByRole('button', { name: 'Nuxt', exact: true }).click()
  expect((await codeOf(page, 4))[0]).toMatch(/^npm install @resotone\/nuxt$/m)
  const [config, shown] = await codeOf(page, 5)
  expect(config).toContain(`resotone: { types: ['${TYPE}'] }`)
  expect(shown).toContain('await useResotonePage(')
})

Then('the code for the other frameworks gets the published page and, with a token, its draft', async ({ page, world }) => {
  const { inst, s, p } = project(world)
  const pageSlug = slug(subject(world).title, world.tag)
  const [published, preview, { token }] = await Promise.all([
    seed.deliveryKey(inst, s, p, 'Live site', 'published'),
    seed.deliveryKey(inst, s, p, 'Preview', 'preview'),
    seed.previewToken(inst, s, p, TYPE, pageSlug),
  ])
  const folder = await mkdtemp(join(tmpdir(), 'resotone-start-'))
  try {
    // A file of Nuxt runs in Nuxt only: packages/ builds that site, and every night one of each framework.
    for (const framework of FRAMEWORKS.filter((f) => f !== 'nuxt')) {
      await guide(page).getByRole('button', { name: KITS[framework].name || 'Other', exact: true }).click()
      const settings = Object.fromEntries(
        (await codeOf(page, 4)).at(-1)!.split('\n').filter((l) => /^\w+=/.test(l)).map((l) => [l.slice(0, l.indexOf('=')), l.slice(l.indexOf('=') + 1)]),
      )
      expect(settings.RESOTONE_PROJECT, framework).toBe(p.id)
      expect(settings.RESOTONE_STUDIO, framework).toBe(inst.studio)
      const env = { PATH: process.env.PATH, ...settings, RESOTONE_TOKEN: published, RESOTONE_PREVIEW_TOKEN: preview }
      const [content, draft] = [await codeOf(page, 5), await codeOf(page, 6)]
      let got: { page: Envelope; draft: Envelope; none: unknown; closed: unknown }
      if (framework === 'other') {
        const curl = async (command: string, more = {}) => JSON.parse((await run('sh', ['-c', command.replace(/^curl /, 'curl -s ')], { env: { ...env, ...more } })).stdout) as Envelope
        got = {
          page: await curl(content[0]!),
          draft: await curl(draft[0]!, { TYPE, SLUG: pageSlug, TOKEN: token, LOCALE: 'en' }),
          none: null,
          closed: null,
        }
      } else {
        const file = join(folder, `${framework}.mjs`)
        const ask = `
const [type, slug, token] = process.argv.slice(2)
console.log(JSON.stringify({
  page: await resotone.page(slug, { type }), draft: await resotone.draft({ type, slug, token }), none: await resotone.page('no-such-page', { type }),
  closed: [await resotone.draft({ type, slug }), await resotone.draft({ type, slug, token: 'made.up' }), await resotone.page('../../../api/v1/me')].find((x) => x !== null) ?? null,
}))`
        await writeFile(file, withoutFramework(content.find((c) => c.includes('createClient('))!) + ask)
        got = JSON.parse((await run(process.execPath, [file, TYPE, pageSlug, token], { env })).stdout)
      }
      expect(got.page.data.summary, framework).toBe(SUMMARY)
      expect(got.draft.data.summary, framework).toBe(text(2))
      expect(got.none, framework).toBeNull()
      expect(got.closed, `${framework} shows no draft without a valid token`).toBeNull()
    }
  } finally {
    await rm(folder, { recursive: true, force: true })
  }
})

interface Envelope {
  data: Record<string, unknown>
}
