// The code Getting started shows (US-R301, US-R302): it is code, it holds this
// installation's addresses and never a key, and it names no package of ours.
// That the requests are answered is checked against a server in
// e2e/features/getting-started.
import ts from 'typescript'
import { compileScript, compileTemplate, parse } from 'vue/compiler-sfc'
import { describe, expect, it } from 'vitest'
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
const everything = FRAMEWORKS.flatMap((f) => SOURCES.flatMap((s) => [...appSnippets(f, s, site), ...contentSnippets(f, site), ...previewSnippets(f, site)]))

/** What is wrong with the syntax of a script. */
function problems(code: string): string[] {
  const { diagnostics = [] } = ts.transpileModule(code, { fileName: 'x.tsx', reportDiagnostics: true, compilerOptions: { jsx: ts.JsxEmit.Preserve, module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ESNext } })
  return diagnostics.map((d) => ts.flattenDiagnosticMessageText(d.messageText, ' '))
}
/** The scripts in a snippet, as a module each. */
function scripts({ title, language, code }: Snippet): string[] {
  if (title === 'next.config.ts') return [`const nextConfig = {\n${code}\n}`]
  if (language === 'javascript') return [code]
  const tags = [...code.matchAll(/<script(?! is:inline src| src)[^>]*>\n([\s\S]*?)<\/script>/g)].map((m) => m[1]!)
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
    const text = everything.map((s) => s.code).join('\n')
    expect(text.match(/rk_(pub|prv)_[^\s]*/g)!.every((k) => /^rk_(pub|prv)_…$/.test(k))).toBe(true)
  })

  it('names no package that does not exist', () => {
    const text = everything.map((s) => s.code).join('\n')
    expect(text).not.toContain('@resotone/')
    const used = [...text.matchAll(/from '([^']+)'/g)].map((m) => m[1]!).filter((from) => !/^[.@$]?\.?\/|^\$/.test(from))
    expect([...new Set(used)].sort()).toEqual(['@sveltejs/kit', '@sveltejs/kit/env', 'astro:env/server', 'next/navigation', 'react', 'svelte'])
  })
})

describe('step 4, the app', () => {
  it('starts with the command of the framework for a new site, and has only settings for one that exists', () => {
    for (const f of own) {
      expect(appSnippets(f, 'new', site)[0]!.code, f).toContain(`${KITS[f].create}\ncd web`)
      expect(appSnippets(f, 'existing', site).map((s) => s.code).join('\n'), f).not.toContain(KITS[f].create)
    }
    expect(appSnippets('nuxt', 'existing', site)).toEqual([envSnippet(site)])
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
  it.each(own)('%s asks for the type and the language of the project, on the server', (f) => {
    const [client] = contentSnippets(f, site)
    expect(client!.code).toContain("getPage(slug, locale = 'da')")
    expect(client!.code).toContain('`release/${slug}`')
    expect(contentSnippets(f, site).map((s) => s.code).join('\n')).toContain("'tours/first'")
  })

  it.each(own)('%s shows a draft only with a token, and only to Studio', (f) => {
    const code = previewSnippets(f, site).map((s) => s.code).join('\n')
    expect(code).toContain('if (!token) return null')
    expect(code).toContain('/bridge/v2/resotone-bridge.js')
    expect(code).toContain('frame-ancestors')
    expect(code).toContain("'no-store'")
    expect(code).toContain("'no-referrer'")
    expect(code).toContain('data-resotone-key')
  })

  it('draws a page that has no components: the delivery API leaves them out', () => {
    const code = everything.map((s) => s.code).join('\n')
    expect(code).toContain('page.components?.map(')
    expect(code).toContain('(page.components ?? []).map(')
    expect(code).not.toContain('page.components.map(')
  })

  it('does not let the title be typed on the page: it is not a field of the content', () => {
    expect(everything.map((s) => s.code).join('\n')).not.toContain('data-resotone-text')
  })

  it('says which setting is missing, and not the address with the token', () => {
    for (const f of own) expect(contentSnippets(f, site)[0]!.code, f).toContain("if (!RESOTONE_URL) throw new Error('RESOTONE_URL is not set on this server')")
  })

  it('keeps no copy of a draft the Nuxt page reads as data', () => {
    const { code } = previewSnippets('nuxt', site).find((s) => s.title.startsWith('server/api/preview'))!
    expect(code.indexOf("setResponseHeader(event, 'Cache-Control', 'no-store')")).toBeGreaterThan(0)
    expect(code.indexOf('no-store')).toBeLessThan(code.indexOf('getDraft('))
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
    const code = [...contentSnippets('sveltekit', site), ...previewSnippets('sveltekit', site)].map((s) => s.code).join('\n')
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
