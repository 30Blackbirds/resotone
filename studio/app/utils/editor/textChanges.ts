// The words that differ between two texts (US-R168), and in rich text the
// formatting that does. Pure: what a link or an image is called is asked for.
import { diffArrays } from 'diff'
import { isObject } from '~/utils/isObject'
import type { Obj } from '~/utils/richText/portableText'
import { stable } from './dirty'

type Kind = 'added' | 'removed'

/** What happened to the formatting of some words. */
export interface Formatting {
  /** A mark ('strong', 'link', …) that was put on, or taken off. */
  mark: string
  on: boolean
  /** The link that was put on. */
  link?: Obj
}

export interface Part {
  text: string
  /** Neither is the same in both. */
  kind?: Kind
  formatting?: Formatting[]
}

/** One paragraph, or one image or component in the text. */
export interface Line {
  /** Added or removed as a whole. */
  kind?: Kind
  parts: Part[]
  /** How the paragraph is set, when that changed: its style and list. */
  set?: { before: Setting; now: Setting }
}
export interface Setting {
  style: string
  list?: string
  level?: number
}

/** More differences than this and the texts have little in common: then the old
 *  one is shown removed and the new one added. It bounds the work, too. */
const MOST = 1000

/** Words with what joins them ("midnight-harbour", "14.30"), white space, and
 *  every other character alone. */
const TOKENS = /[\p{L}\p{N}\p{M}]+(?:[-'’.,:][\p{L}\p{N}\p{M}]+)*|\s+|[^\s]/gu
const tokensOf = (text: string): string[] => text.match(TOKENS) ?? []

interface Token {
  text: string
  marks: Obj[]
}

/** The differences between two lists; past MOST, all of one and all of the other. */
function differences<T>(before: T[], now: T[], comparator: (a: T, b: T) => boolean) {
  return diffArrays(before, now, { comparator, maxEditLength: MOST }) ?? [
    { value: before, count: before.length, added: false, removed: true },
    { value: now, count: now.length, added: true, removed: false },
  ]
}

const isSpace = (tokens: Token[]) => tokens.every((x) => !x.text.trim())

/** The runs of two lists of tokens: the same, removed or added. */
function runsOf(before: Token[], now: Token[]): { kind?: Kind; tokens: Token[]; was: Token[] }[] {
  let at = 0
  const runs: { kind?: Kind; tokens: Token[]; was: Token[] }[] = []
  for (const c of differences(before, now, (a, b) => a.text === b.text)) {
    const was = c.added ? [] : before.slice(at, at + c.count)
    at += was.length
    runs.push({ kind: c.added ? 'added' : c.removed ? 'removed' : undefined, tokens: c.value, was })
  }
  // "Saturday 14" became "Friday 13": one change, not two with a space between.
  const out: typeof runs = []
  for (let i = 0; i < runs.length; ) {
    let [removed, added]: [Token[], Token[]] = [[], []]
    const start = i
    for (; i < runs.length; i++) {
      const run = runs[i]!
      if (run.kind === 'removed') removed = [...removed, ...run.tokens]
      else if (run.kind === 'added') added = [...added, ...run.tokens]
      else if (i > start && i < runs.length - 1 && removed.length && added.length && isSpace(run.tokens)) {
        removed = [...removed, ...run.was]
        added = [...added, ...run.tokens]
      } else break
    }
    if (removed.length) out.push({ kind: 'removed', tokens: removed, was: [] })
    if (added.length) out.push({ kind: 'added', tokens: added, was: [] })
    if (i === start) out.push(runs[i++]!)
  }
  return out
}

const nameOf = (mark: Obj) => String(mark._type)

function formattingOf(was: Obj[], is: Obj[]): Formatting[] {
  const on = is.filter((m) => !was.some((x) => stable(x) === stable(m)))
  return [
    ...was.filter((m) => !is.some((x) => nameOf(x) === nameOf(m))).map((m) => ({ mark: nameOf(m), on: false })),
    ...on.map((m) => ({ mark: nameOf(m), on: true, ...(nameOf(m) === 'link' ? { link: m } : {}) })),
  ]
}

/** One run as parts: a new one where the formatting changed in another way. */
function partsOf({ kind, tokens, was }: ReturnType<typeof runsOf>[number]): Part[] {
  const parts: Part[] = []
  let last = ''
  tokens.forEach((token, i) => {
    // New words say where they link to; that they are bold is on the page.
    const before = kind ? token.marks.filter((m) => nameOf(m) !== 'link' || kind === 'removed') : was[i]!.marks
    const formatting = before === token.marks ? [] : formattingOf(before, token.marks)
    const key = formatting.length ? stable(formatting) : ''
    const open = parts.at(-1)
    if (open && key === last) open.text += token.text
    else parts.push({ text: token.text, ...(kind ? { kind } : {}), ...(formatting.length ? { formatting } : {}) })
    last = key
  })
  return parts
}

const compareTokens = (before: Token[], now: Token[]): Part[] => runsOf(before, now).flatMap(partsOf)

const plain = (text: string): Token[] => tokensOf(text).map((x) => ({ text: x, marks: [] }))

/** The words of two plain texts. */
export const compareWords = (before: string, now: string): Part[] => compareTokens(plain(before), plain(now))

// --- rich text ---------------------------------------------------------------------

/** What an object in the text is called: an image, a component. */
export type NameObject = (object: Obj) => string

const isBlock = (v: Obj) => Array.isArray(v.children)
const withoutKey = ({ _key, ...rest }: Obj): Obj => rest

function blockTokens(block: Obj, name: NameObject): Token[] {
  const defs = new Map((Array.isArray(block.markDefs) ? block.markDefs : []).filter(isObject).map((d) => [d._key, withoutKey(d)]))
  return (block.children as unknown[]).filter(isObject).flatMap((child) => {
    const marks = (Array.isArray(child.marks) ? child.marks : []).map((m): Obj => defs.get(m) ?? { _type: String(m) })
    const words = typeof child.text === 'string' ? tokensOf(child.text) : [name(child)]
    return words.map((text) => ({ text, marks }))
  })
}

const settingOf = (b: Obj): Setting => ({
  style: typeof b.style === 'string' ? b.style : 'normal',
  ...(typeof b.listItem === 'string' ? { list: b.listItem, level: typeof b.level === 'number' ? b.level : 1 } : {}),
})

/** What a block says, whatever its keys are: they only tie its parts together. */
const sayingOf = (block: Obj): string => stable(isBlock(block) ? [settingOf(block), blockTokens(block, stable)] : withoutKey(block))

/** The paragraphs of a rich text that changed, and the objects in it. A
 *  paragraph is the same one when it has the same key or says the same. */
export function compareRichText(before: unknown, now: unknown, name: NameObject): Line[] {
  const blocks = (v: unknown) => (Array.isArray(v) ? v : []).filter(isObject).map((block) => ({ block, key: block._key, says: sayingOf(block) }))
  const [was, is] = [blocks(before), blocks(now)]
  const tokens = (b: Obj) => (isBlock(b) ? blockTokens(b, name) : plain(name(b)))
  const whole = (b: Obj, kind: Kind): Line => ({
    kind, parts: compareTokens(kind === 'removed' ? tokens(b) : [], kind === 'added' ? tokens(b) : []),
  })
  let at = 0
  const lines: Line[] = []
  for (const c of differences(was, is, (a, b) => a.says === b.says || (!!a.key && a.key === b.key))) {
    if (c.added || c.removed) {
      if (c.removed) at += c.count
      lines.push(...c.value.map((x) => whole(x.block, c.added ? 'added' : 'removed')))
      continue
    }
    for (const { block, says } of c.value) {
      const old = was[at++]!
      if (old.says === says) continue
      const [a, b] = [settingOf(old.block), settingOf(block)]
      lines.push({ parts: compareTokens(tokens(old.block), tokens(block)), ...(isBlock(block) && stable(a) !== stable(b) ? { set: { before: a, now: b } } : {}) })
    }
  }
  // An empty paragraph more or less is nothing to read.
  return lines.filter((l) => l.set || l.parts.some((p) => p.text.trim()))
}
