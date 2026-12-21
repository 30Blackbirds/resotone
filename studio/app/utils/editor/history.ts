// History list words (US-R135).
import type { HistoryAction, HistoryEntry } from './types'

const WORDS: Record<HistoryAction, string> = {
  created: 'Created',
  saved: 'Saved',
  published: 'Published',
  unpublished: 'Unpublished',
  discarded: 'Changes discarded',
  restored: 'Restored',
  scheduled_publish: 'Published on schedule',
}

export function actionLabel(a: HistoryAction | string): string {
  return WORDS[a as HistoryAction] ?? a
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
