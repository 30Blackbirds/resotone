// Comment threads, mentions and the small words around them (US-R124, R128).
import type { Comment, Member } from './types'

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

/** The ids of the members named "@Name" in the text, longest names first so
 *  "@Maja Jensen" is not read as "@Maja". */
export function mentionedIds(text: string, members: Member[]): string[] {
  const lower = text.toLowerCase()
  const ids: string[] = []
  const sorted = [...members].filter((m) => m.name).sort((a, b) => b.name.length - a.name.length)
  let rest = lower
  for (const m of sorted) {
    const needle = `@${m.name.toLowerCase()}`
    if (rest.includes(needle)) {
      ids.push(m.id)
      rest = rest.split(needle).join(' ')
    }
  }
  return ids
}

/** The "@query" being typed at the end of the text, or null. */
export function mentionQuery(text: string): string | null {
  const m = /(?:^|\s)@([^\s@]{0,40})$/.exec(text)
  return m ? m[1]! : null
}

/** Members whose name starts a word with the query. */
export function suggestMembers(query: string, members: Member[], max = 6): Member[] {
  const q = query.toLowerCase()
  return members.filter((m) => m.name.toLowerCase().split(/\s+/).some((w) => w.startsWith(q))).slice(0, max)
}

/** Replaces the "@query" at the end with the chosen name. */
export function insertMention(text: string, member: Member): string {
  return text.replace(/@([^\s@]{0,40})$/, `@${member.name} `)
}

/** "just now", "5 min ago", "3 h ago", "2 days ago", then the date. */
export function relativeTime(t: Translate, date: (iso: string) => string, iso: string, now = new Date()): string {
  const s = Math.max(0, Math.round((now.getTime() - new Date(iso).getTime()) / 1000))
  if (s < 60) return t('just now')
  if (s < 3600) return t('{n} min ago', { n: Math.floor(s / 60) })
  if (s < 86400) return t('{n} h ago', { n: Math.floor(s / 3600) })
  const d = Math.floor(s / 86400)
  if (d < 7) return d === 1 ? t('1 day ago') : t('{n} days ago', { n: d })
  return date(iso)
}

/** A comment's component, or "component deleted" when the body has no such
 *  component any more. */
export function componentLabel(key: string, keys: Set<string>): { label: string; deleted: boolean } {
  if (!key) return { label: 'page', deleted: false }
  return keys.has(key) ? { label: key, deleted: false } : { label: key, deleted: true }
}

/** Every component _key in a body, nested ones too. */
export function componentKeys(body: unknown, out = new Set<string>()): Set<string> {
  if (Array.isArray(body)) body.forEach((v) => componentKeys(v, out))
  else if (body && typeof body === 'object') {
    const o = body as Record<string, unknown>
    if (typeof o._key === 'string') out.add(o._key)
    Object.values(o).forEach((v) => componentKeys(v, out))
  }
  return out
}
