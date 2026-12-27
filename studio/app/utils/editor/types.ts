// The editor API's shapes (internal/httpapi/editor.go, comments.go). Kept apart
// from useResonans so the pure helpers can be tested without Nuxt.

export type EditorStatus = 'draft' | 'published' | 'changed'

export interface Schedule {
  publishAt: string
  editor?: string
  createdAt?: string
  lastError?: string
  failedAt?: string
}

/** A document as the editor sees it: its draft, with what is live beside it. */
export interface EditorDocument {
  id: string
  type: string
  title: string
  slug: string
  body: Record<string, unknown>
  status: EditorStatus
  version: number
  publishedAt?: string
  createdAt: string
  updatedAt: string
  /** The slug visitors use, when a renamed slug is not live yet. */
  liveSlug?: string
  schedule?: Schedule
  /** The names of its tags. They are live at once, not part of the draft. */
  tags: string[]
}

export interface DraftInput {
  title?: string
  slug?: string
  body?: Record<string, unknown>
  baseVersion?: number
}

export type HistoryAction =
  | 'created'
  | 'saved'
  | 'published'
  | 'unpublished'
  | 'discarded'
  | 'restored'
  | 'scheduled_publish'

export interface HistoryEntry {
  version: number
  action: HistoryAction
  editor?: string
  title: string
  slug?: string
  createdAt: string
}

export interface TreeItem {
  id: string
  type: string
  title: string
  slug: string
  status: EditorStatus
  updatedAt: string
  scheduledAt?: string
  /** How many rules the draft breaks: it cannot be published until they are met. */
  problems?: number
}

export interface Comment {
  id: string
  documentId: string
  parentId?: string
  componentKey: string
  text: string
  author: string
  authorName: string
  mentions: string[]
  resolvedAt?: string
  resolvedBy?: string
  createdAt: string
}

export interface Member {
  id: string
  name: string
}

