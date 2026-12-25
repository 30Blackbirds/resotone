// Studio draws no icons of its own: every icon comes from @grundtone/icons,
// and a character that looks like one (an arrow, a cross, an emoji) is not
// used instead. These cells read the source, so a new one is caught.
import { readFileSync, readdirSync } from 'node:fs'
import { join } from 'node:path'
import { pixelIconRegistry as iconRegistry } from '@grundtone/icons'
import { describe, expect, it } from 'vitest'
import { STUDIO_ICONS } from './icons'

const SYMBOL =
  /[\u2190-\u21ff\u2300-\u23ff\u25a0-\u27bf\u2900-\u297f\u2b00-\u2bff\u00b6\u2022\u2139]|\p{Extended_Pictographic}|&(?:times|[lrud]arr|check|cross|bull);|['">`]\+ \p{Lu}/u

/** The source without comments and CSS, which may hold what no reader sees. */
const visible = (source: string) =>
  source
    .replace(/<style[\s\S]*?<\/style>/g, '')
    .replace(/<!--[\s\S]*?-->/g, '')
    .replace(/\/\*[\s\S]*?\*\//g, '')
    .replace(/(^|\s)\/\/.*$/gm, '')

const root = join(process.cwd(), 'app')
const files = readdirSync(root, { recursive: true, encoding: 'utf8' }).filter((f) => /\.(vue|ts)$/.test(f) && !f.endsWith('.test.ts'))
const sources = files.map((f) => [f, visible(readFileSync(join(root, f), 'utf8'))] as const)

describe('icons', () => {
  it('are all grundtone\'s own', () => {
    for (const [name, icon] of Object.entries(STUDIO_ICONS)) expect(icon, name).toBe(iconRegistry[name as keyof typeof iconRegistry])
  })

  it('are never a symbol or an emoji in the text', () => {
    expect(files.length).toBeGreaterThan(50)
    expect(sources.filter(([, s]) => SYMBOL.test(s)).map(([f, s]) => `${f}: ${s.match(SYMBOL)![0]}`)).toEqual([])
  })

  it('are never drawn as SVG in a component', () => {
    expect(sources.filter(([f, s]) => f.endsWith('.vue') && s.includes('<svg')).map(([f]) => f)).toEqual([])
  })

  it('POSITIVE CONTROL: the symbols it looks for are seen, and ordinary text is not', () => {
    for (const s of ['✕', '→', '⚙', '🔗', '¶', '&times;', "'+ New"]) expect(SYMBOL.test(s), s).toBe(true)
    expect(SYMBOL.test('1600×900 · 1.5 MB …')).toBe(false)
  })
})
