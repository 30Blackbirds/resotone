// Comment threads, mentions and the small words around them (US-R124, R128).
import type { Comment, Member, Mention } from './types'

/** The most characters a comment, and a message in a review, can have. */
export const MAX_COMMENT = 5000

export interface Thread {
  comment: Comment
  replies: Comment[]
}

/** Top-level comments with their replies, oldest first; resolved threads only
 *  when asked for. A reply whose parent is missing is shown on its own. */
export function threads(list: Comment[], showResolved = false): Thread[] {
  const byId = new Map<string, Thread>()
  const out: Thread[] = []
  for (const c of list) {
    if (c.parentId && byId.has(c.parentId)) {
      byId.get(c.parentId)!.replies.push(c)
      continue
    }
    const t = { comment: c, replies: [] }
    byId.set(c.id, t)
    out.push(t)
  }
  return showResolved ? out : out.filter((t) => !t.comment.resolvedAt)
}

/** The number of resolved threads, for "Show resolved (n)". */
export function resolvedCount(list: Comment[]): number {
  return threads(list, true).filter((t) => t.comment.resolvedAt).length
}

/** Up to two initials: "Maja Jensen" → "MJ"; nothing known → "?". */
export function initials(name: string): string {
  const parts = name.trim().split(/\s+/).filter(Boolean)
  if (!parts.length) return '?'
  const first = parts[0]!.charAt(0)
  const last = parts.length > 1 ? parts.at(-1)!.charAt(0) : ''
  return (first + last).toUpperCase()
}

/** Where a stored text mentions someone: "@[their id]", never their name. */
const MENTION = /@\[([0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12})\]/gi

/** A stored text as the words in it and the ids of those it mentions, in turn. */
export type Part = { text: string } | { id: string }
export function textParts(text: string): Part[] {
  // split keeps what the group matched: every second piece is an id.
  return text.split(MENTION).map((s, i) => (i % 2 ? { id: s.toLowerCase() } : { text: s })).filter((p) => 'id' in p || p.text)
}

/** The ids of those a stored text mentions. */
export const mentionedIds = (text: string): string[] => textParts(text).flatMap((p) => ('id' in p ? [p.id] : []))

/** A stored text as a person writes it, with the names in it. */
export const written = (text: string, nameOf: (id: string) => string): string =>
  textParts(text).map((p) => ('id' in p ? `@${nameOf(p.id)}` : p.text)).join('')

const WORD = /[\p{L}\p{N}]/u

/** What a person wrote as it is stored: "@Name" becomes the member's id. The
 *  longest name wins, so "@Maja Jensen" is not read as "@Maja". When two members
 *  have the same name it is the one that was picked, in the order of `picked`. */
export function stored(text: string, members: Member[], picked: string[] = []): string {
  const left = [...picked]
  const named = members.filter((m) => m.name)
  let out = ''
  for (let i = 0; i < text.length; ) {
    const at = text[i] === '@' && !WORD.test(text[i - 1] ?? '') ? i + 1 : 0
    const here = at ? named.filter((m) => text.slice(at, at + m.name.length).toLowerCase() === m.name.toLowerCase() && !WORD.test(text[at + m.name.length] ?? '')) : []
    if (!here.length) {
      out += text[i++]
      continue
    }
    const length = Math.max(...here.map((m) => m.name.length))
    const same = here.filter((m) => m.name.length === length).map((m) => m.id)
    const id = left.find((p) => same.includes(p)) ?? same[0]!
    if (left.includes(id)) left.splice(left.indexOf(id), 1)
    out += `@[${id}]`
    i = at + length
  }
  return out
}

/** The "@query" being typed just before the cursor, or null. */
export function mentionQuery(before: string): string | null {
  const m = /(?:^|\s)@([^\s@]{0,40})$/.exec(before)
  return m ? m[1]! : null
}

/** Members whose name starts a word with the query. */
export function suggestMembers(query: string, members: Member[], max = 6): Member[] {
  const q = query.toLowerCase()
  return members.filter((m) => m.name.toLowerCase().split(/\s+/).some((w) => w.startsWith(q))).slice(0, max)
}

/** Replaces the "@query" at the end with the chosen name. */
export function insertMention(before: string, member: Member): string {
  return before.replace(/@([^\s@]{0,40})$/, `@${member.name.replaceAll('$', '$$$$')} `)
}

/** The address of a comment: its page with Comments open and what it is about
 *  selected. */
export const commentAddress = (m: Mention) => ({ path: `/${m.document.type}/${m.document.id}`, query: { comment: m.id, on: m.componentKey || undefined } })
