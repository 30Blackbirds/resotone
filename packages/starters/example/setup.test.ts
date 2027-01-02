// The setup of examples/nuxt-grundtone against a project in memory. The real server is in site.test.ts.
import { beforeEach, describe, expect, it } from 'vitest'
import { setUp } from '../../../examples/nuxt-grundtone/setup/content.mjs'
import sample from '../../../examples/nuxt-grundtone/setup/sample.json' with { type: 'json' }
import { album } from '../../../studio/test/fake.ts'

interface Field { name: string; allow?: string[] }
interface Component { id: string; name: string; kind: string; version: number; fields: Field[] }

/** A project as the editor API shows it: a new one has the component `page`, and nothing else. */
function fakeProject() {
  const components: Component[] = [{ id: 'page', name: 'page', kind: 'content-type', version: 1, fields: [{ name: 'body', allow: ['hero'] }] }]
  const pages = new Map<string, { id: string; title: string; status: string; body: object }>()
  const globals = new Map<string, { version: number; body?: object }>()
  const project = {
    components,
    pages,
    globals,
    languages: { chosen: false, locales: ['da'], defaultLocale: 'da', fallback: true } as Record<string, unknown>,
    addresses: [] as { name: string; url: string }[],
    images: [] as string[],
    /** Every call that changes something. */
    changes: [] as string[],
  }
  const notFound = () => Object.assign(new Error('not found'), { status: 404 })

  async function api(method: string, path: string, body: any): Promise<any> {
    if (method !== 'GET') project.changes.push(`${method} ${path}`)
    const [, id, action] = path.split('/')
    if (path === 'settings/languages') return method === 'GET' ? project.languages : (project.languages = { chosen: true, ...body })
    if (path === 'settings/preview-addresses') return method === 'GET' ? { addresses: project.addresses } : (project.addresses = body.addresses)
    if (path === 'components' && method === 'GET') return { components: structuredClone(components) }
    if (path === 'components') {
      const made = { id: body.name, version: 1, fields: [], ...body }
      components.push(made)
      if (made.kind === 'global') globals.set(made.name, { version: 0 })
      return structuredClone(made)
    }
    if (path.startsWith('components/')) {
      const component = components.find((c) => c.id === id)!
      if (action === 'fields') component.fields.push(body)
      else component.fields = body.fields
      return structuredClone(component)
    }
    if (path === 'assets') return { id: `asset-${project.images.push((body.get('file') as File).name)}` }
    if (path.startsWith('assets/')) return {}
    if (path.startsWith('content/page/')) {
      const page = pages.get(path.slice('content/page/'.length))
      if (!page) throw notFound()
      return page
    }
    if (path === 'documents') {
      pages.set(body.slug, { id: `id-${body.slug}`, title: body.title, status: 'draft', body: body.body })
      return { id: `id-${body.slug}` }
    }
    if (path.startsWith('documents/') && action === 'publish') return void ([...pages.values()].find((p) => p.id === id)!.status = 'published')
    if (path === 'globals' && method === 'GET') return { globals: [...globals].map(([name, { version }]) => ({ component: { name }, document: { version } })) }
    if (path === 'globals') return globals.set(body.name, { version: 0 })
    if (path.startsWith('globals/')) return action === 'draft' ? globals.set(id!, { version: 1, body: body.body }) : {}
    throw new Error(`the fake has no ${method} ${path}`)
  }
  return Object.assign(project, { api })
}

let project: ReturnType<typeof fakeProject>
const run = () => setUp(project.api, sample, { siteUrl: 'http://localhost:3100', log: () => {} })
beforeEach(() => void (project = fakeProject()))

describe('the setup', () => {
  it('fills a new project', async () => {
    await run()
    expect(project.languages).toMatchObject({ locales: ['en', 'da'], defaultLocale: 'en' })
    expect(project.components.map((c) => c.name)).toEqual(['page', 'faq', 'SiteSettings'])
    expect(project.components[0]!.fields).toEqual([{ name: 'body', allow: ['hero', 'faq'] }, { name: 'shareImage', type: 'asset' }])
    expect([...project.pages].map(([slug, { status }]) => [slug, status])).toEqual([['concerts', 'published'], ['about', 'published'], ['home', 'published']])
    expect([...project.globals.keys()]).toEqual(['SiteSettings', 'Header', 'Header-da', 'Footer', 'Footer-da'])
    expect(project.addresses).toEqual([{ name: 'localhost:3100', url: 'http://localhost:3100/preview/{type}/{slug}?token={token}&locale={locale}' }])
  })

  it('puts the id of each image and page where the sample names it, and uploads an image once', async () => {
    await run()
    const filled = JSON.stringify([[...project.pages.values()], [...project.globals.values()]])
    expect(filled).not.toMatch(/"(image|page):/)
    expect(filled).toContain('"target":"id-about"')
    expect(project.images.toSorted()).toEqual(['echo.png', 'room.png', 'share.png'])
  })

  it('gives every component on a page a key of its own', async () => {
    await run()
    for (const { body } of project.pages.values()) {
      const keys = (body as { body: { _key: string }[] }).body.map((c) => c._key)
      expect(new Set(keys).size).toBe(keys.length)
      expect(keys.every(Boolean)).toBe(true)
    }
  })

  it('changes nothing the second time', async () => {
    await run()
    project.changes = []
    await run()
    expect(project.changes).toEqual([])
  })

  it('keeps what somebody has changed, and adds only what is missing', async () => {
    await run()
    const mine = { id: 'mine', title: album(0).title, status: 'draft', body: {} }
    project.pages.set('about', mine)
    project.pages.delete('home')
    project.globals.set('Header', { version: 7, body: { items: [] } })
    project.languages = { ...project.languages, locales: ['sv', 'en'], defaultLocale: 'sv' }
    project.changes = []
    await run()
    expect(project.pages.get('about')).toBe(mine)
    expect(project.globals.get('Header')).toEqual({ version: 7, body: { items: [] } })
    expect(project.languages).toMatchObject({ locales: ['sv', 'en', 'da'], defaultLocale: 'sv' })
    expect(project.changes.filter((c) => !c.startsWith('POST assets') && !c.startsWith('PATCH assets'))).toEqual(['PUT settings/languages', 'POST documents', 'POST documents/id-home/publish'])
  })

  it('says what to do when the project has no pages at all', async () => {
    project.components.length = 0
    await expect(run()).rejects.toThrow('no content type called "page"')
  })
})
