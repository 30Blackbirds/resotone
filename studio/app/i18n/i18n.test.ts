// Keeps the interface language honest (US-R011): every text of the source is in
// every language, no translation is left over from a removed text, and no text
// is written past the dictionary.
import { readFileSync, readdirSync, statSync } from 'node:fs'
import { join, relative } from 'node:path'
import ts from 'typescript'
import { parse } from 'vue/compiler-sfc'
import { describe, expect, it, vi } from 'vitest'
import { API_TEXTS } from './apiTexts'
import { LANGUAGES, pickLanguage } from './languages'

vi.stubGlobal('useRuntimeConfig', () => ({ public: {} }))
const { formatAgo, formatDate, translate } = await import('../composables/useT')

const STUDIO = join(__dirname, '..', '..')
const ROOTS = ['app', 'server']
const IS_THIS_FEATURE = (path: string) => path.startsWith('app/i18n/')

function sources(dir: string): string[] {
  return readdirSync(dir).flatMap((name) => {
    const path = join(dir, name)
    if (statSync(path).isDirectory()) return sources(path)
    return /\.(vue|ts|css)$/.test(name) ? [path] : []
  })
}

const files = ROOTS.flatMap((root) => sources(join(STUDIO, root)))
  .map((path) => ({ path: relative(STUDIO, path), text: readFileSync(path, 'utf8') }))
  .filter((f) => !IS_THIS_FEATURE(f.path))

// A t('...') or t("...") call with a literal key. Handles escaped quotes.
const CALL = /\bt\(\s*(['"])((?:\\.|(?!\1).)*)\1/g
const keys = new Set([
  ...API_TEXTS,
  ...files
    .filter((f) => !/\.test\.ts$/.test(f.path))
    .flatMap((f) => [...f.text.matchAll(CALL)].map((m) => m[2]!.replace(/\\(['"])/g, '$1'))),
])
const translated = LANGUAGES.filter((l) => l.code !== 'en')

describe('the source', () => {
  it('uses t() at all, so the checks below are not passing on nothing', () => {
    expect(files.length).toBeGreaterThan(20)
    expect(keys.size).toBeGreaterThan(50)
    expect(translated.map((l) => l.code)).toContain('da')
  })

  it('has no Danish letters outside the dictionary', () => {
    const offenders = files.filter((f) => /[æøåÆØÅ]/.test(f.text)).map((f) => f.path)
    expect(offenders).toEqual([])
  })
})

describe.each(translated)('$name (US-R011 AC-1)', ({ texts }) => {
  it('has every text', () => {
    expect([...keys].filter((k) => !texts[k])).toEqual([])
  })

  it('has none for a text that is gone', () => {
    expect(Object.keys(texts).filter((k) => !keys.has(k))).toEqual([])
  })

  it('keeps the placeholders', () => {
    const names = (s: string) => [...new Set([...s.matchAll(/\{(\w+)\}/g)].map((m) => m[1]))].sort()
    const differ = Object.entries(texts).filter(([k, v]) => names(k).join() !== names(v).join())
    expect(differ).toEqual([])
  })
})

// --- Text written past the dictionary -------------------------------------------

const WORDS = /\p{L}{2,}/u
/** Attributes and props whose value a person reads or hears. */
const SAID = /^(alt|heading|label|lead|message|placeholder|text|title|(.*-)?(label|message|text))$/
/** What stays the same in every language: names, keys and written examples. */
const SAME = new Set(['Resotone', 'esc', 'Esc', 'Authorization', 'da', 'da, en', 'https://', 'https://www.example.com/preview/{type}/{slug}?token={token}'])
/** Names of services and keys, and the version line of a problem report, which
 *  is written for the project's maintainers. */
const NAMES = new Set(['Bandcamp', 'Vimeo', 'Tidal', 'Qobuz', 'Escape', 'Enter', 'Tab', 'Resotone version: ', 'Terminal', 'Nuxt', 'Astro'])
/** Named in code, shown through groupLabel(); and the prompt for a coding agent,
 *  which is in English whatever the interface is in. */
const STORED = new Set([
  'app/utils/fieldLayout.ts: Content',
  'app/utils/fieldLayout.ts: Settings',
  ...['Set up this ', 'Set up this site to read content from Resotone.', 'Work in the current site', 'Create a ', 'The guide to ', 'There is no Resotone package for this, only HTTP. This'].map((s) => `app/utils/gettingStarted.ts: ${s}`),
])
/** Calls that write to a log or a metric, or throw for a developer. */
const NOT_SHOWN = /^(console\.\w+|track|Error|TypeError|createError|definePageMeta)$/

interface TemplateNode {
  type: number
  tag?: string
  content?: string | { content: string }
  props?: { type: number; name: string; value?: { content: string }; exp?: { content: string } }[]
  children?: unknown[]
}

/** Texts in a template that no t() gives, and states shown in the API's own
 *  word, such as {{ d.status }}. */
function plainTexts(node: TemplateNode, out: string[] = []): string[] {
  const shown = (s: string) => WORDS.test(s) && !SAME.has(s.trim())
  if (node.type === 2 && typeof node.content === 'string' && shown(node.content)) out.push(node.content.trim())
  if (node.type === 5 && typeof node.content === 'object' && /^[\w.?!]+\.(status|role|state|access)$/.test(node.content.content)) out.push(node.content.content)
  if (node.tag === 'code' || node.tag === 'pre') return out
  for (const p of node.props ?? []) {
    if (p.type === 6 && p.value && SAID.test(p.name) && shown(p.value.content)) out.push(`${p.name}="${p.value.content}"`)
  }
  for (const c of node.children ?? []) if (c && typeof c === 'object') plainTexts(c as TemplateNode, out)
  return out
}

const callee = (n: ts.CallExpression | ts.NewExpression) => n.expression.getText()

/** String literals in code that read as a sentence and are not given to t(). */
function plainStrings(code: ts.SourceFile): string[] {
  const out: string[] = []
  const visit = (n: ts.Node) => {
    if ((ts.isCallExpression(n) || ts.isNewExpression(n)) && (callee(n) === 't' || NOT_SHOWN.test(callee(n)))) return
    if (ts.isImportDeclaration(n) || ts.isTypeNode(n)) return
    const text = ts.isStringLiteral(n) || ts.isNoSubstitutionTemplateLiteral(n) || ts.isTemplateHead(n) ? n.text : ''
    // "Two words" or one capitalised word; a class list has no capital, an
    // address or a header has other signs in it.
    if (/^[A-Z][a-z]+( [\p{L}\d,.'’()-]+)*[ .:…?!]*$/u.test(text) && !SAME.has(text) && !NAMES.has(text)) out.push(text)
    ts.forEachChild(n, visit)
  }
  visit(code)
  return out
}

/** Constants of a component that hold a text from when it was made: they would
 *  keep the old language when the person picks another. */
function heldTexts(code: ts.SourceFile): string[] {
  const translates = (n: ts.Node): boolean => {
    if (ts.isFunctionLike(n)) return false
    if (ts.isCallExpression(n)) {
      if (callee(n) === 't') return true
      if (n.arguments.some((a) => ts.isIdentifier(a) && a.text === 't') && !/^use[A-Z]/.test(callee(n))) return true
    }
    return ts.forEachChild(n, (c) => translates(c) || undefined) ?? false
  }
  return code.statements.filter((s) => ts.isVariableStatement(s) && translates(s)).map((s) => s.getText().split('\n')[0]!)
}

const parsed = files
  .filter((f) => /\.(vue|ts)$/.test(f.path) && !/\.test\.ts$/.test(f.path) && !f.path.startsWith('app/test/') && !f.path.startsWith('server/'))
  .map((f) => {
    const sfc = f.path.endsWith('.vue') ? parse(f.text).descriptor : null
    const script = sfc ? [sfc.script?.content, sfc.scriptSetup?.content].filter(Boolean).join('\n') : f.text
    return { path: f.path, template: sfc?.template?.ast as TemplateNode | undefined, code: ts.createSourceFile(f.path, script, ts.ScriptTarget.Latest, true) }
  })
const found = (of: (f: (typeof parsed)[number]) => string[]) => parsed.flatMap((f) => of(f).map((x) => `${f.path}: ${x}`))

describe('no text is written past the dictionary (US-R011 AC-1)', () => {
  it('in a template', () => {
    expect(found((f) => (f.template ? plainTexts(f.template) : []))).toEqual([])
  })

  it('in code', () => {
    expect(found((f) => plainStrings(f.code)).filter((x) => !STORED.has(x))).toEqual([])
  })

  it('and no key is put together where the checks above cannot read it', () => {
    const dynamic = (f: (typeof parsed)[number]) => {
      const out: string[] = []
      const visit = (n: ts.Node) => {
        const literal = (a?: ts.Node): boolean => !!a && (ts.isStringLiteral(a) || (ts.isConditionalExpression(a) && literal(a.whenTrue) && literal(a.whenFalse)))
        if (ts.isCallExpression(n) && callee(n) === 't' && !literal(n.arguments[0])) out.push(n.getText())
        ts.forEachChild(n, visit)
      }
      visit(f.code)
      return out
    }
    expect(found(dynamic)).toEqual(['app/utils/errorText.ts: t(key, Object.fromEntries(names.map((n, i) => [n, apiText(t, m[i + 1]!) ?? m[i + 1]!])))'])
  })

  it('or kept from before the person chose another language', () => {
    expect(found((f) => (f.template ? heldTexts(f.code) : []))).toEqual([])
  })

  it('and the checks see what they are for', () => {
    const { template, scriptSetup } = parse(`<script setup>const a = 'Save changes'; const b = t('Save'); const c = labels(t); const d = () => t('Save')</script><template><p title="Save it">Hello there {{ t('Save') }} {{ d.status }}</p></template>`).descriptor
    const code = ts.createSourceFile('x.ts', scriptSetup!.content, ts.ScriptTarget.Latest, true)
    expect(plainTexts(template!.ast as TemplateNode)).toEqual(['title="Save it"', 'Hello there', 'd.status'])
    expect(plainStrings(code)).toEqual(['Save changes'])
    expect(heldTexts(code)).toEqual(["const b = t('Save');", 'const c = labels(t);'])
  })
})

describe('translate', () => {
  it('returns English by default', () => {
    expect(translate('en', 'Settings')).toBe('Settings')
    expect(translate('da', 'Settings')).toBe('Indstillinger')
  })

  it('falls back to the English text when a key has no translation', () => {
    expect(translate('da', 'not a key anywhere')).toBe('not a key anywhere')
    expect(translate('xx', 'Settings')).toBe('Settings')
  })

  it('fills placeholders and leaves an unknown one visible', () => {
    expect(translate('en', 'Delete {name} from {place}?', { name: 'a' })).toBe('Delete a from {place}?')
  })

  it('fills a zero, and writes a number as the language does', () => {
    expect(translate('en', '{n} items', { n: 0 })).toBe('0 items')
    expect(translate('en', '{n} items', { n: 1234.5 })).toBe('1,234.5 items')
    expect(translate('da', '{n} items', { n: 1234.5 })).toBe('1.234,5 items')
  })
})

describe('dates (US-R011 AC-1)', () => {
  it('are written as the language writes them', () => {
    expect(formatDate('en', '2027-10-05T10:00:00Z')).toBe('5 Oct 2027')
    expect(formatDate('da', '2027-10-05T10:00:00Z')).toBe('5. okt. 2027')
    expect(formatDate('da', '2027-10-05T10:00:00Z', true)).toMatch(/^5\. okt\. 2027.*\d\d[.:]00$/)
    expect(formatDate('en', undefined)).toBe('')
  })

  it.each([
    ['2026-12-20T11:59:30Z', 'now', 'nu'],
    ['2026-12-20T11:55:00Z', '5 min ago', '5 min. siden'],
    ['2026-12-20T09:00:00Z', '3 hr ago', '3 timer siden'],
    ['2026-12-19T12:00:00Z', '1 day ago', '1 dag siden'],
    ['2026-11-01T12:00:00Z', '1 Nov 2026', '1. nov. 2026'],
    // A server whose clock is ahead has not saved in the future.
    ['2026-12-20T12:05:00Z', 'now', 'nu'],
  ])('say how long ago %s was', (iso, en, da) => {
    const now = new Date('2026-12-20T12:00:00Z')
    expect(formatAgo('en', iso, now)).toBe(en)
    expect(formatAgo('da', iso, now)).toBe(da)
  })

  it("use the reader's own time zone, not grundtone's", () => {
    const now = new Date('2026-12-20T12:00:00Z')
    vi.stubEnv('TZ', 'Pacific/Auckland')
    expect(formatAgo('en', '2026-11-01T12:00:00Z', now)).toBe('2 Nov 2026')
    expect(formatDate('en', '2026-11-01T12:00:00Z')).toBe('2 Nov 2026')
    vi.stubEnv('TZ', 'America/Los_Angeles')
    expect(formatAgo('en', '2026-11-01T02:00:00Z', now)).toBe('31 Oct 2026')
    vi.unstubAllEnvs()
  })
})

describe('which language (US-R011 AC-5)', () => {
  it("is the person's own, else the installation's, else English", () => {
    expect(pickLanguage('da', 'en').code).toBe('da')
    expect(pickLanguage(undefined, 'da').code).toBe('da')
    expect(pickLanguage('xx', 'da').code).toBe('da')
    expect(pickLanguage(undefined, undefined).code).toBe('en')
  })
})
