// The starter site in examples/nuxt-grundtone as a person gets it: the folder is copied, our package
// is installed from the file npm would hold, its setup fills an empty project, and the site is built
// for production and used against the real server.
//
//   pnpm test:example
import { execFile, spawn } from 'node:child_process'
import { cpSync, mkdtempSync, readdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { randomUUID } from 'node:crypto'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { parseEnv, promisify } from 'node:util'
import axe from 'axe-core'
import { chromium, type Browser, type Page } from 'playwright-core'
import { afterAll, beforeAll, describe, expect, it } from 'vitest'
import { album, richText, text } from '../../../studio/test/fake.ts'
import { pack, writeExamples } from '../../client/test/package.ts'
import { REPO, startServer } from '../../client/test/server.ts'
import { startSite, startStudio } from '../../client/test/site.ts'

const EXAMPLE = join(REPO, 'examples/nuxt-grundtone')
const SITE_URL = 'https://site.example'
const EMAIL = 'owner@example.com'
const password = randomUUID()

const dir = mkdtempSync(join(tmpdir(), 'resotone-example-'))
const folder = join(dir, 'site')
let server: Awaited<ReturnType<typeof startServer>>
let studio: Awaited<ReturnType<typeof startStudio>>
let browser: Browser
let live: Awaited<ReturnType<typeof startSite>>
let env: Record<string, string>
let setups: string[]

// Without the rest of the settings of whoever runs the test: these packages came to npm today.
const { PATH, HOME } = process.env
const run = async (command: string, ...args: string[]) => {
  await promisify(execFile)(command, args, { cwd: folder, env: { PATH, HOME, CI: '1' }, maxBuffer: 1e8 }).catch((error) => {
    throw new Error(`"${command} ${args.join(' ')}" failed:\n${error.stdout}\n${error.stderr}`)
  })
}

/** Runs the setup as a person does, who types an email and a password. Gives what it says. */
async function setup(): Promise<string> {
  const child = spawn(process.execPath, ['setup/setup.mjs'], { cwd: folder, env: { PATH: process.env.PATH, RESOTONE_URL: server.url, RESOTONE_STUDIO: studio.url } })
  let said = ''
  for (const out of [child.stdout, child.stderr]) out.on('data', (words) => (said += words))
  child.stdin.end(`${EMAIL}\n${password}\n`)
  const code = await new Promise((done) => child.on('close', done))
  if (code !== 0) throw new Error(`the setup ended with ${code}:\n${said}`)
  return said
}

/** Makes the first person of the project, who takes an invitation as in Studio. */
async function makeOwner() {
  server.admin('org-create', '--name', 'Example', '--slug', 'example')
  server.admin('project-create', '--org', 'example', '--name', 'Site', '--id', server.project)
  const link = server.admin('invite', '--org', 'example', '--email', EMAIL, '--role', 'owner')
  const invitation = /#(?:.*=)?(\S+)$/m.exec(link)![1]
  await server.edit('POST', 'auth/accounts', { name: 'Owner', password, invitation })
}

const get = (path: string, from = live.url) => fetch(from + path, { redirect: 'manual', headers: { accept: 'text/html' } })
const html = async (path: string) => (await get(path)).text()

beforeAll(async () => {
  ;[server, studio, browser] = await Promise.all([startServer(dir), startStudio(), chromium.launch()])
  // Without what git leaves out: a folder somebody works in has keys and a build of its own.
  const ignored = /\/(node_modules|\.nuxt|\.output|\.env(\.resotone)?|package-lock\.json)$/
  cpSync(EXAMPLE, folder, { recursive: true, filter: (path) => !ignored.test(path.slice(EXAMPLE.length)) })
  const settings = JSON.parse(readFileSync(join(folder, 'package.json'), 'utf8'))
  settings.dependencies['@resotone/nuxt'] = `file:${pack('nuxt', dir).file}`
  writeFileSync(join(folder, 'package.json'), JSON.stringify(settings))

  // The block the README adds, as it says to.
  expect(writeExamples(folder, 'examples/nuxt-grundtone/README.md')).toEqual(['app/components/blocks/BlockQuote.vue'])
  const list = join(folder, 'app/components/BlockList.vue')
  const named = readFileSync(list, 'utf8').replace('  cta: BlockAction,', '$&\n  quote: BlockQuote,').replace(/^import BlockSection/m, "import BlockQuote from './blocks/BlockQuote.vue'\n$&")
  writeFileSync(list, named)

  await makeOwner()
  await Promise.all([
    run('npm', 'install', '--no-audit', '--no-fund').then(async () => {
      await run('npm', 'run', 'typecheck')
      await run('npm', 'run', 'build')
    }),
    (async () => {
      const first = await setup()
      const { id } = await server.edit<{ id: string }>('GET', 'content/page/about')
      await server.change(id, { title: album(0).title })
      setups = [first, await setup()]
    })(),
  ])
  env = { ...(parseEnv(readFileSync(join(folder, '.env'), 'utf8')) as Record<string, string>), PATH: process.env.PATH!, NUXT_PUBLIC_SITE_URL: SITE_URL }
  live = await startSite(folder, '.output/server/index.mjs', { env })
})
afterAll(async () => {
  await browser?.close()
  live?.stop()
  studio?.stop()
  server?.stop()
  rmSync(dir, { recursive: true, force: true })
})

describe('the setup', () => {
  it('adds the first time, and the second time keeps everything, also what somebody has changed', async () => {
    const lines = (said: string, word: string) => said.split('\n').filter((line) => line.startsWith(`  ${word}`))
    expect(lines(setups[0]!, 'added').length).toBeGreaterThan(10)
    expect(lines(setups[1]!, 'added')).toEqual([])
    expect(lines(setups[1]!, 'kept').length).toBeGreaterThan(10)
    for (const said of setups) expect(said).not.toContain('signed in')
    const { id } = await server.edit<{ id: string }>('GET', 'content/page/about')
    expect(await server.edit('GET', `documents/${id}/draft`)).toMatchObject({ title: album(0).title })
  })
})

describe('the built site', () => {
  it('shows a page with every block, in two languages', async () => {
    for (const [path, lang, words] of [
      ['/', 'en', ['A small room with a big echo', 'Next on stage', 'Kobber Natbus', 'Your evening', 'All 270 places, and yours.', 'What is a rider?', 'Does your band want to play here?']],
      ['/da/', 'da', ['Et lille rum med stort ekko', 'Næste på scenen', 'Kobber Natbus', 'Din aften', 'Alle 270 pladser, og din.', 'Hvad er en rider?', 'Vil dit band spille her?']],
    ] as const) {
      const answer = await get(path)
      expect([path, answer.status]).toEqual([path, 200])
      const page = await answer.text()
      expect(page).toMatch(new RegExp(`<html[^>]* lang="${lang}"`))
      for (const word of words) expect(page).toContain(word)
      expect(page.match(/<h1/g)).toHaveLength(1)
    }
  })

  it('says to search engines and to those who share it what the page is', async () => {
    const page = await html('/da/about')
    const head = page.slice(0, page.indexOf('</head>'))
    expect(head).toContain('<title>Om stedet · Ekko Klub</title>')
    expect(head).toMatch(/<meta name="description" content="[^"]+"/)
    expect(head).toMatch(/<meta property="og:image" content="http[^"]+"/)
    expect(head).toContain(`<link rel="canonical" href="${SITE_URL}/da/about"`)
    for (const [lang, path] of [['en', '/about'], ['da', '/da/about'], ['x-default', '/about']]) expect(head).toContain(`<link rel="alternate" hreflang="${lang}" href="${SITE_URL}${path}"`)
    expect(page).not.toContain('application/ld+json')

    const data = JSON.parse(/<script type="application\/ld\+json"[^>]*>(.*?)<\/script>/s.exec(await html('/'))![1]!)
    expect(data['@type']).toBe('FAQPage')
    expect(data.mainEntity.map((q: { name: string }) => q.name)).toContain('What is a rider?')
  })

  it('has the menus and the footer from the global settings', async () => {
    const part = (page: string, tag: string) => new RegExp(`<${tag} .*</${tag}>`, 's').exec(page)![0]
    const page = await html('/da/concerts')
    expect(part(page, 'header')).toMatch(/<a[^>]* href="\/da\/concerts"[^>]* aria-current="page"[^>]*>|<a[^>]* aria-current="page"[^>]* href="\/da\/concerts"/)
    expect(part(page, 'header')).toContain('href="/da/about"')
    expect(part(page, 'footer')).toContain('Aalborg, Danmark. Plads til 270.')

    const { document } = await server.edit<{ document: { version: number; body: object } }>('GET', 'globals/SiteSettings')
    await server.edit('PUT', 'globals/SiteSettings/draft', { body: { ...document.body, siteName: album(1).title }, baseVersion: document.version })
    await server.edit('POST', 'globals/SiteSettings/publish', {})
    expect(part(await html('/'), 'header')).toContain(album(1).title)
  })

  it('has images in several sizes, with their size and what they show', async () => {
    const picture = /<picture.*?<\/picture>/s.exec(await html('/'))![0]
    expect(picture).toMatch(/<source type="image\/webp" srcset="http[^"]+ \d+w, [^"]+ \d+w" sizes="[^"]+"/)
    expect(picture).toMatch(/<img[^>]* alt="Half circles[^"]+" width="\d+" height="\d+"/)
    expect(/<picture.*?<\/picture>/s.exec(await html('/da/'))![0]).toContain('alt="Halvcirkler')
  })

  it('draws the block the README adds, and leaves out one it does not know', async () => {
    const body = [{ _type: 'callout', _key: 'c', value: { en: richText(text(0)) } }, { _type: 'quote', _key: 'q', quote: { en: text(1) } }]
    await server.publish('unknown', { body })
    // What a visitor sees: the data of the page, in a script, holds all that Resotone delivers.
    const page = (await html('/unknown')).replace(/<script.*?<\/script>/gs, '')
    expect(page).toContain(`<blockquote>${text(1)}</blockquote>`)
    expect(page).not.toContain(text(0))
    expect(page).not.toContain('BlockList.vue')
  })

  it('answers 404 for a page that is not there, in the language of the address', async () => {
    for (const [path, words] of [['/nowhere', 'This page is not here'], ['/da/nowhere', 'Siden findes ikke'], ['/en', 'This page is not here']] as const) {
      const answer = await get(path)
      expect([path, answer.status]).toEqual([path, 404])
      expect(await answer.text()).toContain(words)
    }
  })

  it('sends the visitor of a page that has moved on, in the same language', async () => {
    await server.move('old', 'new', { body: [] })
    for (const [from, to] of [['/old?a=b', '/new?a=b'], ['/da/old', '/da/new']] as const) {
      const answer = await get(from)
      expect([301, 308]).toContain(answer.status)
      expect(new URL(answer.headers.get('location')!, live.url).href).toBe(live.url + to)
    }
  })

  it('answers 503 and keeps its look when Resotone does not answer', async () => {
    const alone = await startSite(folder, '.output/server/index.mjs', { env: { ...env, RESOTONE_URL: 'http://127.0.0.1:9' } })
    try {
      for (const [path, words] of [['/', 'We will be back shortly'], ['/da/about', 'Vi er snart tilbage']] as const) {
        const answer = await get(path, alone.url)
        expect([path, answer.status]).toEqual([path, 503])
        const page = await answer.text()
        expect(page).toContain(words)
        expect(page).toContain('<header')
        expect(page).not.toContain('127.0.0.1:9')
      }
    } finally {
      alone.stop()
    }
  })

  it('shows the draft with a token only, and marks every block for Studio', async () => {
    const { id } = await server.edit<{ id: string }>('GET', 'content/page/home')
    const { body } = await server.edit<{ body: { body: { _type: string; heading?: object }[] } }>('GET', `documents/${id}/draft`)
    await server.change(id, { body: { ...body, body: body.body.map((block) => (block._type === 'hero' ? { ...block, heading: { en: album(2).title } } : block)) } })
    expect(await html('/')).not.toContain(album(2).title)

    const draft = await get(await preview('home'))
    expect(draft.status).toBe(200)
    expect(draft.headers.get('content-security-policy')).toBe(`frame-ancestors ${studio.url}`)
    const page = await draft.text()
    expect(page).toContain(album(2).title)
    for (const { _type } of body.body) expect(page).toContain(`data-resotone-component="${_type}"`)
    for (const path of ['heading', 'image', 'ctaLabel']) expect(page).toContain(`data-resotone-path="components.0.${path}"`)
    expect((await get('/preview/page/home?token=made-up')).status).toBe(404)
  })

  it('gives a visitor no key and nothing of the preview', async () => {
    const keys = [env.RESOTONE_TOKEN!, env.RESOTONE_PREVIEW_TOKEN!]
    expect(keys.every((key) => key.startsWith('rk_'))).toBe(true)
    const files = readdirSync(join(folder, '.output/public'), { recursive: true, withFileTypes: true }).filter((file) => file.isFile())
    const sent = [await html('/'), await html('/nowhere'), await html(await preview('home')), ...files.map((file) => readFileSync(join(file.parentPath, file.name), 'utf8'))]
    for (const words of sent) for (const key of keys) expect(words).not.toContain(key)
    expect(await html('/')).not.toMatch(/data-resotone|resotone-bridge/)
  })
})

const preview = async (slug: string, locale = 'en') => `/preview/page/${slug}?token=${encodeURIComponent(await server.token(slug))}&locale=${locale}`

describe('in a browser', () => {
  const serious = async (page: Page) => {
    await page.evaluate(axe.source)
    const { violations } = await page.evaluate(() => (window as unknown as { axe: typeof axe }).axe.run())
    return violations.filter((v) => v.impact === 'serious' || v.impact === 'critical').map((v) => `${v.id}: ${v.nodes.map((n) => n.target).join(', ')}`)
  }

  it.each(['light', 'dark'] as const)('a phone with a %s theme: the menu by keyboard, the other language, and no serious fault', async (colorScheme) => {
    const page = await browser.newPage({ viewport: { width: 390, height: 844 }, colorScheme, reducedMotion: 'reduce' })
    const problems: string[] = []
    page.on('pageerror', (error) => problems.push(error.message))
    page.on('console', (message) => message.type() === 'error' && problems.push(message.text()))
    const asked: string[] = []
    page.on('request', (request) => asked.push(request.url()))
    await page.goto(live.url, { waitUntil: 'networkidle' })
    expect(asked.filter((url) => url.includes('bridge'))).toEqual([])
    expect(await serious(page)).toEqual([])
    // Nothing is wider than the phone.
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(390)
    const background = () => page.evaluate(() => getComputedStyle(document.body).backgroundColor)
    const first = await background()

    const press = (key: string) => page.keyboard.press(key)
    await press('Tab')
    expect(await page.evaluate(() => document.activeElement?.getAttribute('href'))).toBe('#main')
    await press('Tab')
    await press('Tab')
    const menu = page.getByRole('button', { name: 'Menu' })
    const concerts = page.getByRole('navigation', { name: 'Main' }).getByRole('link', { name: 'Concerts' })
    expect(await concerts.isVisible()).toBe(false)
    await press('Enter')
    await concerts.waitFor()
    expect(await menu.getAttribute('aria-expanded')).toBe('true')
    expect(await serious(page)).toEqual([])
    await press('Tab')
    expect(await concerts.evaluate((link) => link === document.activeElement)).toBe(true)
    await press('Escape')
    expect(await menu.evaluate((button) => button === document.activeElement)).toBe(true)
    expect(await concerts.isVisible()).toBe(false)

    await press('Enter')
    await page.getByRole('button', { name: colorScheme === 'light' ? 'Use the dark theme' : 'Use the light theme' }).click()
    await expect.poll(background).not.toBe(first)
    await page.getByRole('link', { name: 'Dansk' }).click()
    await page.getByRole('heading', { level: 1, name: 'Et lille rum med stort ekko' }).waitFor()
    expect(new URL(page.url()).pathname).toBe('/da/')
    expect(await page.evaluate(() => document.documentElement.lang)).toBe('da')
    // The choice of theme is there before the first paint of the next visit.
    await page.goto(live.url, { waitUntil: 'commit' })
    await page.locator('body').waitFor({ state: 'attached' })
    expect(await background()).not.toBe(first)
    expect(problems).toEqual([])
    await page.close()
  })

  it('in Studio a click chooses the block, and its text can be typed in', async () => {
    const { page, site, hear, say } = await studio.show(browser, live.url + (await preview('home')))
    const problems: string[] = []
    page.on('pageerror', (error) => problems.push(error.message))
    await hear({ type: 'ready' })
    for (const component of ['hero', 'feature_grid', 'rich_text', 'image', 'faq', 'cta']) {
      const block = site.locator(`[data-resotone-component="${component}"]`)
      const key = await block.getAttribute('data-resotone-key')
      await block.locator('h1, h2, h3, img').first().click()
      await hear({ type: 'select', key })
    }

    await say({ type: 'inline', enabled: true })
    const typeIn = async (path: string, words: string) => {
      const place = site.locator(`[data-resotone-path="${path}"]`)
      const before = await place.innerText()
      await place.click()
      // Not the End key, which goes to the end of a line, and a heading can have several.
      await place.evaluate((el) => (getSelection()!.selectAllChildren(el), getSelection()!.collapseToEnd()))
      await page.keyboard.type(` ${words} x`)
      await hear({ type: 'text', path, value: `${before} ${words} x` })
    }
    await typeIn('components.0.heading', 'live')
    const address = site.url()
    await typeIn('components.0.ctaLabel', 'live') // in a link, which must not be followed
    await page.keyboard.press('Space')
    await page.waitForTimeout(300)
    expect(site.url()).toBe(address)
    // In a <summary>, where a click and a space fold the answer away.
    const faq = (await site.locator('[data-resotone-path$=".questions.0.question"]').getAttribute('data-resotone-path'))!
    await typeIn(faq, 'live')
    await typeIn(faq.replace(/question$/, 'answer'), 'live')
    expect(problems).toEqual([])
    await page.close()
  })
})
