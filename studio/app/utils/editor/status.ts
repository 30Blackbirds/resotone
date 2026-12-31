// The status lamp (design: the dot in the page tree and the editor header).
// The shape and colour of each state are the shell's (ShellStatusLamp); this
// maps a document and its schedule to one of them, with the word to show.
import type { LampState, Translate } from '~/utils/shell'
import type { EditorStatus } from './types'

export interface Lamp {
  state: LampState
  label: string
}

/** What a lamp needs of a schedule: a time to come, or that it failed. */
export type LampSchedule = { failedAt?: string } | string | null

/** The schedule of a row in a list, where a failed one has a flag and no time. */
export const rowSchedule = (row: { scheduledAt?: string; scheduleFailed?: boolean }): LampSchedule | undefined =>
  row.scheduleFailed ? { failedAt: row.scheduledAt } : row.scheduledAt

/** The lamp of a document; a pending schedule wins, a failed one says so. */
export function lampFor(t: Translate, status: EditorStatus, schedule?: LampSchedule): Lamp {
  if (schedule && typeof schedule === 'object' && schedule.failedAt) return { state: 'failed', label: t('Schedule failed') }
  if (schedule) return { state: 'scheduled', label: t('Scheduled') }
  switch (status) {
    case 'published':
      return { state: 'published', label: t('Published') }
    case 'changed':
      return { state: 'changed', label: t('Changed') }
    default:
      return { state: 'draft', label: t('Draft') }
  }
}

/** Every lamp, for the legend under the page tree. */
export const legend = (t: Translate): Lamp[] => [
  lampFor(t, 'published'),
  lampFor(t, 'draft'),
  { ...lampFor(t, 'changed'), label: t('Changed since published') },
  lampFor(t, 'draft', 'x'),
  lampFor(t, 'draft', { failedAt: 'x' }),
]
