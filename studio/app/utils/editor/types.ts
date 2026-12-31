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

/** Where a page is in its review. */
export type ReviewState = 'in_review' | 'sent_back' | 'approved'

/** A page's review. A name is missing for someone who is no longer a member. */
export interface Review {
  state: ReviewState
  sentBy: string
  sentByName?: string
  sentAt: string
  message?: string
  /** The one person who was asked; none when everyone who can approve was. */
  asked?: string
  askedName?: string
  answeredBy?: string
  answeredByName?: string
  answeredAt?: string
  /** The comment it was sent back with, and its text. */
  commentId?: string
  reason?: string
  /** Changed since it was approved: the approval no longer counts. */
  changed?: boolean
}

/** A document as the editor sees it: its draft, with what is live beside it. */
export interface EditorDocument {
  id: string
  type: string
  title: string
  /** The whole address: the folder's and one more part. */
  slug: string
  /** The folder it is in; none at the top level. */
  folderId?: string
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
  /** Counts the changes of the content: what an answer to a review is about. */
  revision?: number
  changedBy?: string
  changedByName?: string
  changedAt?: string
  review?: Review
  /** The project asks for an approval this page does not have. */
  approvalMissing?: boolean
}

export interface DraftInput {
  title?: string
  /** Next to folderId, only the last part of the address. */
  slug?: string
  /** Moves the page; null is the top level. */
  folderId?: string | null
  body?: Record<string, unknown>
  baseVersion?: number
}

/** A folder of pages. */
export interface PageFolder {
  id: string
  parentId: string | null
  name: string
  /** Its address, which every address in it starts with. */
  path: string
  /** What it holds itself, without the folders below it and the Bin. */
  pages: number
  published: number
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
  /** The whole address; none for a version from before it was kept. */
  slug?: string
  createdAt: string
}

/** One version with its content. */
export interface DocumentVersion extends HistoryEntry {
  body: Record<string, unknown>
}

export interface TreeItem {
  id: string
  type: string
  title: string
  slug: string
  folderId?: string
  status: EditorStatus
  updatedAt: string
  scheduledAt?: string
  /** The planned publish could not run. */
  scheduleFailed?: boolean
  /** How many rules the draft breaks: it cannot be published until they are met. */
  problems?: number
  review?: ReviewState
  /** When it was sent for review. */
  sentAt?: string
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
  /** The names of those it mentions who are members now, by id. */
  mentionNames: Record<string, string>
  resolvedAt?: string
  resolvedBy?: string
  createdAt: string
  editedAt?: string
  /** Set on a deleted comment that has replies; it has no text and no author. */
  deletedAt?: string
}

/** What the person may do to a comment; the API checks the same. */
export interface CommentRights {
  edit: (c: Comment) => boolean
  delete: (c: Comment) => boolean
  resolve: (c: Comment) => boolean
}

/** A comment away from its page, in Activity. */
export interface Mention extends Comment {
  document: { id: string; type: string; title: string }
}

/** Pages that wait: how many, and the one that has waited longest. */
export interface WaitingPages {
  count: number
  first?: { document: Mention['document']; sentAt: string }
}

/** A build hook whose call failed, and what the person may do about it. */
export interface FailedBuild {
  id: string
  name: string
  at: string
  /** For Developers and Admins; 0 is no answer. */
  status?: number
  action: 'retry' | 'run'
}

/** Pages that are not live as they are: how many, and which when it is one. */
export interface WaitingEdits {
  count: number
  document?: Mention['document']
  /** When the first of the planned ones is published. */
  next?: string
}

/** What waits for the signed-in person: comments, pages they can approve, their
 *  own pages that were sent back, and what their role can act on. */
export interface Waiting {
  comments: { count: number; first?: Mention }
  reviews: WaitingPages
  sentBack: WaitingPages
  builds: FailedBuild[]
  changed: WaitingEdits
  scheduled: WaitingEdits
}

export interface Member {
  id: string
  name: string
}

