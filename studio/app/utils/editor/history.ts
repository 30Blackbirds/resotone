// History list words (US-R137).
import type { Translate } from '~/utils/shell'
import type { HistoryAction, HistoryEntry } from './types'

const words = (t: Translate): Record<HistoryAction, string> => ({
  created: t('Created'),
  saved: t('Edited'),
  published: t('Published'),
  unpublished: t('Unpublished'),
  discarded: t('Changes discarded'),
  restored: t('Restored'),
  scheduled_publish: t('Published on schedule'),
})

export function actionLabel(t: Translate, a: HistoryAction | string): string {
  return words(t)[a as HistoryAction] ?? a
}

/** Whether a version can be restored: every saved state can, the newest
 *  (what is on screen) cannot. */
export function canRestore(entry: HistoryEntry, newest: number): boolean {
  return entry.version !== newest
}

/** The cursor for the next page, or null at the end. */
export function nextBefore(page: HistoryEntry[], limit: number): number | null {
  return page.length < limit ? null : page.at(-1)!.version
}
