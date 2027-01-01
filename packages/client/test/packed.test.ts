// The package as npm would hold it: packed, installed from the file in a site
// of its own, and used against the real server. The site's files are the examples of
// the README and of docs/client.md.
import { execFile, execFileSync } from 'node:child_process'
import { mkdirSync, mkdtempSync, readdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { promisify } from 'node:util'
import { build } from 'vite'
import { afterAll, beforeAll, describe, expect, it } from 'vitest'
import { album, richText, text } from '../../../studio/test/fake.ts'
import { png } from '../../../studio/test/png.ts'
import type { Page } from '../src/types.ts'
import { REPO, startServer } from './server.ts'
import { surprises, typeNamed } from './shape.ts'

const PACKAGE = join(REPO, 'packages/client')
const dir = mkdtempSync(join(tmpdir(), 'resotone-client-'))
const site = join(dir, 'site')
let server: Awaited<ReturnType<typeof startServer>>
let files: string[]
let env: Record<string, string>

const title = album(0).title
const draftTitle = album(1).title
const words = text(0)

/** What an expression gives in the site, run by Node.js alone. `extra` changes the site's settings. */
async function inSite<T = Page | null>(expression: string, extra: Record<string, string> = {}): Promise<T> {
  const program = `
    const { resotone } = await import('./resotone.ts')
    const { show } = await import('./page.ts')
    const { preview } = await import('./preview.ts')
    const { settings } = await import('./languages.ts')
    const { statusOf } = await import('./errors.ts')
    const { marks } = await import('./components.ts')
    const { attrs, start } = await import('@resotone/client/bridge')
    const seen = async (answer) => ({ status: answer.status, headers: Object.fromEntries(answer.headers), body: await answer.text() })
    console.log(JSON.stringify(await (${expression})))`
  const { stdout } = await promisify(execFile)(process.execPath, ['--input-type=module', '-e', program], { cwd: site, env: { ...env, ...extra } })
  return JSON.parse(stdout) as T
}

interface Seen {
  status: number
  headers: Record<string, string>
  body: string
}

/** Makes a page and publishes it. */
async function page(slug: string, body: object, folderId?: string): Promise<string> {
  const { id } = await server.edit<{ id: string }>('POST', 'documents', { type: 'page', title: slug, slug, body, ...(folderId && { folderId }) })
  await server.edit('POST', `documents/${id}/publish`, {})
  return id
}

/** Changes the draft of a page. */
async function change(id: string, what: object) {
  const { version } = await server.edit<{ version: number }>('GET', `documents/${id}/draft`)
  await server.edit('PUT', `documents/${id}/draft`, { ...what, baseVersion: version })
}

beforeAll(async () => {
  // The site: the package from its file, and the files of the README.
  execFileSync('pnpm', ['build'], { cwd: PACKAGE, stdio: 'pipe' })
  const packed = JSON.parse(execFileSync('pnpm', ['pack', '--json', '--pack-destination', dir], { cwd: PACKAGE, encoding: 'utf8' })) as { filename: string }
  files = execFileSync('tar', ['-tzf', packed.filename], { encoding: 'utf8' }).trim().split('\n').sort()
  mkdirSync(site)
  const { packageManager } = JSON.parse(readFileSync(join(REPO, 'packages/package.json'), 'utf8')) as { packageManager: string }
  const dependencies = { '@resotone/client': `file:${packed.filename}` }
  writeFileSync(join(site, 'package.json'), JSON.stringify({ private: true, type: 'module', packageManager, dependencies }))
  execFileSync('pnpm', ['install', '--offline', '--ignore-workspace'], { cwd: site, stdio: 'pipe' })
  for (const guide of [join(PACKAGE, 'README.md'), join(REPO, 'docs/client.md')]) {
    for (const [, name, code] of readFileSync(guide, 'utf8').matchAll(/```ts\n\/\/ (\S+)\n(.*?)```/gs)) writeFileSync(join(site, name!), code!)
  }

  // The project: what an editor and a developer would have made.
  server = await startServer(dir)
  const { edit } = server
  await edit('PUT', 'settings/languages', { locales: ['en', 'da'], defaultLocale: 'en', fallback: true })
  const { components } = await edit<{ components: { id: string; name: string; kind: string }[] }>('GET', 'components')
  const pages = components.find((c) => c.name === 'page' && c.kind === 'content_type')!
  for (const field of [
    { name: 'title', type: 'string', label: 'Title', i18n: true },
    { name: 'cover', type: 'asset', label: 'Cover' },
    { name: 'next', type: 'link', label: 'Next', linkKinds: ['page', 'url'], newTab: true },
    { name: 'words', type: 'richtext', label: 'Words' },
  ]) await edit('POST', `components/${pages.id}/fields`, field)

  const form = new FormData()
  form.append('file', new Blob([png(640, 480, [40, 90, 160])], { type: 'image/png' }), 'cover.png')
  const cover = await edit<{ id: string }>('POST', 'assets', form)
  await edit('PATCH', `assets/${cover.id}`, { alt: title })

  const folder = await edit<{ id: string }>('POST', 'document-folders', { name: 'releases' })
  const inFolder = await page('inside', { title: { en: title } }, folder.id)
  const live = await page('live', {
    title: { en: title, da: `${title} (da)` },
    cover: cover.id,
    next: { kind: 'page', target: inFolder, newTab: false },
    words: richText(words),
    body: [{ _type: 'hero', _key: 'hero1', heading: { en: title } }],
  })
  await change(live, { body: { title: { en: draftTitle } } })
  const moved = await page('old', { title: { en: title } })
  await change(moved, { slug: 'new' })
  await edit('POST', `documents/${moved}/publish`, {})

  const header = await edit<{ id: string }>('POST', 'components', { name: 'Header', kind: 'global' })
  await edit('POST', `components/${header.id}/fields`, { name: 'tagline', type: 'string', label: 'Tagline' })
  const { document } = await edit<{ document: { version: number } }>('GET', 'globals/Header')
  await edit('PUT', 'globals/Header/draft', { body: { tagline: words }, baseVersion: document.version })
  await edit('POST', 'globals/Header/publish', {})

  const key = async (access: string) => (await edit<{ key: string }>('POST', 'api-keys', { name: access, access })).key
  env = {
    PATH: process.env.PATH!,
    RESOTONE_URL: server.url,
    RESOTONE_TOKEN: await key('published'),
    RESOTONE_PREVIEW_TOKEN: await key('preview'),
    RESOTONE_STUDIO: 'https://studio.example.com',
  }
})
afterAll(() => {
  server?.stop()
  rmSync(dir, { recursive: true, force: true })
})

const token = async (slug: string) => (await server.edit<{ token: string }>('POST', 'preview-token', { type: 'page', slug })).token

describe('the package', () => {
  it('holds the built files and nothing else', () => {
    const built = ['bridge', 'client', 'index', 'server-only', 'server-only-message', 'types'].flatMap((f) => [`dist/${f}.d.ts`, `dist/${f}.js`])
    expect(files).toEqual([...built, 'README.md', 'package.json'].map((f) => `package/${f}`).sort())
  })

  it('brings no other package with it', () => {
    expect(readdirSync(join(site, 'node_modules')).filter((f) => !f.startsWith('.'))).toEqual(['@resotone'])
    const manifest = JSON.parse(readFileSync(join(site, 'node_modules/@resotone/client/package.json'), 'utf8')) as Record<string, unknown>
    expect(Object.keys(manifest).filter((k) => /dependencies/i.test(k))).toEqual([])
  })

  it('has types that the examples of the README and the guide fit', () => {
    const options = ['--noEmit', '--strict', '--module', 'nodenext', '--target', 'es2023', '--allowImportingTsExtensions', '--types', 'node', '--typeRoots', join(REPO, 'packages/node_modules/@types')]
    const examples = readdirSync(site).filter((f) => f.endsWith('.ts'))
    expect(examples).toHaveLength(7)
    execFileSync(process.execPath, [join(REPO, 'packages/node_modules/typescript/bin/tsc'), ...options, ...examples], { cwd: site, stdio: 'inherit' })
  })
})

describe('a site on the real server', () => {
  it('reads a published page, and its types fit', async () => {
    const page = (await inSite("resotone.page('live')"))!
    expect(page).toMatchObject({ slug: 'live', locale: 'en', status: 'published', data: { title } })
    expect(page.components).toMatchObject([{ _type: 'hero', _key: 'hero1', heading: title }])
    const { cover, next, words: rich } = page.data
    expect(surprises(page, typeNamed('Page'), 'page')).toEqual([])
    expect(surprises(cover, typeNamed('Asset'), 'cover')).toEqual([])
    expect(surprises(next, typeNamed('Link'), 'next')).toEqual([])
    expect(surprises(rich, typeNamed('RichText'), 'words')).toEqual([])
    expect(cover).toMatchObject({ kind: 'image', alt: title, width: 640, srcset: { webp: expect.any(String) } })
    expect(next).toMatchObject({ kind: 'page', page: { slug: 'releases/inside' } })
  })

  it('reads a draft with a token that is for it', async () => {
    const draft = (t: string, more = '') => `resotone.draft({ type: 'page', slug: 'live', token: ${JSON.stringify(t)} ${more} })`
    const good = await token('live')
    const page = (await inSite(draft(good)))!
    expect(page).toMatchObject({ status: 'changed', data: { title: draftTitle } })
    expect(surprises(page, typeNamed('Page'), 'page')).toEqual([])
    expect(await inSite(draft('made-up'))).toBeNull()
    expect(await inSite(draft(await token('new')))).toBeNull()
  })

  it('is told when a key is wrong, and not that there is no page', async () => {
    const good = JSON.stringify(await token('live'))
    const status = (call: string) => `${call}.then(() => 'an answer', (e) => e.status)`
    const wrong = { RESOTONE_TOKEN: 'rk_pub_wrong', RESOTONE_PREVIEW_TOKEN: 'rk_prv_wrong' }
    const draft = status(`resotone.draft({ type: 'page', slug: 'live', token: ${good} })`)
    expect(await inSite(status("resotone.page('live')"), wrong)).toBe(401)
    expect(await inSite(draft, wrong)).toBe(401)
    // The key of published content does not open drafts.
    expect(await inSite(draft, { RESOTONE_PREVIEW_TOKEN: env.RESOTONE_TOKEN! })).toBe(403)
  })

  it('gets null for a page that is not there', async () => {
    expect(await inSite("resotone.page('nowhere')")).toBeNull()
    expect(await inSite("resotone.single('Nothing')")).toBeNull()
  })

  it('finds a page that has moved, with the slug it has now', async () => {
    expect((await inSite("resotone.page('old')"))?.slug).toBe('new')
  })

  it('reads a page in a folder, by an address or its parts', async () => {
    expect((await inSite("resotone.page('releases/inside')"))?.data.title).toBe(title)
    expect((await inSite("resotone.page(['releases', 'inside'])"))?.slug).toBe('releases/inside')
  })

  it('reads another language, and is told when a text is not translated', async () => {
    const danish = await inSite("resotone.page('live', { locale: 'da' })")
    expect(danish).toMatchObject({ locale: 'da', data: { title: `${title} (da)` } })
    expect(await inSite("resotone.page('new', { locale: 'da' })")).toMatchObject({ locale: 'da', localeFallback: true, data: { title } })
  })

  it('reads the global settings', async () => {
    const header = (await inSite("resotone.single('Header')"))!
    expect(header.data.tagline).toBe(words)
    expect(surprises(header, typeNamed('Page'), 'header')).toEqual([])
  })

  it('works as the README shows', async () => {
    const shown = await inSite<Seen>("seen(await show('live'))")
    expect(shown.status).toBe(200)
    expect(JSON.parse(shown.body)).toMatchObject({ heading: title })
    expect(await inSite<Seen>("seen(await show('old'))")).toMatchObject({ status: 307, headers: { location: '/new' } })
    expect((await inSite<Seen>("seen(await show('nowhere'))")).status).toBe(404)

    const preview = (t: string) => inSite<Seen>(`seen(await preview('page', 'live', new URLSearchParams({ token: ${JSON.stringify(t)} })))`)
    const opened = await preview(await token('live'))
    expect(opened).toMatchObject({ status: 200, headers: { 'content-security-policy': 'frame-ancestors https://studio.example.com', 'cache-control': 'no-store' } })
    const { page, bridge } = JSON.parse(opened.body) as { page: Page; bridge: { src: string } }
    expect(page.data.title).toBe(draftTitle)
    for (const secret of [env.RESOTONE_TOKEN!, env.RESOTONE_PREVIEW_TOKEN!]) expect(opened.body).not.toContain(secret)
    expect(await fetch(bridge.src).then((r) => r.text())).toBe(readFileSync(join(REPO, 'internal/bridge/resotone-bridge-v2.js'), 'utf8'))
    expect((await preview('made-up')).status).toBe(404)
  })

  it('works as the guide shows', async () => {
    expect(await inSite("settings('da')")).toMatchObject({ data: { tagline: words }, untranslated: false })
    expect(await inSite("Promise.all([statusOf('live'), statusOf('nowhere')])")).toEqual([200, 404])
    expect(await inSite("statusOf('live')", { RESOTONE_TOKEN: 'rk_pub_wrong' })).toBe(503)
    expect(await inSite("[true, false].map((preview) => marks({ _type: 'hero', _key: 'hero1' }, preview))")).toEqual([{ 'data-resotone-key': 'hero1', 'data-resotone-component': 'hero' }, {}])
  })

  it('can load the bridge on the server too, where start does nothing', async () => {
    expect(await inSite("[typeof start({ src: 'x', studioOrigin: 'x', onUpdate() {} }), attrs({ path: 'data.title' })]")).toEqual(['function', { 'data-resotone-path': 'data.title' }])
  })
})

describe('the keys stay on the server', () => {
  const bundle = async (code: string) => {
    writeFileSync(join(site, 'browser.js'), code)
    const made = await build({ root: site, configFile: false, logLevel: 'silent', build: { write: false, lib: { entry: 'browser.js', formats: ['es'] } } })
    return (made as { output: { code?: string }[] }[])[0]!.output.map((o) => o.code ?? '').join('')
  }

  it('a build for a browser stops at the client', async () => {
    await expect(bundle("import { createClient } from '@resotone/client'; createClient({})")).rejects.toThrow(/createClient.*server-only\.js/s)
  })

  it('a build for a browser takes the bridge, without the client', async () => {
    const code = await bundle("export { start, attrs } from '@resotone/client/bridge'")
    expect(code).toContain('data-resotone-path')
    expect(code).not.toMatch(/Bearer|delivery\/v1/)
  })

  it('a browser that loads the client anyway is told why not', async () => {
    const load = (condition: string) => promisify(execFile)(process.execPath, ['-C', condition, '--input-type=module', '-e', "await import('@resotone/client')"], { cwd: site })
    await expect(load('browser')).rejects.toThrow('runs on its server only')
    // An edge runtime is a server, also when it says "browser" too.
    await load('workerd')
  })
})
