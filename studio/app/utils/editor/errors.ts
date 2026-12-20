// What the editor says when a call fails, from the API's codes
// (internal/httpapi/editor.go writeEditorErr). The person's changes are never
// dropped by any of these: the caller keeps them on screen.
import type { MissingField } from './types'

export interface ApiError {
  status: number
  code: string
  message: string
  data: Record<string, unknown>
}

/** Reads a $fetch error into status, code and the server's words. */
export function apiError(e: unknown): ApiError {
  const err = e as { statusCode?: number; status?: number; data?: unknown; message?: string }
  const data = (err?.data && typeof err.data === 'object' ? err.data : {}) as Record<string, unknown>
  return {
    status: err?.statusCode ?? err?.status ?? 0,
    code: typeof data.code === 'string' ? data.code : '',
    message: typeof data.error === 'string' ? data.error : err?.message || 'unknown error',
    data,
  }
}

/** One line for the person, by what they were doing. */
export function describe(action: 'save' | 'publish' | 'schedule' | 'comment' | 'other', e: ApiError): string {
  if (e.status === 0) {
    return action === 'save' ? 'Could not save, your changes are kept' : 'No connection, try again'
  }
  switch (e.code) {
    case 'version_conflict':
      return 'Someone else saved this page while you edited it'
    case 'slug_taken':
    case 'required_field_empty':
    case 'past_time':
    case 'nothing_to_discard':
    case 'unknown_member':
      return e.message
  }
  if (e.status === 403) return 'You do not have permission to do this'
  switch (action) {
    case 'save':
      return 'Could not save, your changes are kept'
    case 'publish':
      return 'Could not publish, try again'
    case 'comment':
      return 'Could not send the comment, try again'
    default:
      return e.message
  }
}

/** The fields a refused publish names. */
export function missingFields(e: ApiError): MissingField[] {
  return Array.isArray(e.data.fields) ? (e.data.fields as MissingField[]) : []
}

/** Who saved the newer version, from a version_conflict. */
export function conflictOf(e: ApiError): { version: number; editor: string; updatedAt: string } | null {
  if (e.code !== 'version_conflict') return null
  return {
    version: Number(e.data.version ?? 0),
    editor: String(e.data.editor ?? ''),
    updatedAt: String(e.data.updatedAt ?? ''),
  }
}
