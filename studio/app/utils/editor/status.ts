// The status lamp (design: the dot in the page tree and the editor header).
// The shape and colour of each state are the shell's (ShellStatusLamp); this
// maps a document and its schedule to one of them, with the word to show.
import type { LampState } from '~/utils/shell'
import type { EditorStatus } from './types'

export interface Lamp {
  state: LampState
  label: string
}

/** The lamp of a document; a pending schedule wins, a failed one says so. */
export function lampFor(status: EditorStatus, schedule?: { failedAt?: string } | string | null): Lamp {
  if (schedule && typeof schedule === 'object' && schedule.failedAt) return { state: 'failed', label: 'Schedule failed' }
  if (schedule) return { state: 'scheduled', label: 'Scheduled' }
  switch (status) {
    case 'published':
      return { state: 'published', label: 'Published' }
    case 'changed':
      return { state: 'changed', label: 'Changed' }
    default:
      return { state: 'draft', label: 'Draft' }
  }
}

/** Every lamp, for the legend under the page tree. */
export const LEGEND: Lamp[] = [
  lampFor('draft'),
  lampFor('published'),
  lampFor('changed'),
  lampFor('draft', 'x'),
  lampFor('draft', { failedAt: 'x' }),
]
