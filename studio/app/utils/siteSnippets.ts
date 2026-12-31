// The code Getting started shows for each framework (US-R301, US-R302): the
// site reads this installation's delivery API with fetch, and its preview page
// loads the bridge script this installation serves. No package of ours is
// named: there is none to install.
//
// What talks to Resotone is one file, the same for every framework except for
// how it reads a setting; the pages around it are the framework's own. Nothing
// here can hold a key: `keys` are the only values a setting of that kind gets.

export const FRAMEWORKS = ['nuxt', 'next', 'astro', 'sveltekit', 'other'] as const
export type Framework = (typeof FRAMEWORKS)[number]
export const SOURCES = ['new', 'existing'] as const
export type Source = (typeof SOURCES)[number]

/** What the code is filled in with: all of it is known to every member. */
export interface SiteContext {
  /** The installation's own address, without a "/" at the end. */
  url: string
  /** Studio's origin, the only one the bridge talks to. */
  studio: string
  projectId: string
  /** The project's default language. */
  locale: string
  /** The type and the slug of the page the examples fetch. */
  type: string
  slug: string
}

export interface Snippet {
  /** The file it belongs in, or where it is run. */
  title: string
  language: string
  code: string
}

/** A command to run, or an address to enter: not a file of the site. */
export const TERMINAL = 'Terminal'

interface Kit {
  /** '' for any other: that is a word, and words are translated. */
  name: string
  /** The framework's own documentation. */
  guide?: string
  /** Where its development server answers. */
  origin: string
  /** Makes a new app in ./web. */
  create?: string
  /** What an app needs before it can answer for each visit. */
  prepare?: string
}

export const KITS: Readonly<Record<Framework, Kit>> = {
  nuxt: { name: 'Nuxt', guide: 'https://nuxt.com/docs', origin: 'http://localhost:3000', create: 'npm create nuxt@latest web' },
  next: { name: 'Next.js', guide: 'https://nextjs.org/docs', origin: 'http://localhost:3000', create: 'npx create-next-app@latest web --yes --no-cache-components' },
  astro: { name: 'Astro', guide: 'https://docs.astro.build', origin: 'http://localhost:4321', create: 'npm create astro@latest web -- --template minimal', prepare: 'npx astro add node' },
  sveltekit: { name: 'SvelteKit', guide: 'https://svelte.dev/docs/kit', origin: 'http://localhost:5173', create: 'npx sv create web' },
  other: { name: '', origin: 'https://www.example.com' },
}

const keys = { published: 'rk_pub_…', preview: 'rk_prv_…' }
/** A slug in an address: a page in a folder keeps its "/". */
export const slugPath = (slug: string) => slug.split('/').map(encodeURIComponent).join('/')
/** Text inside single quotes. */
const quoted = (s: string) => `'${s.replace(/[\\']/g, '\\$&')}'`

/** The settings of the site, with this installation's real addresses. */
export function envSnippet(c: SiteContext): Snippet {
  return {
    title: '.env',
    language: 'bash',
    code: [
      `RESOTONE_URL=${c.url}`,
      `RESOTONE_PROJECT=${c.projectId}`,
      '# Project settings > API keys, access "Published"',
      `RESOTONE_TOKEN=${keys.published}`,
      '# Access "Drafts and published", for the preview only',
      `RESOTONE_PREVIEW_TOKEN=${keys.preview}`,
      `RESOTONE_STUDIO=${c.studio}`,
    ].join('\n'),
  }
}

/** Step 4: the app itself, when there is none, and its settings. */
export function appSnippets(f: Framework, source: Source, c: SiteContext): Snippet[] {
  const { create, prepare } = KITS[f]
  const lines =
    source === 'new'
      ? [create, create && 'cd web', prepare]
      : [prepare && '# Only when the site has no adapter for a server yet', prepare]
  const code = lines.filter(Boolean).join('\n')
  return [...(code ? [{ title: TERMINAL, language: 'bash', code }] : []), envSnippet(c)]
}

// --- The file that talks to Resotone ---

const STUDIO = 'RESOTONE_STUDIO'
const SETTINGS = ['RESOTONE_URL', 'RESOTONE_TOKEN', 'RESOTONE_PREVIEW_TOKEN', STUDIO]

/** Where it lives, and how the framework reads a setting on the server. */
const CLIENT: Readonly<Record<Exclude<Framework, 'other'>, { file: string; settings: string }>> = {
  nuxt: { file: 'server/utils/resotone.js', settings: `const { ${SETTINGS.join(', ')} } = process.env` },
  next: { file: 'lib/resotone.js', settings: `const { ${SETTINGS.join(', ')} } = process.env` },
  astro: {
    file: 'src/lib/resotone.js',
    settings: ["import { getSecret } from 'astro:env/server'", '', `const [${SETTINGS.join(', ')}] = [`, ...SETTINGS.map((s) => `  ${quoted(s)},`), '].map((name) => getSecret(name))'].join('\n'),
  },
  sveltekit: { file: 'src/lib/server/resotone.js', settings: `import { ${SETTINGS.join(', ')} } from '$app/env/private'` },
}

const readPage = (settings: string, c: SiteContext) => `// Runs on the server only, so no key reaches a browser.
${settings}

async function read(path, query, key) {
  if (!RESOTONE_URL) throw new Error('RESOTONE_URL is not set on this server')
  // Letters, digits, "_", "-" and "/" are all an address of a page can have.
  if (!/^[\\p{L}\\p{M}\\p{Nd}_/-]+$/u.test(path)) return null
  const answer = await fetch(\`\${RESOTONE_URL}/delivery/v1/\${path}?\${new URLSearchParams(query)}\`, {
    headers: { Authorization: \`Bearer \${key}\` },
  })
  if (answer.status === 404) return null
  if (!answer.ok) throw new Error(\`Resotone answered \${answer.status}\`)
  return answer.json()
}

/** The published page with this slug, or null. */
export function getPage(slug, locale = ${quoted(c.locale)}) {
  return read(\`${c.type}/\${slug}\`, { locale }, RESOTONE_TOKEN)
}`

const readDraft = (c: SiteContext) => `// Add this at the end.

/** The draft Studio asks for, or null without a token that is valid. */
export async function getDraft(type, slug, token, locale) {
  if (!token) return null
  return read(\`preview/\${type}/\${slug}\`, { token, locale: locale || ${quoted(c.locale)} }, RESOTONE_PREVIEW_TOKEN).catch((e) => {
    console.warn(e.message)
    return null
  })
}

export const bridge = {
  src: \`\${RESOTONE_URL}/bridge/v2/resotone-bridge.js\`,
  studioOrigin: RESOTONE_STUDIO,
}`

/** Loads the bridge and hands every change made in Studio to \`onUpdate\`. */
const startBridge = (from: string, onUpdate: string, indent: string) =>
  `const script = document.createElement('script')
script.src = ${from}.src
script.onload = () => window.ResotoneBridge.init({ studioOrigin: ${from}.studioOrigin, onUpdate: ${onUpdate} })
document.head.append(script)`.replace(/^/gm, indent)

/** Redraws a page that is made on the server: with DOM calls, so no text in a
 *  draft is read as markup. */
const render = `function render(page) {
    const title = document.createElement('h1')
    title.textContent = page.data.title ?? ''
    title.dataset.resotonePath = 'data.title'
    const parts = (page.components ?? []).map((component) => {
      const part = document.createElement('section')
      part.dataset.resotoneKey = component._key
      part.dataset.resotoneComponent = component._type
      part.append(document.createElement('pre'))
      part.firstChild.textContent = JSON.stringify(component, null, 2)
      return part
    })
    document.querySelector('main').replaceChildren(title, ...parts)
  }`

const HEADERS = (studio: string): [string, string][] => [
  ['Content-Security-Policy', `frame-ancestors ${studio}`],
  ['Cache-Control', 'no-store'],
  ['Referrer-Policy', 'no-referrer'],
]
const headerLines = (line: (name: string, value: string) => string, studio: string) => HEADERS(studio).map(([n, v]) => line(n, v.includes('${') ? `\`${v}\`` : quoted(v))).join('\n')

// --- The pages of each framework ---

const vue = (code: string, title: string): Snippet => ({ title, language: 'html', code })
const js = (code: string, title: string): Snippet => ({ title, language: 'javascript', code })

type Pages = { content: (c: SiteContext) => Snippet[]; preview: (c: SiteContext) => Snippet[] }

const VUE_PAGE = (preview: boolean) => `<template>
  <main>
    <h1${preview ? ' data-resotone-path="data.title"' : ''}>{{ page.data.title }}</h1>
    <!-- Your own component for each _type goes here. -->
    <section v-for="component in page.components" :key="component._key"${preview ? ' :data-resotone-key="component._key" :data-resotone-component="component._type"' : ''}>
      <pre>{{ component }}</pre>
    </section>
  </main>
</template>`

const JSX_PAGE = (preview: boolean) => `<main>
      <h1${preview ? ' data-resotone-path="data.title"' : ''}>{page.data.title}</h1>
      {/* Your own component for each _type goes here. */}
      {page.components?.map((component) => (
        <section key={component._key}${preview ? ' data-resotone-key={component._key} data-resotone-component={component._type}' : ''}>
          <pre>{JSON.stringify(component, null, 2)}</pre>
        </section>
      ))}
    </main>`

/** Next.js refuses this line without cacheComponents, and with it refuses to
 *  build a page that reads for each visit without the line. */
const NEXT_CACHE = `// Only when next.config has cacheComponents. A missing page then has the status 200:
// export const instant = false`

const ASTRO_PAGE = (preview: boolean) => `<main>
  <h1${preview ? ' data-resotone-path="data.title"' : ''}>{page.data.title}</h1>
  <!-- Your own component for each _type goes here. -->
  {page.components?.map((component) => (
    <section${preview ? ' data-resotone-key={component._key} data-resotone-component={component._type}' : ''}>
      <pre>{JSON.stringify(component, null, 2)}</pre>
    </section>
  ))}
</main>`

const SVELTE_PAGE = (preview: boolean) => `<main>
  <h1${preview ? ' data-resotone-path="data.title"' : ''}>{page.data.title}</h1>
  <!-- Your own component for each _type goes here. -->
  {#each page.components as component (component._key)}
    <section${preview ? ' data-resotone-key={component._key} data-resotone-component={component._type}' : ''}>
      <pre>{JSON.stringify(component, null, 2)}</pre>
    </section>
  {/each}
</main>`

const PAGES: Readonly<Record<Exclude<Framework, 'other'>, Pages>> = {
  nuxt: {
    content: (c) => [
      js(
        `export default defineEventHandler(async (event) => {
  const page = await getPage(getRouterParam(event, 'slug', { decode: true }))
  if (!page) throw createError({ statusCode: 404, statusMessage: 'Page not found' })
  return page
})`,
        'server/api/page/[...slug].get.js',
      ),
      vue(
        `<script setup>
const slug = [useRoute().params.slug].flat().filter(Boolean).join('/') || ${quoted(c.slug)}
const { data: page, error } = await useFetch(\`/api/page/\${slug}\`)
if (error.value) throw createError({ statusCode: error.value.statusCode, fatal: true })
</script>

${VUE_PAGE(false)}`,
        'app/pages/[...slug].vue',
      ),
      vue(
        `<template>
  <NuxtPage />
</template>`,
        'app/app.vue',
      ),
    ],
    preview: () => [
      js(
        `export default defineEventHandler(async (event) => {
  const { token, locale } = getQuery(event)
  setResponseHeader(event, 'Cache-Control', 'no-store')
  const page = await getDraft(getRouterParam(event, 'type'), getRouterParam(event, 'slug', { decode: true }), token, locale)
  if (!page) throw createError({ statusCode: 404, statusMessage: 'Page not found' })
  return { page, bridge }
})`,
        'server/api/preview/[type]/[...slug].get.js',
      ),
      vue(
        `<script setup>
const route = useRoute()
const { data, error } = await useFetch(\`/api\${route.path}\`, { query: route.query })
if (error.value) throw createError({ statusCode: error.value.statusCode, fatal: true })

// Only Studio may show this page in a frame, and nobody keeps a copy.
${headerLines((n, v) => `useResponseHeader(${quoted(n)}).value = ${v}`, '${data.value.bridge.studioOrigin}')}

const page = ref(data.value.page)
onMounted(() => {
${startBridge('data.value.bridge', '(changed) => (page.value = changed)', '  ')}
})
</script>

${VUE_PAGE(true)}`,
        'app/pages/preview/[type]/[...slug].vue',
      ),
    ],
  },
  next: {
    content: (c) => [
      js(
        `// Delete app/page.tsx: this page answers for "/" too.
import { notFound } from 'next/navigation'
import { getPage } from '@/lib/resotone'

${NEXT_CACHE}

export default async function Page({ params }) {
  const { slug = [${quoted(c.slug)}] } = await params
  const page = await getPage(slug.map(decodeURIComponent).join('/'))
  if (!page) notFound()
  return (
    ${JSX_PAGE(false)}
  )
}`,
        'app/[[...slug]]/page.js',
      ),
    ],
    preview: () => [
      js(
        `import { notFound } from 'next/navigation'
import { bridge, getDraft } from '@/lib/resotone'
import Preview from './preview'

${NEXT_CACHE}

export default async function Page({ params, searchParams }) {
  const { type, slug } = await params
  const { token, locale } = await searchParams
  const page = await getDraft(type, slug.map(decodeURIComponent).join('/'), token, locale)
  if (!page) notFound()
  return <Preview draft={page} bridge={bridge} />
}`,
        'app/preview/[type]/[...slug]/page.js',
      ),
      js(
        `'use client'
import { useEffect, useState } from 'react'

export default function Preview({ draft, bridge }) {
  const [page, setPage] = useState(draft)
  useEffect(() => {
${startBridge('bridge', 'setPage', '    ')}
  }, [bridge])
  return (
    ${JSX_PAGE(true)}
  )
}`,
        'app/preview/[type]/[...slug]/preview.js',
      ),
      js(
        `// Add this to nextConfig. Only Studio may show the preview in a frame, and nobody keeps a copy.
async headers() {
  return [
    {
      source: '/preview/:path*',
      headers: [
${headerLines((n, v) => `        { key: ${quoted(n)}, value: ${v} },`, `\${process.env.${STUDIO}}`)}
      ],
    },
  ]
},`,
        'next.config.ts',
      ),
    ],
  },
  astro: {
    content: (c) => [
      vue(
        `---
// Delete src/pages/index.astro: this page answers for "/" too.
import { getPage } from '../lib/resotone'

export const prerender = false // read for each visit

const page = await getPage(Astro.params.slug || ${quoted(c.slug)})
if (!page) return new Response('Page not found', { status: 404 })
---

${ASTRO_PAGE(false)}`,
        'src/pages/[...slug].astro',
      ),
    ],
    preview: () => [
      vue(
        `---
import { bridge, getDraft } from '../../../lib/resotone'

export const prerender = false

const { type, slug } = Astro.params
const query = Astro.url.searchParams
const page = await getDraft(type, slug, query.get('token'), query.get('locale'))
if (!page) return new Response('Page not found', { status: 404 })

// Only Studio may show this page in a frame, and nobody keeps a copy.
${headerLines((n, v) => `Astro.response.headers.set(${quoted(n)}, ${v})`, '${bridge.studioOrigin}')}
const { studioOrigin } = bridge
---

${ASTRO_PAGE(true)}
<script is:inline src={bridge.src}></script>
<script is:inline define:vars={{ studioOrigin }}>
  // Draws the page again for each change made in Studio.
  ${render}
  ResotoneBridge.init({ studioOrigin, onUpdate: render })
</script>`,
        'src/pages/preview/[type]/[...slug].astro',
      ),
    ],
  },
  sveltekit: {
    content: (c) => [
      js(
        `import { defineEnvVars } from '@sveltejs/kit/env'

export const variables = defineEnvVars({
${SETTINGS.map((s) => `  ${s}: {},`).join('\n')}
})`,
        'src/env.ts',
      ),
      js(
        `// Delete src/routes/+page.svelte: this page answers for "/" too.
import { error } from '@sveltejs/kit'
import { getPage } from '../../lib/server/resotone'

export async function load({ params }) {
  const page = await getPage(params.slug || ${quoted(c.slug)})
  if (!page) error(404, 'Page not found')
  return { page }
}`,
        'src/routes/[...slug]/+page.server.js',
      ),
      vue(
        `<script>
  let { data } = $props()
  const page = $derived(data.page)
</script>

${SVELTE_PAGE(false)}`,
        'src/routes/[...slug]/+page.svelte',
      ),
    ],
    preview: () => [
      js(
        `import { error } from '@sveltejs/kit'
import { bridge, getDraft } from '../../../../lib/server/resotone'

export async function load({ params, url, setHeaders }) {
  const query = url.searchParams
  const page = await getDraft(params.type, params.slug, query.get('token'), query.get('locale'))
  if (!page) error(404, 'Page not found')
  // Only Studio may show this page in a frame, and nobody keeps a copy.
  setHeaders({
${headerLines((n, v) => `    ${quoted(n)}: ${v},`, '${bridge.studioOrigin}')}
  })
  return { page, bridge }
}`,
        'src/routes/preview/[type]/[...slug]/+page.server.js',
      ),
      vue(
        `<script>
  import { onMount } from 'svelte'

  let { data } = $props()
  let changed = $state.raw(null)
  const page = $derived(changed ?? data.page)
  onMount(() => {
${startBridge('data.bridge', '(next) => (changed = next)', '    ')}
  })
</script>

${SVELTE_PAGE(true)}`,
        'src/routes/preview/[type]/[...slug]/+page.svelte',
      ),
    ],
  },
}

/** A request with curl, with the settings of .env in the shell. */
const curl = (address: string, key: string): Snippet => ({
  title: TERMINAL,
  language: 'bash',
  code: `curl "$RESOTONE_URL/delivery/v1/${address}" \\\n  -H "Authorization: Bearer $${key}"`,
})

/** Step 5: fetch a page and show it. */
export function contentSnippets(f: Framework, c: SiteContext): Snippet[] {
  if (f === 'other') return [curl(`${c.type}/${slugPath(c.slug)}?locale=${encodeURIComponent(c.locale)}`, 'RESOTONE_TOKEN')]
  const { file, settings } = CLIENT[f]
  return [js(readPage(settings, c), file), ...PAGES[f].content(c)]
}

/** Step 6: the page Studio shows beside the editor. */
export function previewSnippets(f: Framework, c: SiteContext): Snippet[] {
  if (f !== 'other') return [js(readDraft(c), CLIENT[f].file), ...PAGES[f].preview(c)]
  return [
    // Studio fills in the type, the slug, the token and the language.
    curl('preview/$TYPE/$SLUG?token=$TOKEN&locale=$LOCALE', 'RESOTONE_PREVIEW_TOKEN'),
    { title: 'HTTP', language: 'text', code: HEADERS(c.studio).map(([n, v]) => `${n}: ${v}`).join('\n') },
    vue(
      `<!-- In the page of /preview, after <main> -->
<script src="${c.url}/bridge/v2/resotone-bridge.js"></script>
<script>
  // Draws the page again for each change made in Studio.
  ${render}
  ResotoneBridge.init({ studioOrigin: ${quoted(c.studio)}, onUpdate: render })
</script>`,
      'HTML',
    ),
  ]
}

/** The preview address to enter in Project settings for the site above. */
export const previewAddress = (f: Framework) => `${KITS[f].origin}/preview/{type}/{slug}?token={token}&locale={locale}`
