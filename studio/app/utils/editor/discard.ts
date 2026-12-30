// Discard changes, for a page and for a global alike (US-R135, US-R156): when
// there is something to go back to, and what becomes of what is discarded.
import type { EditorDocument } from '~/utils/editor/types'
import type { Translate } from '~/utils/shell'

type Saved = Pick<EditorDocument, 'status' | 'publishedAt'>

/** Why there is no published version to go back to; empty when there is. */
export function nothingToDiscard(t: Translate, doc: Saved, dirty: boolean): string {
  if (doc.status === 'draft') return doc.publishedAt ? t('Not published') : t('Never published')
  return dirty || doc.status === 'changed' ? '' : t('No changes')
}

/** What becomes of the changes: only a saved one is in History. */
export function fateOfChanges(t: Translate, doc: Saved, dirty: boolean): string {
  if (!dirty) return t('The changes stay in History.')
  return doc.status === 'changed'
    ? t('The changes you saved stay in History, the others do not.')
    : t('The changes are not saved, so they are not in History.')
}
