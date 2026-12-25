// What the API keys screen says about a key, shared by its two lists.
import { errorCode, errorStatus } from '~/utils/shell'

type Translate = (key: string, params?: Record<string, string | number>) => string

export type DeliveryAccess = 'published' | 'preview'

export const accessLabel = (t: Translate, access?: string): string =>
  access === 'preview' ? t('Drafts and published') : t('Published')

export const keyDate = (iso?: string): string => (iso ? new Date(iso).toLocaleDateString() : '')

/** Why the API refused to make or revoke a key, as a sentence for a person. */
export function keyRefusal(t: Translate, e: unknown): string {
  if (errorCode(e) === 'name_taken') return t('A key with this name already exists')
  switch (errorStatus(e)) {
    case 403:
      return t('Only developers and administrators can manage keys.')
    case 404:
      return t('It is no longer there. Reload and try again.')
    case 409:
      return t('The project has as many keys as it can hold. Revoke one first.')
  }
  const said = (e as { data?: { error?: string } } | null)?.data?.error
  return t('Error: {message}', { message: said || (e as Error).message })
}
