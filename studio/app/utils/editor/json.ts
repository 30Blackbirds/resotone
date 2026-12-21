// The JSON view (US-R137): copy and download the delivery shape.
import { downloadBlob } from '@grundtone/utils'

export function pretty(v: unknown): string {
  return JSON.stringify(v, null, 2)
}

/** "home.draft.da.json": the slug, the state and the language. */
export function fileName(slug: string, state: 'draft' | 'published', locale: string): string {
  const safe = slug.replace(/[^a-z0-9-]/gi, '-') || 'document'
  return `${safe}.${state}.${locale}.json`
}

/** Starts a download of the JSON in the browser. */
export function download(name: string, value: unknown): void {
  downloadBlob(new Blob([pretty(value)], { type: 'application/json' }), name)
}
