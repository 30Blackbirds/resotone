// A project's tags (US-R259, US-R260, US-R264): one set per project, named by
// administrators, put on documents by editors. Renaming a tag renames it on
// every document; deleting it takes it off them. The Tags overlay says how
// many documents that touches before it asks.
import type { Request } from './useLists'

export interface Tag {
  id: string
  name: string
  label: string
  /** Live documents that carry the tag (the bin is not counted). */
  documents: number
  /** Live files that carry the tag (the bin is not counted). */
  files: number
  createdAt: string
  updatedAt: string
}

const TAG_NAME = /^[a-z0-9][a-z0-9_-]{0,62}$/

/** Whether s can be a tag's technical name. The API checks the same shape. */
export function validTagName(s: string): boolean {
  return TAG_NAME.test(s)
}

/** Tags whose name or label contains `q`, case ignored; all when q is blank. */
export function filterTags(tags: Tag[], q: string): Tag[] {
  const needle = q.trim().toLowerCase()
  if (!needle) return tags
  return tags.filter((t) => t.name.includes(needle) || t.label.toLowerCase().includes(needle))
}

const enc = encodeURIComponent

/** The tag calls on one request function. */
export function tagsClient(request: Request) {
  const json = { 'Content-Type': 'application/json' }
  return {
    tags: () => request<{ tags: Tag[] }>('/api/v1/tags').then((r) => r.tags),
    create: (name: string, label: string) =>
      request<Tag>('/api/v1/tags', { method: 'POST', body: { name, label }, headers: json }),
    rename: (tag: string, change: { name?: string; label?: string }) =>
      request<Tag>(`/api/v1/tags/${enc(tag)}`, { method: 'PATCH', body: change, headers: json }),
    /** Deletes the tag and answers how many documents it was taken off. */
    remove: (tag: string) =>
      request<{ removedFrom: number }>(`/api/v1/tags/${enc(tag)}`, { method: 'DELETE' }).then((r) => r.removedFrom),
  }
}

export type TagsClient = ReturnType<typeof tagsClient>

export function useTags(): TagsClient {
  return tagsClient(useResonans().request as Request)
}
