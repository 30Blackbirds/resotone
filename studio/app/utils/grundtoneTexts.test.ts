// grundtone's own texts are English. A component that shows or speaks one
// without being given Studio's would leave English in the Danish interface.
import { readFileSync, readdirSync } from 'node:fs'
import { join } from 'node:path'
import { describe, expect, it } from 'vitest'
import { counterTexts } from './grundtoneTexts'

/** What each tag must be given, when its other attributes match `when`. */
const NEEDS: { tag: string; attr: string; when?: RegExp }[] = [
  { tag: 'GTAlert', attr: 'close-label', when: /\bdismissible\b/ },
  { tag: 'GTConfirmDialog', attr: 'close-label' },
  { tag: 'GTKbd', attr: 'key-names', when: /^(?![^]*aria-hidden="true")/ },
  { tag: 'GTModal', attr: 'close-label', when: /^(?![^]*\bpersistent\b)/ },
  { tag: 'GTPasswordInput', attr: 'show-label' },
  { tag: 'GTSearchField', attr: 'button-label' },
  { tag: 'GTSelect', attr: 'placeholder' },
  { tag: 'GTSpinner', attr: 'aria-label' },
  { tag: 'GTTabs', attr: 'aria-label' },
  { tag: 'GTTextarea', attr: 'counterTexts', when: /max-chars/ },
  { tag: 'GTToastContainer', attr: 'close-label' },
]

function untold(source: string) {
  return NEEDS.flatMap(({ tag, attr, when }) =>
    [...source.matchAll(new RegExp(`<${tag}\\b((?:"[^"]*"|[^">])*)>`, 'g'))]
      .filter(([, attrs]) => (!when || when.test(attrs!)) && !attrs!.includes(attr))
      .map(() => `${tag} without ${attr}`),
  )
}

const root = join(process.cwd(), 'app')
const files = readdirSync(root, { recursive: true, encoding: 'utf8' }).filter((f) => f.endsWith('.vue'))

describe('the texts of grundtone components', () => {
  it('are given by Studio everywhere', () => {
    expect(files.length).toBeGreaterThan(50)
    expect(files.flatMap((f) => untold(readFileSync(join(root, f), 'utf8')).map((u) => `${f}: ${u}`))).toEqual([])
  })

  it('POSITIVE CONTROL: one that is missing is seen, one that is not needed is not', () => {
    expect(untold('<GTSpinner size="sm" />')).toEqual(['GTSpinner without aria-label'])
    expect(untold('<GTAlert variant="info">x</GTAlert><GTKbd keys="k" aria-hidden="true" />')).toEqual([])
  })

  it('count the characters of a text field', () => {
    const texts = counterTexts((key, params) => key.replace('{n}', String(params?.n)))
    expect(texts.counterText(12, 100)).toBe('Characters left: 12')
    expect(texts.overLimitText(3, 100)).toBe('Characters over the limit: 3')
  })
})
