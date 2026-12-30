// "Publish later" (US-R133): a date from GTDateInput and a time "HH:MM" on a
// clock in a time zone, sent as an ISO instant.

import type { Translate } from '~/utils/shell'
import { fromClock, toClock } from '~/utils/zonedTime'

export interface DateParts {
  day: string
  month: string
  year: string
}

const two = (n: number) => String(n).padStart(2, '0')

/** The instant, or null when the date or time is not a real one. */
export function toInstant(date: DateParts, time: string, zone: string): Date | null {
  const [y, mo, d] = [date.year, date.month, date.day].map(Number) as [number, number, number]
  const m = /^(\d{1,2}):(\d{2})$/.exec(time.trim())
  if (!m || !y || !mo || !d) return null
  const at = fromClock(`${String(y).padStart(4, '0')}-${two(mo)}-${two(d)}T${two(Number(m[1]))}:${m[2]}`, zone)
  return at ? new Date(at) : null
}

/** Why the chosen time cannot be used, or "" when it can. */
export function scheduleProblem(t: Translate, at: Date | null, now = new Date()): string {
  if (!at) return t('Enter a date and a time')
  if (at.getTime() <= now.getTime()) return t('Pick a time in the future')
  return ''
}

/** The parts of a date, for prefilling the dialog. */
export function partsOf(at: Date, zone: string): { date: DateParts; time: string } {
  const [day, time] = toClock(at.toISOString(), zone).split('T') as [string, string]
  const [y, mo, d] = day.split('-').map((n) => String(Number(n))) as [string, string, string]
  return { date: { day: d, month: mo, year: y }, time }
}
