// What the site needs in Resotone: two languages, a component for questions and answers, the
// global settings, two menus and the sample pages.
//
// It only adds. What is there already stays as it is, also when somebody has changed it, so it is
// safe to run again.
import { readFile } from 'node:fs/promises'

const LANGUAGES = ['en', 'da']

const words = (name, more = {}) => ({ name, type: 'string', i18n: true, ...more })

/** The components the site has and a new project does not. */
const COMPONENTS = [
  {
    name: 'faq',
    kind: 'nestable',
    fields: [
      words('heading'),
      { name: 'questions', type: 'array', of: [words('question', { required: true }), { name: 'answer', type: 'text', i18n: true, required: true }] },
    ],
  },
  {
    name: 'SiteSettings',
    kind: 'global',
    fields: [{ name: 'siteName', type: 'string', required: true }, words('description'), words('footerText'), { name: 'shareImage', type: 'asset' }],
  },
]

/**
 * Sets the project up.
 * @param {(method: string, path: string, body?: object | FormData) => Promise<any>} api calls the
 *   editor API, and throws an error with a `status` when the answer is one
 * @param {typeof import('./sample.json')} sample
 * @param {{ siteUrl: string, log?: (line: string) => void }} options
 */
export async function setUp(api, sample, { siteUrl, log = console.log }) {
  const added = (what) => log(`  added  ${what}`)
  const kept = (what) => log(`  kept   ${what}`)

  // ---- Languages ----
  const now = await api('GET', 'settings/languages')
  const locales = [...new Set([...(now.chosen ? now.locales : []), ...LANGUAGES])]
  if (now.chosen && locales.length === now.locales.length) kept('the languages')
  else {
    await api('PUT', 'settings/languages', { locales, defaultLocale: now.chosen ? now.defaultLocale : 'en', fallback: now.fallback })
    added(`the languages: ${locales.join(', ')}`)
  }

  // ---- The content model ----
  const { components } = await api('GET', 'components')
  for (const { name, kind, fields } of COMPONENTS) {
    const found = components.find((c) => c.name === name) ?? (await api('POST', 'components', { name, kind }))
    await addFields(found, fields)
  }
  const page = components.find((c) => c.name === 'page')
  if (!page) throw new Error('This project has no content type called "page". The site shows pages, so make one in Studio first.')
  const body = page.fields.find((f) => f.name === 'body')
  if (body?.allow && !body.allow.includes('faq')) {
    body.allow.push('faq')
    Object.assign(page, await api('PUT', `components/${page.id}`, { version: page.version, fields: page.fields }))
    added('"faq" to what a page can hold')
  }
  await addFields(page, [{ name: 'shareImage', type: 'asset' }])

  async function addFields({ id, name, fields }, wanted) {
    const missing = wanted.filter((field) => !fields?.some((f) => f.name === field.name))
    for (const field of missing) await api('POST', `components/${id}/fields`, field)
    if (missing.length) added(`${missing.map((f) => f.name).join(', ')} to the component "${name}"`)
    else kept(`the component "${name}"`)
  }

  // ---- The sample content ----
  const images = {}
  /** The id of an image, which is uploaded the first time something uses it. */
  const image = (name) => (images[name] ??= upload(name))
  async function upload(name) {
    const { file, alt } = sample.images[name]
    const form = new FormData()
    form.append('duplicate', 'refuse') // the library has it already after a run that was stopped
    form.append('file', new Blob([await readFile(new URL(`images/${file}`, import.meta.url))], { type: 'image/png' }), file)
    const asset = await api('POST', 'assets', form).catch((error) => {
      if (error.body?.code !== 'duplicate') throw error
      return error.body.asset
    })
    if (!asset.alt) await describe(asset.id, alt)
    return asset.id
  }

  /** `alt` is in the main language of the installation, which need not be that of the project. */
  async function describe(id, { en, da }) {
    await api('PATCH', `assets/${id}`, { alt: en, altTexts: { da } }).catch(() => api('PATCH', `assets/${id}`, { alt: da, altTexts: { en } }))
  }

  const pageIds = {}
  /** Puts ids where the sample says "image:echo" or "page:about", and gives each component its key. */
  async function fill(value, key) {
    if (Array.isArray(value)) return Promise.all(value.map((item, i) => fill(item, `${key}-${i}`)))
    if (value && typeof value === 'object') {
      const filled = { ...(value._type && { _key: key }) }
      for (const [name, inner] of Object.entries(value)) filled[name] = await fill(inner, `${key}-${name}`)
      return filled
    }
    const [, kind, name] = /^(image|page):(\w+)$/.exec(value) ?? []
    if (kind === 'image') return image(name)
    return kind === 'page' ? pageIds[name] : value
  }

  for (const { slug, title, body } of sample.pages) {
    const found = await api('GET', `content/page/${slug}`).catch((error) => {
      if (error.status !== 404) throw error
    })
    if (found) {
      pageIds[slug] = found.id
      kept(`the page "${slug}"${found.status === 'draft' ? ', which is not published' : ''}`)
      continue
    }
    const { id } = await api('POST', 'documents', { type: 'page', slug, title, body: await fill(body, slug) })
    await api('POST', `documents/${id}/publish`, {})
    pageIds[slug] = id
    added(`the page "${slug}"`)
  }

  // ---- Global settings: the name of the site and its menus ----
  const { globals } = await api('GET', 'globals')
  const exists = (name) => globals.some((g) => g.component.name === name)
  await fillGlobal('SiteSettings', sample.settings)
  for (const [name, items] of Object.entries(sample.navigation)) {
    if (!exists(name)) await api('POST', 'globals', { name, kind: 'navigation' })
    await fillGlobal(name, { items: items.map(({ label, page }) => ({ _key: page, label, link: { kind: 'page', target: pageIds[page] } })) })
  }

  async function fillGlobal(name, body) {
    const saved = globals.find((g) => g.component.name === name)?.document.version
    if (saved) return kept(`the global settings "${name}"`)
    await api('PUT', `globals/${name}/draft`, { body: await fill(body, name), baseVersion: 0 })
    await api('POST', `globals/${name}/publish`, {})
    added(`the global settings "${name}"`)
  }

  // ---- Where Studio finds the preview ----
  const { addresses } = await api('GET', 'settings/preview-addresses')
  if (addresses.some((a) => a.url.startsWith(`${siteUrl}/`))) kept('the preview address')
  else {
    const url = `${siteUrl}/preview/{type}/{slug}?token={token}&locale={locale}`
    await api('PUT', 'settings/preview-addresses', { addresses: [...addresses, { name: new URL(siteUrl).host, url }] })
    added(`the preview address ${siteUrl}`)
  }
}
