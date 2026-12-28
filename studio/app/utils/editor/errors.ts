// What the editor says when a call fails, from the API's codes
// (internal/httpapi/editor.go writeEditorErr). The person's changes are never
// dropped by any of these: the caller keeps them on screen.

import { errorText } from '~/utils/errorText'
import type { Translate } from '~/utils/shell'

export interface ApiError {
  status: number
  code: string
  data: Record<string, unknown>
}

/** Reads a $fetch error into its status, code and data. */
export function apiError(e: unknown): ApiError {
  const err = e as { statusCode?: number; status?: number; data?: unknown }
  const data = (err?.data && typeof err.data === 'object' ? err.data : {}) as Record<string, unknown>
  return {
    status: err?.statusCode ?? err?.status ?? 0,
    code: typeof data.code === 'string' ? data.code : '',
    data,
  }
}

/** Whether a save was refused for the slug: another document has it, it is no
 *  slug, or it is too long with its folder. */
export const isSlugRefusal = (e: ApiError): boolean => ['slug_taken', 'invalid_slug', 'address_too_long'].includes(e.code)

/** One line for the person, by what they were doing. */
export function describe(t: Translate, action: 'save' | 'publish' | 'schedule' | 'comment' | 'other', e: ApiError): string {
  if (e.status === 0) {
    return action === 'save' ? t('Could not save, your changes are kept') : t('No connection, try again')
  }
  switch (e.code) {
    case 'version_conflict':
      return t('Someone else saved this page while you edited it')
    case 'model_changed':
      return t('The fields here were just changed, so this is not saved. Copy what you wrote, load the page again and add it.')
    case 'title_field':
      return t('The title comes from the field {field}. Change it there.', { field: String(e.data.field ?? '') })
    case 'rule_broken':
      return t('Fix this before publishing')
    case 'slug_taken':
    case 'invalid_slug':
    case 'address_too_long':
    case 'no_folder':
    case 'folder_not_found':
    case 'past_time':
    case 'nothing_to_discard':
    case 'unknown_member':
    case 'approval_required':
    case 'nothing_to_review':
    case 'not_in_review':
    case 'changed_since_read':
    case 'own_change':
    case 'not_a_reviewer':
      return errorText(t, e)
  }
  if (e.status === 403) return t('You do not have permission to do this')
  switch (action) {
    case 'save':
      return t('Could not save, your changes are kept')
    case 'publish':
      return t('Could not publish, try again')
    case 'comment':
      return t('Could not send the comment, try again')
    default:
      return errorText(t, e)
  }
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
