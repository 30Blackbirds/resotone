// The code Getting started shows for each framework (US-R301, US-R302). A Nuxt
// site uses our module, the other frameworks our client, and any other site
// reads the delivery API itself. packages/starters builds a site of each from
// this file every night and checks it against a server.
//
// What a package does is not written out here: only the site's own pages are.
// Nothing here can hold a key: `keys` are the only values a setting of that
// kind gets.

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
  /** Our package for it, and that package's guide in docs/. */
  package?: string
  packageGuide?: string
}

const DOCS = 'https://github.com/30blackbirds/resotone/blob/main/docs'

export const KITS: Readonly<Record<Framework, Kit>> = {
  nuxt: {
    name: 'Nuxt',
    guide: 'https://nuxt.com/docs',
    origin: 'http://localhost:3000',
    create: 'npm create nuxt@latest web',
    package: '@resotone/nuxt',
    packageGuide: `${DOCS}/nuxt.md`,
  },
  next: {
    name: 'Next.js',
    guide: 'https://nextjs.org/docs',
    origin: 'http://localhost:3000',
    create: 'npx create-next-app@latest web --yes --no-cache-components',
    package: '@resotone/client',
    packageGuide: `${DOCS}/client.md#nextjs`,
  },
  astro: {
    name: 'Astro',
    guide: 'https://docs.astro.build',
    origin: 'http://localhost:4321',
    create: 'npm create astro@latest web -- --template minimal',
    prepare: 'npx astro add node',
    package: '@resotone/client',
    packageGuide: `${DOCS}/client.md#astro`,
  },
  sveltekit: {
    name: 'SvelteKit',
    guide: 'https://svelte.dev/docs/kit',
    origin: 'http://localhost:5173',
    create: 'npx sv create web',
    package: '@resotone/client',
    packageGuide: `${DOCS}/client.md#sveltekit`,
  },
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

/** Step 4: the app itself when there is none, our package, and the settings. */
export function appSnippets(f: Framework, source: Source, c: SiteContext): Snippet[] {
  const { create, prepare, package: ours } = KITS[f]
  const install = ours && `npm install ${ours}`
  const lines =
    source === 'new'
      ? [create, create && 'cd web', prepare, install]
      : [install, prepare && '# Only when the site has no adapter for a server yet', prepare]
  const code = lines.filter(Boolean).join('\n')
  return [...(code ? [{ title: TERMINAL, language: 'bash', code }] : []), envSnippet(c)]
}

// --- The file that talks to Resotone ---

const SETTINGS = { url: 'RESOTONE_URL', key: 'RESOTONE_TOKEN', previewKey: 'RESOTONE_PREVIEW_TOKEN', studio: 'RESOTONE_STUDIO' }

/** The frameworks that use the client. */
type ClientFramework = Exclude<Framework, 'nuxt' | 'other'>

/** Where the file lives, and how the framework reads a setting on the server. */
const CLIENT: Readonly<Record<ClientFramework, { file: string; from?: string; read: (name: string) => string }>> = {
  next: { file: 'lib/resotone.js', read: (name) => `process.env.${name}` },
  astro: { file: 'src/lib/resotone.js', from: "import { getSecret } from 'astro:env/server'", read: (name) => `getSecret(${quoted(name)})` },
  sveltekit: { file: 'src/lib/server/resotone.js', from: `import { ${Object.values(SETTINGS).join(', ')} } from '$app/env/private'`, read: (name) => name },
}

function clientFile(f: ClientFramework): Snippet {
  const { file, from, read } = CLIENT[f]
  return js(
    `// Runs on the server only, so no key reaches a browser.
import { createClient } from '@resotone/client'
${from ? `${from}\n` : ''}
export const resotone = createClient({
${Object.entries(SETTINGS).map(([option, name]) => `  ${option}: ${read(name)},`).join('\n')}
})`,
    file,
  )
}

/** The type of the page, which is `page` when the code does not say. */
const ofType = (c: SiteContext) => (c.type === 'page' ? '' : `, { type: ${quoted(c.type)} }`)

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

// --- The pages of each framework ---

const vue = (code: string, title: string): Snippet => ({ title, language: 'html', code })
const js = (code: string, title: string): Snippet => ({ title, language: 'javascript', code })

type Pages = { content: (c: SiteContext) => Snippet[]; preview: Snippet[] }

/** What tells Studio what an element shows, on a preview only. JSX, Astro and
 *  Svelte write it the same way. */
const marks = (preview: boolean) => ({
  title: preview ? " {...attrs({ path: 'data.title' })}" : '',
  part: preview ? ' {...attrs({ key: component._key, component: component._type })}' : '',
})

const JSX_PAGE = (preview: boolean) => `<main>
      <h1${marks(preview).title}>{page.data.title}</h1>
      {/* Your own component for each _type goes here. */}
      {page.components?.map((component) => (
        <section key={component._key}${marks(preview).part}>
          <pre>{JSON.stringify(component, null, 2)}</pre>
        </section>
      ))}
    </main>`

/** Next.js refuses this line without cacheComponents, and with it refuses to
 *  build a page that reads for each visit without the line. */
const NEXT_CACHE = `// Only when next.config has cacheComponents. A missing page then has the status 200:
// export const instant = false`

const ASTRO_PAGE = (preview: boolean) => `<main${preview ? ' data-bridge={JSON.stringify(resotone.bridge())}' : ''}>
  <h1${marks(preview).title}>{page.data.title}</h1>
  <!-- Your own component for each _type goes here. -->
  {page.components?.map((component) => (
    <section${marks(preview).part}>
      <pre>{JSON.stringify(component, null, 2)}</pre>
    </section>
  ))}
</main>`

const SVELTE_PAGE = (preview: boolean) => `<main>
  <h1${marks(preview).title}>{page.data.title}</h1>
  <!-- Your own component for each _type goes here. -->
  {#each page.components as component (component._key)}
    <section${marks(preview).part}>
      <pre>{JSON.stringify(component, null, 2)}</pre>
    </section>
  {/each}
</main>`

const MOVED = '// The page has moved: send the visitor on. It can move back, so nobody keeps this answer.'

const PAGES: Readonly<Record<Exclude<Framework, 'other'>, Pages>> = {
  nuxt: {
    content: (c) => [
      js(
        `// Keep what nuxt.config.ts has already.
export default defineNuxtConfig({
  modules: ['@resotone/nuxt'],
  // Every content type the site shows, such as [${quoted(c.type)}, ${quoted(c.type === 'post' ? 'page' : 'post')}].
  // Anybody can read all fields of what is published in them.
  resotone: { types: [${quoted(c.type)}] },
})`,
        'nuxt.config.ts',
      ),
      vue(
        `<script setup>
const { path } = useRoute()
const page = await useResotonePage(path === '/' ? ${quoted(`/${c.slug}`)} : path${ofType(c)})
</script>

<template>
  <main>
    <h1 v-bind="resotoneAttrs({ path: 'data.title' })">{{ page.data.title }}</h1>
    <!-- Your own component for each _type goes here. -->
    <section
      v-for="component in page.components"
      :key="component._key"
      v-bind="resotoneAttrs({ key: component._key, component: component._type })"
    >
      <pre>{{ component }}</pre>
    </section>
  </main>
</template>`,
        'app/pages/[...slug].vue',
      ),
      vue(
        `<template>
  <NuxtPage />
</template>`,
        'app/app.vue',
      ),
    ],
    // The module shows a draft in the page above, and sets the headers.
    preview: [],
  },
  next: {
    content: (c) => [
      js(
        `// Delete app/page.tsx: this page answers for "/" too.
import { notFound, permanentRedirect } from 'next/navigation'
import { resotone } from '@/lib/resotone'

${NEXT_CACHE}

export default async function Page({ params, searchParams }) {
  const slug = (await params).slug?.map(decodeURIComponent).join('/')
  const page = await resotone.page(slug ?? ${quoted(c.slug)}${ofType(c)})
  if (!page) notFound()
  if (slug && page.slug !== slug) {
    ${MOVED}
    const query = Object.entries(await searchParams).flatMap(([name, value]) => [value].flat().map((v) => [name, v]))
    permanentRedirect(\`/\${encodeURI(page.slug)}\${query.length ? \`?\${new URLSearchParams(query)}\` : ''}\`)
  }
  return (
    ${JSX_PAGE(false)}
  )
}`,
        'app/[[...slug]]/page.js',
      ),
    ],
    preview: [
      js(
        `import { notFound } from 'next/navigation'
import { resotone } from '@/lib/resotone'
import Preview from './preview'

${NEXT_CACHE}

export default async function Page({ params, searchParams }) {
  const { type, slug } = await params
  const { token, locale } = await searchParams
  const page = await resotone.draft({ type, slug: slug.map(decodeURIComponent), token, locale })
  if (!page) notFound()
  return <Preview draft={page} bridge={resotone.bridge()} />
}`,
        'app/preview/[type]/[...slug]/page.js',
      ),
      js(
        `'use client'
import { useEffect, useState } from 'react'
import { attrs, start } from '@resotone/client/bridge'

export default function Preview({ draft, bridge }) {
  const [page, setPage] = useState(draft)
  useEffect(() => start({ ...bridge, onUpdate: setPage }), [bridge])
  return (
    ${JSX_PAGE(true)}
  )
}`,
        'app/preview/[type]/[...slug]/preview.js',
      ),
      js(
        `// Only Studio may show the preview in a frame, and nobody keeps a copy.
// Before Next.js 16 this file is middleware.js, and its function middleware.
import { NextResponse } from 'next/server'
import { resotone } from '@/lib/resotone'

export const config = { matcher: '/preview/:path*' }

export function proxy() {
  return NextResponse.next({ headers: resotone.previewHeaders() })
}`,
        'proxy.js',
      ),
    ],
  },
  astro: {
    content: (c) => [
      vue(
        `---
// Delete src/pages/index.astro: this page answers for "/" too.
import { resotone } from '../lib/resotone'

export const prerender = false // read for each visit

const { slug } = Astro.params
const page = await resotone.page(slug || ${quoted(c.slug)}${ofType(c)})
if (!page) return new Response('Page not found', { status: 404 })
if (slug && page.slug !== slug) {
  ${MOVED}
  const headers = { Location: \`/\${encodeURI(page.slug)}\${Astro.url.search}\`, 'Cache-Control': 'no-cache' }
  return new Response(null, { status: 301, headers })
}
---

${ASTRO_PAGE(false)}`,
        'src/pages/[...slug].astro',
      ),
    ],
    preview: [
      vue(
        `---
import { attrs } from '@resotone/client/bridge'
import { resotone } from '../../../lib/resotone'

export const prerender = false

const { type, slug } = Astro.params
const query = Astro.url.searchParams
const page = await resotone.draft({ type, slug, token: query.get('token'), locale: query.get('locale') })

// Only Studio may show this page in a frame, and nobody keeps a copy.
const headers = resotone.previewHeaders()
if (!page) return new Response('Open the preview from Studio', { status: 404, headers })
for (const [name, value] of Object.entries(headers)) Astro.response.headers.set(name, value)
---

${ASTRO_PAGE(true)}
<script>
  import { start } from '@resotone/client/bridge'

  // Draws the page again for each change made in Studio.
  ${render}
  start({ ...JSON.parse(document.querySelector('main').dataset.bridge), onUpdate: render })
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
${Object.values(SETTINGS).map((s) => `  ${s}: {},`).join('\n')}
})`,
        'src/env.ts',
      ),
      js(
        `// Delete src/routes/+page.svelte: this page answers for "/" too.
import { error, redirect } from '@sveltejs/kit'
import { resotone } from '../../lib/server/resotone'

export async function load({ params, url, setHeaders }) {
  const { slug } = params
  const page = await resotone.page(slug || ${quoted(c.slug)}${ofType(c)})
  if (!page) error(404, 'Page not found')
  if (slug && page.slug !== slug) {
    ${MOVED}
    setHeaders({ 'Cache-Control': 'no-cache' })
    redirect(301, \`/\${encodeURI(page.slug)}\${url.search}\`)
  }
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
    preview: [
      js(
        `import { error } from '@sveltejs/kit'
import { resotone } from '../../../../lib/server/resotone'

export async function load({ params, url, setHeaders }) {
  // Only Studio may show this page in a frame, and nobody keeps a copy.
  setHeaders(resotone.previewHeaders())
  const query = url.searchParams
  const page = await resotone.draft({ ...params, token: query.get('token'), locale: query.get('locale') })
  if (!page) error(404, 'Open the preview from Studio')
  return { page, bridge: resotone.bridge() }
}`,
        'src/routes/preview/[type]/[...slug]/+page.server.js',
      ),
      vue(
        `<script>
  import { onMount } from 'svelte'
  import { attrs, start } from '@resotone/client/bridge'

  let { data } = $props()
  let changed = $state.raw(null)
  const page = $derived(changed ?? data.page)
  onMount(() => start({ ...data.bridge, onUpdate: (next) => (changed = next) }))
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
  return [...(f === 'nuxt' ? [] : [clientFile(f)]), ...PAGES[f].content(c)]
}

/** Step 6: the page Studio shows beside the editor. Empty when step 5 has it. */
export function previewSnippets(f: Framework, c: SiteContext): Snippet[] {
  if (f !== 'other') return PAGES[f].preview
  return [
    // Studio fills in the type, the slug, the token and the language.
    curl('preview/$TYPE/$SLUG?token=$TOKEN&locale=$LOCALE', 'RESOTONE_PREVIEW_TOKEN'),
    { title: 'HTTP', language: 'text', code: `Content-Security-Policy: frame-ancestors ${c.studio}\nCache-Control: no-store\nReferrer-Policy: no-referrer` },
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
