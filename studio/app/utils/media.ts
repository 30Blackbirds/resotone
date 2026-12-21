// The media library's data and the rules around it, kept out of the components
// so they can be tested without a browser. The shapes follow
// GET/PATCH /api/v1/assets and /api/v1/asset-folders (docs/api/openapi.yaml).

export type MediaKind = 'image' | 'file'
export type KindFilter = '' | 'image' | 'document' | 'video' | 'audio'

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
  folderId: string | null
  alt: string
  copyright: string
  focus: Focus | null
  tags: string[]
  createdAt: string
  updatedAt: string
  deletedAt?: string | null
  url: string
  previewUrl?: string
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
  kind?: KindFilter
  unused?: boolean
  cursor?: string
  limit?: number
  deleted?: 'only'
}

/** A details change: only the keys present are sent. null clears folder/focus. */
export interface AssetPatch {
  filename?: string
  alt?: string
  copyright?: string
  tags?: string[]
  folderId?: string | null
  focus?: Focus | null
}

export const KIND_FILTERS: KindFilter[] = ['', 'image', 'document', 'video', 'audio']

/** The query string of a listing, without empty parameters. */
export function listQuery(q: ListQuery): string {
  const p = new URLSearchParams()
  if (q.folder) p.set('folder', q.folder)
  const text = q.q?.trim()
  if (text) p.set('q', text)
  if (q.kind) p.set('kind', q.kind)
  if (q.unused) p.set('unused', 'true')
  if (q.deleted) p.set('deleted', q.deleted)
  if (q.cursor) p.set('cursor', q.cursor)
  if (q.limit) p.set('limit', String(q.limit))
  const s = p.toString()
  return s ? `?${s}` : ''
}

/** 1 KB is 1024 bytes, as the server's 413 says it.
 *  TODO(grundtone): a shared file-size formatter (requested). */
export function formatBytes(n: number): string {
  if (n < 1024) return `${n} B`
  if (n < 1024 * 1024) return `${Math.round(n / 1024)} KB`
  const mb = n / (1024 * 1024)
  return `${mb < 10 ? mb.toFixed(1) : Math.round(mb)} MB`
}

/** Which filter a file falls under, the same split the server makes. */
export function kindOf(mime: string): Exclude<KindFilter, ''> {
  if (mime.startsWith('image/')) return 'image'
  if (mime.startsWith('video/')) return 'video'
  if (mime.startsWith('audio/')) return 'audio'
  return 'document'
}

export type UploadRefusal =
  | { reason: 'too_large'; maxBytes: number }
  | { reason: 'type_not_allowed'; allowed: string[] }

/**
 * The browser's early check of a file against the project's rules, so a file
 * that would be refused is never sent. The server checks again on the bytes
 * themselves; a browser that guesses no type defers to it.
 */
export function checkUpload(file: { size: number; type: string }, rules: MediaRules): UploadRefusal | null {
  if (rules.maxBytes > 0 && file.size > rules.maxBytes) return { reason: 'too_large', maxBytes: rules.maxBytes }
  if (file.type && rules.allowedTypes.length > 0 && !typeAllowed(file.type, rules.allowedTypes)) {
    return { reason: 'type_not_allowed', allowed: rules.allowedTypes }
  }
  return null
}

function typeAllowed(mime: string, allowed: string[]): boolean {
  const m = mime.toLowerCase()
  return allowed.some((a) => {
    const t = a.toLowerCase()
    return t.endsWith('/*') ? m.startsWith(t.slice(0, -1)) : m === t
  })
}

/** An image without alt text: the library marks it and asks after upload. */
export function needsAlt(a: Pick<MediaAsset, 'kind' | 'alt'>): boolean {
  return a.kind === 'image' && a.alt.trim() === ''
}

/** The CSS object-position that keeps the focus point in view when cropped.
 *  TODO(grundtone): exported with GTFocusPoint (requested), with focusFromClick. */
export function focusPosition(f: Focus | null | undefined): string {
  if (!f) return '50% 50%'
  return `${round(f.x * 100)}% ${round(f.y * 100)}%`
}

/** The focus point a click on the picture means; clamped to the picture. */
export function focusFromClick(x: number, y: number, width: number, height: number): Focus {
  const clamp = (v: number) => Math.min(1, Math.max(0, v))
  return { x: round4(clamp(width > 0 ? x / width : 0.5)), y: round4(clamp(height > 0 ? y / height : 0.5)) }
}

function round(v: number) {
  return Math.round(v * 10) / 10
}
function round4(v: number) {
  return Math.round(v * 10000) / 10000
}

/**
 * A typed tag in the shared tag shape the server stores (^[a-z0-9][a-z0-9_-]*):
 * lower case, the Danish letters as ae/oe/aa, other accents dropped, spaces
 * become "-", other characters dropped.
 * Mirrors media.TagName, so the form shows what will be saved.
 */
export function tagName(text: string): string {
  const folded = text
    .toLowerCase()
    .replace(/\u00e6/g, 'ae')
    .replace(/\u00f8/g, 'oe')
    .replace(/\u00e5/g, 'aa')
    .normalize('NFD')
    .replace(/\p{Mn}/gu, '')
    .toLowerCase()
    .replace(/[\u00f8]/g, 'o')
    .replace(/[\u00e6]/g, 'ae')
    .replace(/[\u00df]/g, 'ss')
    .replace(/[\u0111]/g, 'd')
    .replace(/[\u0142]/g, 'l')
    .replace(/[\u0153]/g, 'oe')
    .replace(/[\u0131]/g, 'i')
    .trim()
    .split(/\s+/)
    .join('-')
  let out = ''
  for (const ch of folded) {
    if (/[a-z0-9]/.test(ch)) out += ch
    else if ((ch === '-' || ch === '_') && out && !/[-_]$/.test(out)) out += ch
  }
  return out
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

/** The keys of a details form that differ from the file; nothing when unchanged. */
export function diffDetails(a: MediaAsset, form: Required<Pick<AssetPatch, 'filename' | 'alt' | 'copyright'>> & { tags: string[] }): AssetPatch {
  const p: AssetPatch = {}
  if (form.filename.trim() !== a.filename) p.filename = form.filename.trim()
  if (form.alt !== a.alt) p.alt = form.alt
  if (form.copyright !== a.copyright) p.copyright = form.copyright
  if (form.tags.join('\u0000') !== a.tags.join('\u0000')) p.tags = form.tags
  return p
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
}

export function problemOf(err: unknown): MediaProblem {
  const data = (err as { data?: Record<string, unknown> })?.data
  if (data && typeof data === 'object') {
    return {
      code: typeof data.code === 'string' ? data.code : 'error',
      message: typeof data.error === 'string' ? data.error : 'Something went wrong',
      uses: Array.isArray(data.uses) ? (data.uses as MediaUse[]) : undefined,
      count: typeof data.count === 'number' ? data.count : undefined,
      maxBytes: typeof data.maxBytes === 'number' ? data.maxBytes : undefined,
      allowed: Array.isArray(data.allowed) ? (data.allowed as string[]) : undefined,
      ...(Array.isArray(data.tags) ? { tags: data.tags as string[] } : {}),
    }
  }
  return { code: 'error', message: (err as Error)?.message || 'Something went wrong' }
}

/** Who may change the library: Viewers browse and download only. */
export function canEditMedia(role: string | undefined): boolean {
  return !!role && role !== 'viewer'
}
