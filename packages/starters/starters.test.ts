// The sites of Getting started, as a person makes them: with the commands and the files that Studio
// shows (studio/app/utils/siteSnippets.ts), the newest version of each framework, and our packages
// as npm would hold them. Each is built for production and used against the real server, in
// Chromium where it takes a browser.
//
//   pnpm test:starters                 all four
//   STARTER=astro pnpm test:starters   one of them
import { spawn } from 'node:child_process'
import { mkdirSync, mkdtempSync, readdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { dirname, join } from 'node:path'
import { chromium, type Browser } from 'playwright-core'
import { afterAll, beforeAll, describe, expect, it } from 'vitest'
import { appSnippets, contentSnippets, FRAMEWORKS, KITS, previewAddress, previewSnippets, TERMINAL, type Framework } from '../../studio/app/utils/siteSnippets.ts'
import { album, band, text } from '../../studio/test/fake.ts'
import { pack } from '../client/test/package.ts'
import { freePort, startServer } from '../client/test/server.ts'
import { startSite, startStudio } from '../client/test/site.ts'

type Starter = Exclude<Framework, 'other'>

/** What this test adds to what Studio shows: answers to the questions of the commands, and how the built site is started. */
const STARTERS: Record<Starter, { create: string; prepare?: string; program: string; args?: (port: string) => string[]; browserFiles: string }> = {
  nuxt: { create: '-- --template minimal --packageManager npm --no-gitInit', program: '.output/server/index.mjs', browserFiles: '.output/public' },
  next: { create: '', program: 'node_modules/next/dist/bin/next', args: (port) => ['start', '-H', '127.0.0.1', '-p', port], browserFiles: '.next/static' },
  astro: { create: '--yes --no-git', prepare: '--yes', program: 'dist/server/entry.mjs', browserFiles: 'dist/client' },
  // The adapter depends on where the site will live, so the build is served by Vite. Vite refuses a
  // second preview of a site, and this test has one that works and one that does not.
  sveltekit: {
    create: '--template minimal --types ts --no-add-ons --install npm',
    program: 'node_modules/vite/bin/vite.js',
    args: (port) => ['preview', '--bypass-lock', '--host', '127.0.0.1', '--port', port],
    browserFiles: '.svelte-kit/output/client',
  },
}

const all = FRAMEWORKS.filter((f) => f !== 'other')
const wanted = all.filter((f) => !process.env.STARTER || f === process.env.STARTER)
// Not a skip: a run without a site would prove nothing and look green.
if (!wanted.length) throw new Error(`STARTER must be one of ${all.join(', ')}`)

const TYPE = 'release'
const title = album(0).title
const draftTitle = album(1).title
const changedTitle = album(2).title
const danishDraft = `${draftTitle} (da)`
const heading = band(0).name
const component = { _type: 'hero', _key: 'hero1', heading }

const dir = mkdtempSync(join(tmpdir(), 'resotone-starters-'))
let server: Awaited<ReturnType<typeof startServer>>
let studio: Awaited<ReturnType<typeof startStudio>>
let browser: Browser
let env: Record<string, string>

/** Runs a command as a person would in a terminal, without the settings of this test's own npm. */
async function run(command: string, cwd: string) {
  const { PATH, HOME } = process.env
  const quiet = { CI: '1', npm_config_yes: 'true', DO_NOT_TRACK: '1', NUXT_TELEMETRY_DISABLED: '1', NEXT_TELEMETRY_DISABLED: '1', ASTRO_TELEMETRY_DISABLED: '1' }
  const child = spawn('sh', ['-c', command], { cwd, env: { PATH, HOME, ...quiet }, stdio: ['ignore', 'pipe', 'pipe'], timeout: 300_000 })
  let said = ''
  for (const out of [child.stdout, child.stderr]) out.on('data', (text) => (said += text))
  const code = await new Promise((done) => child.on('close', done))
  if (code !== 0) throw new Error(`"${command}" ended with ${code}:\n${said}`)
}

/** Makes the site as steps 4 to 6 of Getting started say, and gives its folder. */
async function make(f: Starter): Promise<string> {
  const context = { url: server.url, studio: studio.url, projectId: 'not-used', locale: 'en', type: TYPE, slug: 'home' }
  const [terminal, settings] = appSnippets(f, 'new', context)
  const ours = pack(f === 'nuxt' ? 'nuxt' : 'client', dir).file
  const { create, prepare } = KITS[f]
  const typed = new Map([[create, `${create} ${STARTERS[f].create}`], [prepare, `${prepare} ${STARTERS[f].prepare}`], [`npm install ${KITS[f].package}`, `npm install ${ours}`]])

  let cwd = join(dir, f)
  mkdirSync(cwd)
  for (const line of terminal!.code.split('\n')) {
    if (line.startsWith('cd ')) cwd = join(cwd, line.slice(3))
    else await run(typed.get(line) ?? line, cwd)
  }

  const keys = settings!.code.replace(/^(RESOTONE_(?:PREVIEW_)?TOKEN)=.*$/gm, (_, name: string) => `${name}=${env[name]}`)
  writeFileSync(join(cwd, settings!.title), keys)
  for (const { title, code } of [...contentSnippets(f, context), ...previewSnippets(f, context)]) {
    if (title === TERMINAL) throw new Error(`${f} has a command after step 4, which this test does not run`)
    const file = join(cwd, title)
    const remove = /Delete (\S+):/.exec(code)
    if (remove) rmSync(join(cwd, remove[1]!))
    mkdirSync(dirname(file), { recursive: true })
    writeFileSync(file, title === 'nuxt.config.ts' ? withConfig(readFileSync(file, 'utf8'), code) : code)
  }
  await run('npm run build', cwd)
  return cwd
}

/** Adds what Studio shows to the config the command made, and keeps the rest. */
function withConfig(made: string, shown: string): string {
  const lines = /defineNuxtConfig\(\{\n(.*)\n\}\)/s.exec(shown)![1]!
  if (!made.includes('defineNuxtConfig({')) throw new Error(`Nuxt makes another config now:\n${made}`)
  return made.replace('defineNuxtConfig({', `defineNuxtConfig({\n${lines}`)
}

beforeAll(async () => {
  ;[server, studio, browser] = await Promise.all([startServer(dir), startStudio(), chromium.launch()])
  const { edit, publish, change, move } = server
  await edit('PUT', 'settings/languages', { locales: ['en', 'da'], defaultLocale: 'en', fallback: true })
  await edit('PUT', 'settings/documents', { specialSlugs: true })
  const { id } = await edit<{ id: string }>('POST', 'components', { name: TYPE, kind: 'content_type' })
  await edit('POST', `components/${id}/fields`, { name: 'title', type: 'string', label: 'Title', i18n: true })
  await edit('POST', `components/${id}/fields`, { name: 'body', type: 'blocks', label: 'Body', allow: ['hero'] })

  const of = { type: TYPE }
  const body = [{ ...component, heading: { en: heading } }]
  const folder = await edit<{ id: string }>('POST', 'document-folders', { name: 'releases' })
  await publish('inside', { title: { en: title } }, { ...of, folderId: folder.id })
  const home = await publish('home', { title: { en: title }, body }, of)
  await change(home, { body: { title: { en: draftTitle, da: danishDraft }, body } })
  await move('old', 'new', { title: { en: title } }, of)
  await move('gammel-blå', 'ny-blå', { title: { en: title } }, of)
  env = await server.settings(studio.url)
})
afterAll(async () => {
  await browser?.close()
  studio?.stop()
  server?.stop()
  rmSync(dir, { recursive: true, force: true })
})

describe.each(wanted)('the %s site of Getting started', (f) => {
  const { program, args, browserFiles } = STARTERS[f]
  let folder: string
  let live: Awaited<ReturnType<typeof startSite>>
  const stops: (() => void)[] = []

  async function start(settings: Record<string, string>) {
    const site = await startSite(folder, program, { ...(args && { args }), env: settings })
    stops.push(site.stop)
    return site
  }
  const get = (path: string, from = live.url) => fetch(from + path, { redirect: 'manual', headers: { accept: 'text/html' } })
  /** The address Studio opens, as step 6 says to enter it. */
  const preview = (token: string, locale = 'en') => {
    const filled = { type: TYPE, slug: 'home', token: encodeURIComponent(token), locale }
    return previewAddress(f).replace(KITS[f].origin, '').replace(/\{(\w+)\}/g, (_, name: keyof typeof filled) => filled[name])
  }
  const secrets = () => [env.RESOTONE_TOKEN!, env.RESOTONE_PREVIEW_TOKEN!]

  beforeAll(async () => {
    folder = await make(f)
    const { dependencies, devDependencies } = JSON.parse(readFileSync(join(folder, 'package.json'), 'utf8')) as Record<string, object>
    console.log(`${f}: ${JSON.stringify({ ...dependencies, ...devDependencies })}`)
    live = await start(env)
  })
  afterAll(() => stops.forEach((stop) => stop()))

  it('shows the published pages, also in a folder', async () => {
    for (const path of ['/', '/home', '/releases/inside']) {
      const answer = await get(path)
      expect([path, answer.status]).toEqual([path, 200])
      const html = await answer.text()
      expect(html).toContain(title)
      expect(html).not.toMatch(/data-resotone|resotone-bridge/)
      expect(html).not.toContain(draftTitle)
    }
    expect(await (await get('/')).text()).toContain(heading)
  })

  it('shows a change at the next visit', async () => {
    const slug = `change-${f}`
    const id = await server.publish(slug, { title: { en: title } }, { type: TYPE })
    expect(await (await get(`/${slug}`)).text()).toContain(title)
    await server.change(id, { body: { title: { en: changedTitle } } })
    await server.edit('POST', `documents/${id}/publish`, {})
    expect(await (await get(`/${slug}`)).text()).toContain(changedTitle)
  })

  it('answers 404 for a page that is not there', async () => {
    for (const path of ['/nowhere', '/releases', '/releases/nowhere']) expect([path, (await get(path)).status]).toEqual([path, 404])
  })

  it('sends the visitor of a page that has moved on for good, on this site', async () => {
    for (const [from, to] of [['/old?from=mail&tag=a&tag=b', '/new?from=mail&tag=a&tag=b'], [`/${encodeURIComponent('gammel-blå')}`, `/${encodeURIComponent('ny-blå')}`]] as const) {
      const answer = await get(from)
      expect([301, 308]).toContain(answer.status)
      expect(new URL(answer.headers.get('location')!, live.url).href).toBe(live.url + to)
      // Asked for again each time: the page can move back.
      expect(answer.headers.get('cache-control')).toContain('no-cache')
    }
    for (const path of ['//other.example/old', '/%2Fother.example/old', '/\\other.example/old', '//other.example/%2e%2e/old']) {
      const location = (await get(path)).headers.get('location') ?? '/'
      expect([path, new URL(location, live.url).origin]).toEqual([path, live.url])
    }
  })

  it('shows the draft with a token, to Studio only', async () => {
    const headers = (answer: Response) => {
      expect(answer.headers.get('content-security-policy')).toBe(`frame-ancestors ${studio.url}`)
      expect(answer.headers.get('cache-control')).toContain('no-store')
      expect(answer.headers.get('referrer-policy')).toBe('no-referrer')
    }
    const token = await server.token('home', TYPE)
    const answer = await get(preview(token))
    expect(answer.status).toBe(200)
    headers(answer)
    const html = await answer.text()
    expect(html).toContain(draftTitle)
    for (const mark of ['data-resotone-path="data.title"', 'data-resotone-key="hero1"', 'data-resotone-component="hero"']) expect(html).toContain(mark)
    expect(await (await get(preview(token, 'da'))).text()).toContain(danishDraft)

    for (const wrong of ['', 'made-up', await server.token('new', TYPE)]) {
      const closed = await get(preview(wrong))
      expect(closed.status).toBe(404)
      headers(closed)
      expect(await closed.text()).not.toContain(draftTitle)
    }
  })

  it('says that it has failed when Resotone does not answer or refuses the key, and why only in the log', async () => {
    const token = await server.token('home', TYPE)
    for (const [wrong, why] of [
      [{ RESOTONE_URL: `http://127.0.0.1:${await freePort()}` }, 'could not be reached'],
      [{ RESOTONE_TOKEN: 'rk_pub_wrong', RESOTONE_PREVIEW_TOKEN: 'rk_prv_wrong' }, 'answered 401'],
    ] as const) {
      const broken = await start({ ...env, ...wrong })
      for (const path of ['/', '/old', preview(token)]) {
        const answer = await get(path, broken.url)
        expect(answer.status).toBeGreaterThanOrEqual(500)
        const body = await answer.text()
        for (const inside of [...secrets(), ...Object.values(wrong), why]) expect(body).not.toContain(inside)
      }
      expect(broken.log).toContain(why)
      for (const secret of [...secrets(), ...Object.values(wrong).filter((v) => v.startsWith('rk_')), token]) expect(broken.log).not.toContain(secret)
    }
  })

  it('has its keys in no page and no file of the browser', async () => {
    const files = readdirSync(join(folder, browserFiles), { recursive: true, withFileTypes: true }).filter((file) => file.isFile())
    const pages = await Promise.all(['/', '/nowhere', preview(await server.token('home', TYPE)), preview('made-up')].map(async (path) => (await get(path)).text()))
    const sent = [...pages, ...files.map((file) => readFileSync(join(file.parentPath, file.name), 'utf8'))]
    // The code of the preview is in one of them, so this looks in the right place.
    expect(sent.some((text) => text.includes('ResotoneBridge'))).toBe(true)
    for (const text of sent) {
      for (const secret of secrets()) expect(text).not.toContain(secret)
    }
  })

  it('gives a visitor no code for the preview', async () => {
    const page = await browser.newPage()
    const loaded: Promise<string>[] = []
    const asked: string[] = []
    page.on('request', (request) => asked.push(request.url()))
    page.on('response', (answer) => answer.request().resourceType() === 'script' && loaded.push(answer.text()))
    await page.goto(live.url, { waitUntil: 'networkidle' })
    await page.getByRole('heading', { name: title }).waitFor()
    expect(asked.filter((url) => !url.startsWith(live.url))).toEqual([])
    for (const code of [await page.content(), ...(await Promise.all(loaded))]) expect(code).not.toContain('ResotoneBridge')
    await page.close()
  })

  it('follows Studio, and Studio follows it', async () => {
    const { page, site, hear, say } = await studio.show(browser, live.url + preview(await server.token('home', TYPE)))
    const problems: string[] = []
    page.on('pageerror', (error) => problems.push(error.message))
    await hear({ type: 'ready' })

    await site.getByText(heading).click()
    await hear({ type: 'select', key: 'hero1' })

    const envelope = { type: TYPE, slug: 'home', data: { title: changedTitle }, components: [component, { _type: 'hero', _key: 'hero2', heading: text(0) }] }
    await say({ type: 'update', envelope })
    await site.getByRole('heading', { name: changedTitle }).waitFor()
    await site.getByText(text(0)).click()
    await hear({ type: 'select', key: 'hero2' })

    // No text of the starter can be typed in until the developer says which, so this does what
    // `text: true` in attrs() does.
    await site.locator('h1').evaluate((h1) => h1.setAttribute('data-resotone-text', ''))
    await say({ type: 'inline', enabled: true })
    await site.locator('h1[contenteditable]').click()
    await page.keyboard.press('End')
    await page.keyboard.type(' live')
    await hear({ type: 'text', path: 'data.title', value: `${changedTitle} live` })
    expect(problems).toEqual([])
    await page.close()
  })
})
