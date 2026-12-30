// The JSON view (US-R138): copy and download the delivery shape.
import { downloadBlob } from '@grundtone/utils'

/** What the document is comes first, then its content as the API gives it. */
export function ordered({ id, type, slug, locale, status, updatedAt, ...rest }: Record<string, unknown>): Record<string, unknown> {
  return { id, type, slug, locale, status, updatedAt, ...rest }
}

export function pretty(v: unknown): string {
  return JSON.stringify(v, null, 2)
}

/** "home.da.draft.json": the slug, the language and the state. */
export function fileName(slug: string, locale: string, state: 'draft' | 'published'): string {
  const safe = slug.replace(/[^a-z0-9-]/gi, '-') || 'document'
  return `${safe}.${locale}.${state}.json`
}

/** Starts a download of the JSON in the browser. */
export function download(name: string, value: unknown): void {
  downloadBlob(new Blob([pretty(value)], { type: 'application/json' }), name)
}
