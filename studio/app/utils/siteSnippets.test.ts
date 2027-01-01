// @vitest-environment node
// The code Getting started shows (US-R301, US-R302): it is code, it holds this
// installation's addresses and never a key, and it uses only what our packages
// have. That the code gets its pages is checked in the browser scenario of
// US-R302, and a site of each framework is built from it in packages/starters.
import { readFileSync } from 'node:fs'
import ts from 'typescript'
import { compileScript, compileTemplate, parse } from 'vue/compiler-sfc'
import { describe, expect, it } from 'vitest'
import * as bridgeExports from '../../../packages/client/src/bridge.ts'
import * as clientExports from '../../../packages/client/src/index.ts'
import { appSnippets, contentSnippets, envSnippet, FRAMEWORKS, KITS, previewAddress, previewSnippets, slugPath, SOURCES, type SiteContext, type Snippet } from './siteSnippets'

const site: SiteContext = {
  url: 'https://cms.example.com',
  studio: 'https://studio.example.com',
  projectId: '7c2e41d0-5b8a-4f3e-9d61-a0e2c4b7f913',
  locale: 'da',
  type: 'release',
  slug: 'tours/first',
}
const own = FRAMEWORKS.filter((f) => f !== 'other')
const withClient = own.filter((f) => f !== 'nuxt')
const text = (snippets: Snippet[]) => snippets.map((s) => s.code).join('\n')
const everything = FRAMEWORKS.flatMap((f) => SOURCES.flatMap((s) => [...appSnippets(f, s, site), ...contentSnippets(f, site), ...previewSnippets(f, site)]))

/** What is wrong with the syntax of a script. */
function problems(code: string): string[] {
  const { diagnostics = [] } = ts.transpileModule(code, { fileName: 'x.tsx', reportDiagnostics: true, compilerOptions: { jsx: ts.JsxEmit.Preserve, module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ESNext } })
  return diagnostics.map((d) => ts.flattenDiagnosticMessageText(d.messageText, ' '))
}
/** The scripts in a snippet, as a module each. */
function scripts({ title, language, code }: Snippet): string[] {
  if (language === 'javascript') return [code]
  const tags = [...code.matchAll(/<script(?! src)[^>]*>\n([\s\S]*?)<\/script>/g)].map((m) => m[1]!)
  // What is between the lines of an Astro page is the body of a function.
  const front = /^---\n([\s\S]*?)\n---/.exec(code)?.[1]
  return front ? [...tags, `async function page() {\n${front.replace(/^import .*$/gm, '').replace(/^export /gm, '')}\n}`] : tags
}

describe('every snippet', () => {
  it('is code without a mistake in its syntax', () => {
    const wrong = everything.flatMap((s) => scripts(s).flatMap(problems).map((p) => `${s.title}: ${p}`))
    expect(wrong).toEqual([])
    expect(problems('const = 1')).not.toEqual([]) // the check itself works
  })

  it('compiles where it is a Vue component', () => {
    const pages = everything.filter((s) => s.title.endsWith('.vue'))
    expect(pages.length).toBeGreaterThan(0)
    for (const { title, code } of pages) {
      const { descriptor, errors } = parse(code, { filename: title })
      expect(errors, title).toEqual([])
      if (descriptor.scriptSetup) expect(() => compileScript(descriptor, { id: 'x' }), title).not.toThrow()
      expect(compileTemplate({ id: 'x', filename: title, source: descriptor.template!.content }).errors, title).toEqual([])
    }
  })

  it('holds no key: only the start of one', () => {
    const shown = text(everything)
    expect(shown.match(/rk_(pub|prv)_[^\s]*/g)!.every((k) => /^rk_(pub|prv)_…$/.test(k))).toBe(true)
  })

  it('names no package but ours and those of the framework', () => {
    const used = [...text(everything).matchAll(/from '([^']+)'/g)].map((m) => m[1]!).filter((from) => !/^[.@$]?\.?\/|^\$/.test(from))
    expect([...new Set(used)].sort()).toEqual(['@resotone/client', '@resotone/client/bridge', '@sveltejs/kit', '@sveltejs/kit/env', 'astro:env/server', 'next/navigation', 'next/server', 'react', 'svelte'])
  })
})

describe('our packages', () => {
  const nuxtModule = readFileSync(new URL('../../../packages/nuxt/src/module.ts', import.meta.url), 'utf8')
  const has: Record<string, string[]> = {
    '@resotone/client': Object.keys(clientExports),
    '@resotone/client/bridge': Object.keys(bridgeExports),
    // What the module lets a page use without an import.
    '@resotone/nuxt': [...nuxtModule.matchAll(/\{ name: '(\w+)', from: /g)].map((m) => m[1]!),
  }
  const all = (code: string, pattern: RegExp) => [...new Set([...code.matchAll(pattern)].map((m) => m[1]!))].sort()

  it('are the only ones with our name, each in its frameworks', () => {
    const named = (f: (typeof FRAMEWORKS)[number]) => all(text([...SOURCES.flatMap((s) => appSnippets(f, s, site)), ...contentSnippets(f, site), ...previewSnippets(f, site)]), /(@resotone\/[\w/-]+)/g)
    expect(named('nuxt')).toEqual(['@resotone/nuxt'])
    for (const f of withClient) expect(named(f), f).toEqual(['@resotone/client', '@resotone/client/bridge'])
    expect(named('other')).toEqual([])
    for (const name of ['client', 'nuxt']) {
      expect(JSON.parse(readFileSync(new URL(`../../../packages/${name}/package.json`, import.meta.url), 'utf8'))).toMatchObject({ name: `@resotone/${name}` })
    }
  })

  it('have every function that the code uses', () => {
    const code = text(everything)
    const imports = [...code.matchAll(/import \{ ([^}]+) \} from '(@resotone\/[^']+)'/g)]
    expect(imports.length).toBeGreaterThan(3)
    for (const [line, names, from] of imports) for (const name of names!.split(', ')) expect(has[from!], line).toContain(name)

    const calls = all(code, /\bresotone\.(\w+)\(/g)
    expect(calls).toEqual(['bridge', 'draft', 'page', 'previewHeaders'])
    expect(Object.keys(clientExports.createClient({ url: undefined, key: undefined }))).toEqual(expect.arrayContaining(calls))

    const imported = all(text(contentSnippets('nuxt', site)), /\b(useResotone\w*|resotone[A-Z]\w*)\(/g)
    expect(imported).toEqual(['resotoneAttrs', 'useResotonePage'])
    expect(has['@resotone/nuxt']).toEqual(expect.arrayContaining(imported))
    expect(nuxtModule).toMatch(/configKey: 'resotone'[^]*setup\(\{ types /)
  })

  it('have a guide that is there, also the part the link goes to', () => {
    for (const f of own) {
      const [, file, part] = /^https:\/\/github\.com\/30blackbirds\/resotone\/blob\/main\/docs\/([\w-]+\.md)(?:#([\w-]+))?$/.exec(KITS[f].packageGuide!)!
      const headings = all(readFileSync(new URL(`../../../docs/${file}`, import.meta.url), 'utf8'), /^#+ (.+)$/gm).map((h) => h.toLowerCase().replace(/[^\w -]/g, '').replaceAll(' ', '-'))
      if (part) expect(headings, f).toContain(part)
    }
  })
})

describe('step 4, the app', () => {
  it('starts with the command of the framework for a new site, and has only settings for one that exists', () => {
    for (const f of own) {
      expect(appSnippets(f, 'new', site)[0]!.code, f).toContain(`${KITS[f].create}\ncd web`)
      expect(text(appSnippets(f, 'existing', site)), f).not.toContain(KITS[f].create)
    }
    for (const s of SOURCES) for (const f of own) expect(appSnippets(f, s, site)[0]!.code.split('\n'), f).toContain(`npm install ${KITS[f].package}`)
    expect(appSnippets('nuxt', 'existing', site)).toEqual([{ title: 'Terminal', language: 'bash', code: 'npm install @resotone/nuxt' }, envSnippet(site)])
    expect(appSnippets('other', 'new', site)).toEqual([envSnippet(site)])
    expect(appSnippets('astro', 'existing', site)[0]!.code).toContain('npx astro add node')
  })

  it('has the addresses of this installation and project, a key for the live site and one for the preview', () => {
    expect(envSnippet(site).code).toBe(`RESOTONE_URL=https://cms.example.com
RESOTONE_PROJECT=7c2e41d0-5b8a-4f3e-9d61-a0e2c4b7f913
# Project settings > API keys, access "Published"
RESOTONE_TOKEN=rk_pub_…
# Access "Drafts and published", for the preview only
RESOTONE_PREVIEW_TOKEN=rk_prv_…
RESOTONE_STUDIO=https://studio.example.com`)
  })
})

describe('steps 5 and 6, a page and its preview', () => {
  it.each(own)('%s asks for the type of the project, and shows its first page at "/"', (f) => {
    const code = text(contentSnippets(f, site))
    expect(code).toContain("{ type: 'release' }")
    expect(code).toMatch(/'\/?tours\/first'/)
    expect(text(contentSnippets(f, { ...site, type: 'page' }))).not.toContain('{ type:')
  })

  it('names the types a Nuxt site shows, and how to name more', () => {
    const config = (type: string) => contentSnippets('nuxt', { ...site, type }).find((s) => s.title === 'nuxt.config.ts')!.code
    expect(config('release')).toContain("resotone: { types: ['release'] }")
    expect(config('release')).toContain("such as ['release', 'post']")
    expect(config('post')).toContain("such as ['post', 'page']")
  })

  it.each(withClient)('%s reads each setting on the server, and hands it to the client', (f) => {
    const [client] = contentSnippets(f, site)
    for (const [option, name] of [['url', 'RESOTONE_URL'], ['key', 'RESOTONE_TOKEN'], ['previewKey', 'RESOTONE_PREVIEW_TOKEN'], ['studio', 'RESOTONE_STUDIO']]) {
      expect(client!.code).toMatch(new RegExp(`^  ${option}: .*\\b${name}\\b.*,$`, 'm'))
    }
  })

  it.each(withClient)('%s sends the visitor of a moved page on, with the query, and only on this site', (f) => {
    const code = text(contentSnippets(f, site))
    expect(code).toContain('if (slug && page.slug !== slug)')
    expect(code).toContain('`/${encodeURI(page.slug)}')
  })

  it.each(withClient)('%s shows a draft only to Studio, and marks what it shows', (f) => {
    const code = text(previewSnippets(f, site))
    expect(code).toContain('resotone.previewHeaders()')
    expect(code).toContain("{...attrs({ path: 'data.title' })}")
    expect(code).toContain('{...attrs({ key: component._key, component: component._type })}')
    expect(text(contentSnippets(f, site)), 'a published page has no marks').not.toContain('attrs')
  })

  it('needs no file for the preview of a Nuxt site: the page of step 5 shows it', () => {
    expect(previewSnippets('nuxt', site)).toEqual([])
    expect(text(contentSnippets('nuxt', site))).toContain("resotoneAttrs({ path: 'data.title' })")
  })

  it('draws a page that has no components: the delivery API leaves them out', () => {
    const code = text(everything)
    expect(code).toContain('page.components?.map(')
    expect(code).toContain('(page.components ?? []).map(')
    expect(code).not.toContain('page.components.map(')
  })

  it('does not let the title be typed on the page: it is not a field of the content', () => {
    expect(text(everything)).not.toMatch(/data-resotone-text|text: true/)
  })

  it('builds with Next.js without cacheComponents, which refuses "instant"', () => {
    expect(KITS.next.create).toContain('--no-cache-components')
    const pages = [...contentSnippets('next', site), ...previewSnippets('next', site)].filter((s) => s.title.endsWith('/page.js'))
    expect(pages).toHaveLength(2)
    for (const { title, code } of pages) {
      expect(code, title).toContain('// export const instant = false')
      expect(code, title).not.toMatch(/^export const instant/m)
    }
  })

  it('finds its own file in SvelteKit without an alias, as $lib is gone', () => {
    const code = text([...contentSnippets('sveltekit', site), ...previewSnippets('sveltekit', site)])
    expect(code).not.toContain('$lib')
    expect(code).toContain("from '../../lib/server/resotone'")
    expect(code).toContain("from '../../../../lib/server/resotone'")
  })

  it('shows any other site the requests, the headers and a script tag', () => {
    expect(contentSnippets('other', site)).toEqual([
      { title: 'Terminal', language: 'bash', code: 'curl "$RESOTONE_URL/delivery/v1/release/tours/first?locale=da" \\\n  -H "Authorization: Bearer $RESOTONE_TOKEN"' },
    ])
    const [draft, headers, page] = previewSnippets('other', site)
    expect(draft!.code).toContain('$RESOTONE_PREVIEW_TOKEN')
    expect(headers!.code).toContain('Content-Security-Policy: frame-ancestors https://studio.example.com')
    expect(page!.code).toContain('<script src="https://cms.example.com/bridge/v2/resotone-bridge.js"></script>')
  })

  it('gives the address to enter in Studio, on the port of the framework', () => {
    expect(previewAddress('astro')).toBe('http://localhost:4321/preview/{type}/{slug}?token={token}&locale={locale}')
  })
})

it('keeps the folders of a slug and escapes the rest', () => {
  expect(slugPath('tours/été 1')).toBe('tours/%C3%A9t%C3%A9%201')
})
