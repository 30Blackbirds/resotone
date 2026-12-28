// The media library's data and the rules around it, kept out of the components
// so they can be tested without a browser. The shapes follow
// GET/PATCH /api/v1/assets and /api/v1/asset-folders (docs/api/openapi.yaml).
import { formatBytes } from '@grundtone/utils'
import { errorText } from '~/utils/errorText'
import type { Translate } from '~/utils/shell'
import { atLeast } from '~/utils/workspace'
import { tagName } from './names'

export type MediaKind = 'image' | 'file'
export type FileKind = 'image' | 'document' | 'video' | 'audio'
export type KindFilter = '' | FileKind

export interface Focus {
  x: number
  y: number
}

export interface MediaAsset {
  id: string
  kind: MediaKind
  filename: string
  mime: string
  sizeBytes: number
  width?: number | null
  height?: number | null
  /** How many pages a PDF has, when that is known. */
  pages?: number
  folderId: string | null
  /** The alt text in the installation's main language. */
  alt: string
  /** The alt text in other languages, by language tag. */
  altTexts: Record<string, string>
  /** An image that needs no alt text. */
  decorative: boolean
  copyright: string
  focus: Focus | null
  tags: string[]
  createdAt: string
  updatedAt: string
  deletedAt?: string | null
  url: string
  previewUrl?: string
  /** The smaller versions of the image could not be made. */
  variantsFailed: boolean
}

export interface MediaFolder {
  id: string
  name: string
  count: number
}

/** The project's upload rules, as the list response carries them. */
export interface MediaRules {
  maxBytes: number
  allowedTypes: string[]
  requireAlt: boolean
}

export interface MediaPage {
  assets: MediaAsset[]
  total: number
  nextCursor: string | null
  rules: MediaRules
}

export interface MediaUse {
  documentId: string
  type: string
  title: string
  slug: string
  status: string
  deleted: boolean
  fields: string[]
}

export interface ListQuery {
  folder?: string | null
  q?: string
  /** Only these kinds; none is every kind. */
  kinds?: FileKind[]
  unused?: boolean
  cursor?: string
  limit?: number
  deleted?: 'only'
}

/** A details change: only the keys present are sent. null clears folder/focus. */
export interface AssetPatch {
  filename?: string
  alt?: string
  /** Changes the languages it names; '' takes a text away. */
  altTexts?: Record<string, string>
  decorative?: boolean
  copyright?: string
  tags?: string[]
  folderId?: string | null
  focus?: Focus | null
}

export const FILE_KINDS: FileKind[] = ['image', 'document', 'video', 'audio']

/** The kinds an asset field takes, from its Allowed files; none is every kind. */
export function fieldKinds(assetKinds: string[] | undefined): FileKind[] {
  const singular: Record<string, FileKind> = { images: 'image', documents: 'document', videos: 'video', audio: 'audio' }
  const allowed = FILE_KINDS.filter((k) => assetKinds?.some((a) => singular[a] === k))
  return allowed.length === FILE_KINDS.length ? [] : allowed
}

/** The query string of a listing, without empty parameters. */
export function listQuery(q: ListQuery): string {
  const p = new URLSearchParams()
  if (q.folder) p.set('folder', q.folder)
  const text = q.q?.trim()
  if (text) p.set('q', text)
  if (q.kinds?.length) p.set('kind', q.kinds.join(','))
  if (q.unused) p.set('unused', 'true')
  if (q.deleted) p.set('deleted', q.deleted)
  if (q.cursor) p.set('cursor', q.cursor)
  if (q.limit) p.set('limit', String(q.limit))
  const s = p.toString()
  return s ? `?${s}` : ''
}

/** A file's size, and its pixels or pages when known: "1.5 MB · 1600×900".
 *  1 KB is 1024 bytes, as the server's 413 says it (grundtone's formatBytes). */
export function sizeLine(t: Translate, a: Pick<MediaAsset, 'sizeBytes' | 'width' | 'height' | 'pages'>, locale: string): string {
  const size = formatBytes(a.sizeBytes, locale)
  if (a.width) return `${size} · ${a.width}×${a.height}`
  if (a.pages) return `${size} · ${a.pages === 1 ? t('{n} page', { n: 1 }) : t('{n} pages', { n: a.pages })}`
  return size
}

/** Which filter a file falls under, the same split the server makes. */
export function kindOf(mime: string): FileKind {
  if (mime.startsWith('image/')) return 'image'
  if (mime.startsWith('video/')) return 'video'
  if (mime.startsWith('audio/')) return 'audio'
  return 'document'
}

export type UploadRefusal =
  | { reason: 'too_large'; maxBytes: number }
  | { reason: 'type_not_allowed'; allowed: string[] }
  | { reason: 'kind_not_allowed' }

/**
 * The browser's early check of a file against the project's rules, and the
 * kinds a field takes when one asks, so a file of no use is never sent. The server checks again on the bytes
 * themselves; a browser that guesses no type defers to it.
 */
export function checkUpload(file: { size: number; type: string }, rules: MediaRules, kinds: readonly FileKind[] = []): UploadRefusal | null {
  if (rules.maxBytes > 0 && file.size > rules.maxBytes) return { reason: 'too_large', maxBytes: rules.maxBytes }
  if (file.type && rules.allowedTypes.length > 0 && !typeAllowed(file.type, rules.allowedTypes)) {
    return { reason: 'type_not_allowed', allowed: rules.allowedTypes }
  }
  if (file.type && kinds.length > 0 && !kinds.includes(kindOf(file.type))) return { reason: 'kind_not_allowed' }
  return null
}

function typeAllowed(mime: string, allowed: string[]): boolean {
  const m = mime.toLowerCase()
  return allowed.some((a) => {
    const t = a.toLowerCase()
    return t.endsWith('/*') ? m.startsWith(t.slice(0, -1)) : m === t
  })
}

/** An image without alt text that is not marked as needing none: the library
 *  marks it and asks after upload. */
export function needsAlt(a: Pick<MediaAsset, 'kind' | 'alt' | 'decorative'>): boolean {
  return a.kind === 'image' && !a.decorative && a.alt.trim() === ''
}

/** The languages a file's alt text can be in: the main one, the project's, and
 *  any the file has a text in already. */
export function altLanguages(main: string, project: readonly string[], a: Pick<MediaAsset, 'altTexts'>): string[] {
  return [...new Set([main, ...project, ...Object.keys(a.altTexts).sort()])]
}

/** What a language is called in the interface language: "Danish". */
export function languageName(tag: string, locale: string): string {
  let name = tag
  try {
    name = new Intl.DisplayNames([locale], { type: 'language' }).of(tag) ?? tag
  } catch {
    // not a tag the browser knows: shown as it is
  }
  return name.charAt(0).toLocaleUpperCase(locale) + name.slice(1)
}

/** Tags typed as "a, b ,a": shaped by tagName, empties and repeats dropped, order kept. */
export function parseTags(text: string): string[] {
  const out: string[] = []
  for (const raw of text.split(',')) {
    const t = tagName(raw)
    if (t && !out.includes(t)) out.push(t)
  }
  return out
}

/** A text field of the details; `alt:en` is the alt text in English, `alt` the
 *  one in the main language. */
export type DetailKey = 'filename' | 'alt' | 'copyright' | 'tags' | `alt:${string}`

/** What a text field of the details shows for a file. */
export function detailText(a: MediaAsset, key: DetailKey): string {
  if (key === 'tags') return a.tags.join(', ')
  if (key === 'filename' || key === 'alt' || key === 'copyright') return a[key]
  return a.altTexts[key.slice(4)] ?? ''
}

/** The change that saves one text field, or null when it says what the file says. */
export function detailPatch(a: MediaAsset, key: DetailKey, text: string): AssetPatch | null {
  if (key === 'tags') {
    const tags = parseTags(text)
    return tags.join() === a.tags.join() ? null : { tags }
  }
  const value = text.trim()
  if (value === detailText(a, key)) return null
  if (key === 'filename' || key === 'alt' || key === 'copyright') return { [key]: value }
  return { altTexts: { [key.slice(4)]: value } }
}

/** Adds a later page to the files already shown, skipping any shown twice. */
export function appendPage(shown: MediaAsset[], next: MediaAsset[]): MediaAsset[] {
  const ids = new Set(shown.map((a) => a.id))
  return [...shown, ...next.filter((a) => !ids.has(a.id))]
}

/** A server answer as the library shows it; the code picks the message. */
export interface MediaProblem {
  code: string
  message: string
  uses?: MediaUse[]
  count?: number
  maxBytes?: number
  allowed?: string[]
  /** For unknown_tag: the tags the project does not have. */
  tags?: string[]
  /** For duplicate: the file the library has already. */
  asset?: MediaAsset
}

export function problemOf(t: Translate, err: unknown): MediaProblem {
  const data = (err as { data?: Record<string, unknown> })?.data
  if (data && typeof data === 'object') {
    return {
      code: typeof data.code === 'string' ? data.code : 'error',
      message: errorText(t, err),
      uses: Array.isArray(data.uses) ? (data.uses as MediaUse[]) : undefined,
      count: typeof data.count === 'number' ? data.count : undefined,
      maxBytes: typeof data.maxBytes === 'number' ? data.maxBytes : undefined,
      allowed: Array.isArray(data.allowed) ? (data.allowed as string[]) : undefined,
      ...(Array.isArray(data.tags) ? { tags: data.tags as string[] } : {}),
      ...(data.code === 'duplicate' ? { asset: data.asset as MediaAsset } : {}),
    }
  }
  return { code: 'error', message: errorText(t, err) }
}

/** Who may change the library: Viewers browse and download only. */
export function canEditMedia(role: string | undefined): boolean {
  return atLeast(role, 'editor')
}

/** Who may delete a file in the bin permanently: Admins only, as the server. */
export function canPurgeMedia(role: string | undefined): boolean {
  return role === 'admin'
}
