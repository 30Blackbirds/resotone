// What a stored value says to a person (US-R168): the name of a page, a file or
// a choice, a date, yes or no. Never an id.
import type { Field } from '~/composables/useResonans'
import { defaultLabel } from '~/utils/components'
import { isObject } from '~/utils/isObject'
import { CODE, NORMAL, plainText, QUOTE, type Obj } from '~/utils/richText/portableText'
import type { Translate } from '~/utils/shell'
import { assetIdOf } from './assetValue'
import { isTitle, isAddress, storedField, type Moved, type Row } from './compare'
import type { Formatting, Setting } from './textChanges'

/** What ids and dates are called; '' for a name that is still being read. */
export interface Names {
  page: (id: string) => string
  file: (id: string) => string
  /** A choice of an Option field, from its list or typed on it. */
  choice: (field: Pick<Field, 'list' | 'options' | 'optionNames'>, value: string) => string
  date: (iso: string, time: boolean) => string
}

export function wordsFor(t: Translate, names: Names) {
  function linkWords(link: Obj): string {
    const target = String(link.target ?? link.href ?? '')
    const to = link.kind === 'page' ? names.page(target) : link.kind === 'asset' ? names.file(target) : target
    return link.newTab ? t('{to}, in a new tab', { to }) : to
  }

  /** The fields of an object, each by name: what no field type says. */
  const objectWords = (o: Obj): string =>
    Object.entries(o)
      .filter(([k, v]) => k !== '_type' && k !== '_key' && v !== null && v !== '')
      .map(([k, v]) => `${defaultLabel(k)}: ${valueWords(storedField(k, v), v)}`)
      .join(', ')

  function valueWords(field: Field, v: unknown): string {
    if (v === undefined || v === null || v === '') return ''
    if (typeof v === 'boolean') return v ? t('Yes') : t('No')
    if (Array.isArray(v)) {
      if (field.type === 'richtext') return plainText(v)
      // A line for each: a name may have a comma in it.
      return v.map((x) => (isObject(x) ? objectWords(x) : valueWords(field, x))).join('\n')
    }
    if (field.type === 'asset') return names.file(assetIdOf(v))
    if (isObject(v)) {
      if (field.type === 'link') return linkWords(v)
      return typeof v.url === 'string' ? v.url : objectWords(v)
    }
    const text = String(v)
    if (field.type === 'reference') return names.page(text)
    if (field.type === 'enum') return names.choice(field, text)
    if (field.type === 'date' || field.type === 'datetime') return Number.isNaN(Date.parse(text)) ? text : names.date(text, text.includes('T'))
    return text
  }

  /** An image, a component or another object in a rich text. */
  function objectName(o: Obj): string {
    const { asset, ...rest } = o
    const file = typeof asset === 'string' ? names.file(asset) : ''
    return [String(o._type) === 'image' ? t('Image') : String(o._type), file, objectWords(rest)].filter(Boolean).join(' · ')
  }

  return { valueWords, linkWords, objectName }
}

/** The formatting of rich text in words: "bold", "in italics". */
const marks = (t: Translate): Record<string, [on: string, off: string]> => ({
  strong: [t('now bold'), t('no longer bold')],
  em: [t('now italic'), t('no longer italic')],
  underline: [t('now underlined'), t('no longer underlined')],
  'strike-through': [t('now struck through'), t('no longer struck through')],
  code: [t('now code'), t('no longer code')],
  link: ['', t('no longer a link')],
})

export function formattingWords(t: Translate, { mark, on, link }: Formatting, linkWords: (link: Obj) => string): string {
  if (on && link) return t('links to {to}', { to: linkWords(link) })
  const words = marks(t)[mark]
  if (words) return words[on ? 0 : 1]
  return on ? t('now {format}', { format: mark }) : t('no longer {format}', { format: mark })
}

export function settingWords(t: Translate, { style, list, level = 1 }: Setting): string {
  const name = (() => {
    if (list) return list === 'number' ? t('Numbered list') : t('Bulleted list')
    if (/^h[1-6]$/.test(style)) return t('Heading {level}', { level: style[1]! })
    return { [NORMAL]: t('Paragraph'), [QUOTE]: t('Quote'), [CODE]: t('Code') }[style] ?? style
  })()
  return level > 1 ? t('{name}, level {n}', { name, n: level }) : name
}

/** What a row is about: the field, and which of its languages. */
export function rowLabel(t: Translate, row: Row, label: (f: Field) => string, language: (code: string) => string): string {
  const name = isTitle(row.field) ? t('Title') : isAddress(row.field) ? t('Address') : label(row.field)
  return [name, ...(row.alt ? [t('Alt text')] : []), ...(row.language ? [language(row.language)] : [])].join(' · ')
}

/** How a component moved. */
export function movedWords(t: Translate, moved: Moved, pageTitle: string): string {
  if ('from' in moved) return t('Was number {from}, is now number {to}.', moved)
  const inside = (p: typeof moved.out) => p.parent?.component._type ?? pageTitle
  return t('Was in {from}, is now in {to}.', { from: inside(moved.out), to: inside(moved.into) })
}
