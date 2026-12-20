// The status lamp (design: the dot in the page tree and the editor header).
// Draft = grey, Published = green, Changed = coral, Scheduled = blue.
import type { EditorStatus } from './types'

export type LampVariant = 'neutral' | 'success' | 'warning' | 'info' | 'error'

export interface Lamp {
  variant: LampVariant
  label: string
}

/** The lamp of a document; a pending schedule wins, a failed one says so. */
export function lampFor(status: EditorStatus, schedule?: { failedAt?: string } | string | null): Lamp {
  if (schedule && typeof schedule === 'object' && schedule.failedAt) return { variant: 'error', label: 'Schedule failed' }
  if (schedule) return { variant: 'info', label: 'Scheduled' }
  switch (status) {
    case 'published':
      return { variant: 'success', label: 'Published' }
    case 'changed':
      return { variant: 'warning', label: 'Changed' }
    default:
      return { variant: 'neutral', label: 'Draft' }
  }
}

/** Every lamp, for the legend under the page tree. */
export const LEGEND: Lamp[] = [
  lampFor('draft'),
  lampFor('published'),
  lampFor('changed'),
  lampFor('draft', 'x'),
]
