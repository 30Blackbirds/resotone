// The module as npm would hold it: packed, installed from the file in a Nuxt site, built for
// production and run against the real server. The site's files are the examples of the README and of
// docs/nuxt.md, with a menu around them.
import { execFile, execFileSync, spawn } from 'node:child_process'
import { createHash } from 'node:crypto'
import { mkdirSync, mkdtempSync, readdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { createServer, type Server } from 'node:http'
import type { AddressInfo } from 'node:net'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { promisify } from 'node:util'
import { chromium, type Browser, type Frame } from 'playwright-core'
import { afterAll, beforeAll, describe, expect, it } from 'vitest'
import { parse, stringify } from 'yaml'
import { album, band, text } from '../../../studio/test/fake.ts'
import { pack, packageManager, writeExamples } from '../../client/test/package.ts'
import { freePort, REPO, startServer } from '../../client/test/server.ts'

const dir = mkdtempSync(join(tmpdir(), 'resotone-nuxt-'))
const site = join(dir, 'site')
const NUXT = join(site, 'node_modules/nuxt/bin/nuxt.mjs')
const title = album(0).title
const draftTitle = album(1).title
const changedTitle = album(2).title
const danish = `${title} (da)`
const postTitle = band(0).name
const hidden = text(0)

let server: Awaited<ReturnType<typeof startServer>>
let files: string[]
let env: Record<string, string>
/** The page Studio is: it shows the preview in a frame, and talks to it. */
let studio: Server
let livePage: string
let browser: Browser
const stops: (() => void)[] = []

/** Starts the site that was built, and gives its address and what it has logged. */
async function startSite(settings: Record<string, string>) {
  const port = await freePort()
  const url = `http://127.0.0.1:${port}`
  const running = spawn(process.execPath, [join(site, '.output/server/index.mjs')], { env: { ...settings, HOST: '127.0.0.1', PORT: String(port) } })
  stops.push(() => running.kill())
  const seen = { url, log: '' }
  for (const out of [running.stdout, running.stderr]) out.on('data', (line) => (seen.log += line))
  for (let tries = 0; !(await fetch(`${url}/_nuxt/`).then(() => true, () => false)); tries++) {
    if (running.exitCode !== null || tries === 100) throw new Error(`the site did not start:\n${seen.log}`)
    await new Promise((done) => setTimeout(done, 100))
  }
  return seen
}

interface Locked { specifier: string; version: string }
interface Lockfile {
  importers: Record<string, { dependencies?: Record<string, Locked>; devDependencies: Record<string, Locked> }>
  packages: Record<string, object>
  snapshots: Record<string, object>
}

/**
 * Installs the packed file in the site, with the versions of packages/pnpm-lock.yaml. The lockfile
 * is complete, so pnpm looks nothing up, and no new release gets in.
 */
function install(file: string) {
  const lock = parse(readFileSync(join(REPO, 'packages/pnpm-lock.yaml'), 'utf8')) as Lockfile
  const { nuxt, vue, 'vue-tsc': checker } = lock.importers.nuxt!.devDependencies as Record<string, Locked>
  const { typescript } = lock.importers['.']!.devDependencies as Record<string, Locked>
  const specifier = `file:${file}`
  const dependencies = { '@resotone/nuxt': { specifier, version: `${specifier}(nuxt@${nuxt!.specifier})(vue@${vue!.specifier})` }, nuxt: nuxt!, vue: vue!, 'vue-tsc': checker!, typescript: typescript! }
  lock.importers = { '.': { dependencies, devDependencies: {} } }
  const integrity = `sha512-${createHash('sha512').update(readFileSync(file)).digest('base64')}`
  lock.packages[`@resotone/nuxt@${specifier}`] = { resolution: { integrity, tarball: specifier }, version: '0.0.0' }
  lock.snapshots[`@resotone/nuxt@${dependencies['@resotone/nuxt'].version}`] = { dependencies: { nuxt: nuxt!.version, vue: vue!.version } }
  writeFileSync(join(site, 'pnpm-lock.yaml'), stringify(lock))
  const wanted = Object.fromEntries(Object.entries(dependencies).map(([name, { specifier }]) => [name, specifier]))
  writeFileSync(join(site, 'package.json'), JSON.stringify({ private: true, type: 'module', packageManager, dependencies: wanted }))
  execFileSync('pnpm', ['install', '--offline', '--frozen-lockfile', '--ignore-workspace'], { cwd: site, stdio: 'pipe' })
}

let live: Awaited<ReturnType<typeof startSite>>

const get = (path: string, from = live.url) => fetch(from + path, { redirect: 'manual', headers: { accept: 'text/html' } })
const preview = async (slug: string, token?: string) => `/preview/page/${slug}?token=${encodeURIComponent(token ?? (await server.token(slug)))}&locale=en`

beforeAll(async () => {
  studio = createServer((request, answer) => {
    const shown = new URL(request.url!, 'http://studio').searchParams.get('show')
    answer.setHeader('Content-Type', 'text/html').end(`<iframe src="${shown?.replaceAll('&', '&amp;')}" width="800" height="600"></iframe>
      <script>window.heard = []; addEventListener('message', (e) => heard.push(e.data))</script>`)
  }).listen(0, '127.0.0.1')

  const packed = pack('nuxt', dir)
  files = packed.files
  mkdirSync(site)
  const examples = writeExamples(site, 'packages/nuxt/README.md', 'docs/nuxt.md')
  if (examples.length !== 5) throw new Error(`the guides have other examples: ${examples.join()}`)
  writeFileSync(join(site, 'app/app.vue'), `<template>
  <nav><NuxtLink v-for="to in ['/live', '/releases/inside', '/old', '/nowhere']" :key="to" :to="to">{{ to }}</NuxtLink></nav>
  <NuxtPage />
</template>`)
  // As `nuxt init` writes it.
  writeFileSync(join(site, 'tsconfig.json'), JSON.stringify({ files: [], references: ['app', 'server', 'shared', 'node'].map((part) => ({ path: `./.nuxt/tsconfig.${part}.json` })) }))
  install(packed.file)

  const build = () =>
    promisify(execFile)(process.execPath, [NUXT, 'build'], {
      cwd: site,
      // Settings of the machine that builds. None of them may be in what it makes.
      env: { PATH: process.env.PATH, HOME: process.env.HOME, NUXT_TELEMETRY_DISABLED: '1', RESOTONE_URL: 'http://build-url.invalid', RESOTONE_TOKEN: 'build-key', RESOTONE_PREVIEW_TOKEN: 'build-preview-key', RESOTONE_STUDIO: 'http://build-studio.invalid' },
    }).catch((error: { stdout: string; stderr: string }) => Promise.reject(new Error(error.stdout + error.stderr)))
  ;[server] = await Promise.all([startServer(dir), build()])

  const { edit, publish } = server
  await edit('PUT', 'settings/languages', { locales: ['en', 'da'], defaultLocale: 'en', fallback: true })
  await edit('PUT', 'settings/documents', { specialSlugs: true })
  const { components } = await edit<{ components: { id: string; name: string; kind: string }[] }>('GET', 'components')
  const type = async (name: string) => components.find((c) => c.name === name && c.kind === 'content_type') ?? (await edit<{ id: string }>('POST', 'components', { name, kind: 'content_type' }))
  for (const name of ['page', 'post', 'answers']) await edit('POST', `components/${(await type(name)).id}/fields`, { name: 'title', type: 'string', label: 'Title', i18n: true })

  const folder = await edit<{ id: string }>('POST', 'document-folders', { name: 'releases' })
  await publish('inside', { title: { en: title } }, { folderId: folder.id })
  await publish('home', { title: { en: title } })
  livePage = await publish('live', { title: { en: title, da: danish }, body: [{ _type: 'hero', _key: 'hero1', heading: { en: title } }] })
  await server.change(livePage, { body: { title: { en: draftTitle, da: `${draftTitle} (da)` }, body: [{ _type: 'hero', _key: 'hero1', heading: { en: draftTitle } }] } })
  await server.move('old', 'new', { title: { en: title } })
  await server.move('gammel-blå', 'ny-blå', { title: { en: title } })
  await server.move('first-post', 'post', { title: { en: postTitle } }, { type: 'post' })
  await publish('right', { title: { en: hidden } }, { type: 'answers' })

  env = await server.settings(`http://127.0.0.1:${(studio.address() as AddressInfo).port}`)
  ;[live, browser] = await Promise.all([startSite(env), chromium.launch()])
})
afterAll(async () => {
  await browser?.close()
  for (const stop of stops) stop()
  studio?.close()
  server?.stop()
  rmSync(dir, { recursive: true, force: true })
})

describe('the package', () => {
  it('holds the built files of the module and of the client, and nothing else', () => {
    const module = ['module', 'runtime/address', 'runtime/attrs', 'runtime/page', ...['draft', 'headers', 'page', 'resotone'].map((f) => `runtime/server/${f}`)].map((f) => `nuxt/src/${f}`)
    const client = ['attrs', 'bridge', 'client', 'index', 'server-only-message', 'types'].map((f) => `client/src/${f}`)
    const built = [...module, ...client].flatMap((f) => [`dist/${f}.d.ts`, `dist/${f}.js`])
    expect(files).toEqual([...built, 'README.md', 'package.json'].map((f) => `package/${f}`).sort())
  })

  it('brings no other package with it', () => {
    const manifest = JSON.parse(readFileSync(join(site, 'node_modules/@resotone/nuxt/package.json'), 'utf8')) as { dependencies?: object; peerDependencies: object }
    expect(manifest.dependencies).toBeUndefined()
    expect(Object.keys(manifest.peerDependencies)).toEqual(['nuxt', 'vue'])
  })

  it('has types that the examples of the README and the guide fit', async () => {
    const check = (more = '') => {
      writeFileSync(join(site, 'app/wrong.ts'), more)
      return promisify(execFile)(process.execPath, [NUXT, 'typecheck'], { cwd: site }).then(() => '', (error: { stdout: string; stderr: string }) => error.stdout + error.stderr)
    }
    expect(await check()).toBe('')
    // The same check sees a mistake, so the types are there and not "any".
    expect(await check("export const wrong = async (): Promise<number> => (await useResotonePage<{ title: string }>('live')).value.data.title\nexport const marks: number = resotoneAttrs({})")).toMatch(/'string' is not assignable to type 'number'[^]*Record<string, string>/)
  })
})

describe('a visitor', () => {
  it('gets a published page, made on the server', async () => {
    for (const path of ['/live', '/', '/releases/inside', '/live/']) {
      const answer = await get(path)
      expect([path, answer.status]).toEqual([path, 200])
      const html = await answer.text()
      expect(html).toContain(`<h1>${title}</h1>`)
      expect(html).not.toContain('data-resotone')
      expect(html).not.toContain(draftTitle)
    }
    expect(await (await get('/blog/post')).text()).toContain(`<h1>${postTitle}</h1>`)
  })

  it('gets a 404 for a page that is not there', async () => {
    for (const path of ['/nowhere', '/releases', '/blog/live', '/%E0%A4%A', '/preview/live']) expect([path, (await get(path)).status]).toEqual([path, 404])
  })

  it('is sent on for good from the old address of a page, on this site', async () => {
    const from = async (path: string) => {
      const answer = await get(path)
      // Asked for again each time: the page can move back.
      expect(answer.headers.get('cache-control')).toBe('no-cache')
      return [answer.status, answer.headers.get('location')]
    }
    expect(await from('/old?from=mail&tag=a&tag=b')).toEqual([301, '/new?from=mail&tag=a&tag=b'])
    expect(await from('/blog/first-post')).toEqual([301, '/blog/post'])
    expect(await from('/da/old')).toEqual([301, '/da/new'])
    expect(await from(`/${encodeURIComponent('gammel-blå')}`)).toEqual([301, `/${encodeURIComponent('ny-blå')}`])
    for (const path of ['//other.example/old', '/%2Fother.example/old', '/\\other.example/old']) expect((await get(path)).headers.get('location') ?? '/').toMatch(/^\/(?![/\\])/)
  })

  it('gets another language, for a page or for the whole site', async () => {
    expect(await (await get('/da/live')).text()).toContain(`<h1>${danish}</h1>`)
    expect(await (await get('/da/new')).text()).toContain('Some of this page is not translated.')
    const inDanish = await startSite({ ...env, RESOTONE_LOCALE: 'da' })
    expect(await (await get('/live', inDanish.url)).text()).toContain(`<h1>${danish}</h1>`)
  })

  it('reads the types the site shows, and no others', async () => {
    const data = async (path: string) => {
      const answer = await get(`/_resotone/${path}`)
      return [answer.status, await answer.text()] as const
    }
    expect((await data('page/post/post'))[1]).toContain(postTitle)
    // It is published, and the key of the site opens it.
    const direct = await fetch(`${server.url}/delivery/v1/answers/right`, { headers: { Authorization: `Bearer ${env.RESOTONE_TOKEN}` } })
    expect(await direct.text()).toContain(hidden)
    for (const path of ['page/answers/right', 'page/page/..%2Fanswers%2Fright', 'page/by-id/page', 'page/singleton/Header', 'page/page/', `page/preview/page/live?token=${await server.token('live')}`, 'draft/answers/right', 'draft/page/live']) {
      const [status, body] = await data(path)
      expect([path, status]).toEqual([path, 404])
      expect(body).not.toMatch(new RegExp(`${hidden}|${draftTitle}`))
    }
  })
})

describe('a preview', () => {
  const headers = (answer: Response) => ['content-security-policy', 'cache-control', 'referrer-policy'].map((name) => answer.headers.get(name))
  const expected = () => [`frame-ancestors ${env.RESOTONE_STUDIO}`, 'no-store', 'no-referrer']

  it('shows the draft with a token, marked up for Studio', async () => {
    const answer = await get(await preview('live'))
    expect(answer.status).toBe(200)
    expect(headers(answer)).toEqual(expected())
    const html = await answer.text()
    expect(html).toContain(`<h1 data-resotone-path="data.title" data-resotone-text>${draftTitle}</h1>`)
    expect(html).toContain('data-resotone-key="hero1" data-resotone-component="hero"')
    expect(await (await get((await preview('live')).replace('locale=en', 'locale=da'))).text()).toContain(`${draftTitle} (da)</h1>`)
  })

  it('shows nothing without a token that fits, and has the headers all the same', async () => {
    const other = await server.token('new')
    for (const path of ['/preview/page/live', await preview('live', 'made-up'), await preview('live', other), await preview('nowhere', other)]) {
      const answer = await get(path)
      expect([path, answer.status]).toEqual([path, 404])
      expect(headers(answer)).toEqual(expected())
      const html = await answer.text()
      expect(html).toContain('Open the preview from Studio')
      expect(html).not.toContain(draftTitle)
    }
  })

  it('is in no cache, though the site keeps all its pages in one, however the address is written', async () => {
    const path = await preview('live')
    const written = [path, `/${path}`, path.replace('/preview', '/%70review'), path.replace('/page/', '//page/'), path.replace('/live', '/live/')]
    const route = path.replace('/preview/', '/_resotone/draft/')
    for (const asked of [...written, route]) await get(asked)
    await server.change(livePage, { body: { title: { en: changedTitle }, body: [] } })
    let drafts = 0
    for (const asked of written) {
      const answer = await get(asked)
      const html = await answer.text()
      expect(html).not.toContain(draftTitle)
      if (!html.includes(changedTitle)) continue
      expect([asked, ...headers(answer)]).toEqual([asked, ...expected()])
      drafts++
    }
    expect(drafts).toBeGreaterThan(0)
    const answer = await get(route)
    expect(answer.headers.get('cache-control')).toBe('no-store')
    expect(await answer.text()).toContain(changedTitle)
    // A published page is kept, so the cache does work.
    expect((await get('/live')).headers.get('cache-control')).toContain('s-maxage=60')
  })
})

describe('when Resotone does not answer', () => {
  it('says 503, and why only in the log', async () => {
    const down = `http://127.0.0.1:${await freePort()}`
    const token = await server.token('live')
    for (const [wrong, why] of [
      [{ RESOTONE_URL: down }, 'could not be reached'],
      [{ RESOTONE_TOKEN: 'rk_pub_wrong', RESOTONE_PREVIEW_TOKEN: 'rk_prv_wrong' }, 'answered 401'],
      [{ RESOTONE_URL: '', RESOTONE_STUDIO: '' }, 'url is not set'],
    ] as const) {
      const broken = await startSite({ ...env, ...wrong })
      for (const path of ['/live', await preview('live', token), '/_resotone/page/page/live', `/_resotone/draft/page/live?token=${token}`]) {
        const answer = await get(path, broken.url)
        expect([why, path, answer.status]).toEqual([why, path, 503])
        if (path.includes('draft') || path.startsWith('/preview')) expect(answer.headers.get('cache-control')).toBe('no-store')
        const body = await answer.text()
        for (const inside of [server.url, down, 'rk_p', why]) expect(body).not.toContain(inside)
        if (path.startsWith('/_resotone')) expect(body).not.toContain(token)
      }
      expect(broken.log).toContain(`[@resotone/nuxt] Resotone`)
      expect(broken.log).toContain(why)
      for (const secret of [token, 'rk_p', env.RESOTONE_TOKEN!]) expect(broken.log).not.toContain(secret)
    }
  })
})

describe('the keys', () => {
  it('are in no page, no data and no file of the browser', async () => {
    const assets = readdirSync(join(site, '.output/public'), { recursive: true, withFileTypes: true }).filter((f) => f.isFile())
    expect(assets.length).toBeGreaterThan(5)
    const shown = await Promise.all(['/live', '/nowhere', '/live/_payload.json', '/_resotone/page/page/live', await preview('live'), await preview('live', 'made-up')].map(async (path) => (await get(path)).text()))
    for (const text of [...shown, ...assets.map((f) => readFileSync(join(f.parentPath, f.name), 'utf8'))]) {
      for (const secret of [env.RESOTONE_TOKEN!, env.RESOTONE_PREVIEW_TOKEN!]) expect(text).not.toContain(secret)
    }
    // What the build was started with is nowhere: the server reads its settings when it starts.
    for (const file of readdirSync(join(site, '.output'), { recursive: true, withFileTypes: true }).filter((f) => f.isFile() && !f.parentPath.includes('node_modules'))) {
      expect(readFileSync(join(file.parentPath, file.name), 'utf8')).not.toMatch(/build-key|build-preview-key|build-url|build-studio/)
    }
  })
})

describe('in a browser', () => {
  const heading = (at: Frame) => at.locator('h1')

  it('a visitor goes from page to page, and loads no code for the preview', async () => {
    const page = await browser.newPage()
    const loaded: Promise<string>[] = []
    const asked: string[] = []
    page.on('request', (request) => asked.push(request.url()))
    page.on('response', (answer) => answer.url().endsWith('.js') && loaded.push(answer.text()))
    await page.goto(`${live.url}/live`, { waitUntil: 'networkidle' })
    for (const [link, address] of [['/releases/inside', '/releases/inside'], ['/old', '/new'], ['/live', '/live']] as const) {
      await page.getByRole('link', { name: link }).click()
      await page.waitForURL(live.url + address)
      await page.getByRole('heading', { name: title }).waitFor()
    }
    await page.getByRole('link', { name: '/nowhere' }).click()
    await page.getByRole('heading', { name: '404' }).waitFor()
    await page.waitForLoadState('networkidle')
    expect(asked.filter((url) => !url.startsWith(live.url))).toEqual([])
    expect(asked.some((url) => url.includes('/_resotone/page/page/'))).toBe(true)
    expect(loaded.length).toBeGreaterThan(1)
    for (const code of await Promise.all(loaded)) expect(code).not.toContain('ResotoneBridge')
    await page.close()
  })

  it('a change in Studio is drawn on the preview, until the preview is left', async () => {
    const page = await browser.newPage()
    const show = (path: string) => page.goto(`${env.RESOTONE_STUDIO}/?show=${encodeURIComponent(live.url + path)}`)
    await show('/preview/page/live')
    await page.frameLocator('iframe').getByText('Open the preview from Studio').first().waitFor()

    await show(await preview('live'))
    const heard = (type: string) => page.waitForFunction((type) => (window as unknown as { heard: { type: string }[] }).heard.some((m) => m.type === type), type)
    const say = (message: object) => page.evaluate((message) => window.frames[0]!.postMessage({ source: 'resotone-studio', v: 2, ...message }, '*'), message)
    const site = page.frames()[1]!
    await heard('ready')

    const envelope = { type: 'page', slug: 'live', data: { title: postTitle }, components: [] }
    await say({ type: 'update', envelope })
    await site.getByRole('heading', { name: postTitle }).waitFor()

    await site.getByRole('link', { name: '/live' }).click()
    await site.getByRole('heading', { name: title }).waitFor()
    await say({ type: 'update', envelope })
    await say({ type: 'ping', id: 1 })
    await page.waitForTimeout(300)
    expect(await heading(site).innerText()).toBe(title)
    expect(await site.locator('[data-resotone-overlay], [data-resotone-path]').count()).toBe(0)
    expect(await page.evaluate(() => (window as unknown as { heard: { type: string }[] }).heard.filter((m) => m.type === 'pong'))).toEqual([])
    await page.close()
  })
})
