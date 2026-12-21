// "Publish later" (US-R133): a date from GTDateInput and a time "HH:MM" in the
// person's own time zone, sent as an ISO instant.

export interface DateParts {
  day: string
  month: string
  year: string
}

/** The instant, or null when the date or time is not a real one. */
export function toInstant(date: DateParts, time: string): Date | null {
  const y = Number(date.year)
  const mo = Number(date.month)
  const d = Number(date.day)
  const m = /^(\d{1,2}):(\d{2})$/.exec(time.trim())
  if (!m || !y || !mo || !d) return null
  const h = Number(m[1])
  const min = Number(m[2])
  if (h > 23 || min > 59) return null
  const at = new Date(y, mo - 1, d, h, min)
  if (at.getFullYear() !== y || at.getMonth() !== mo - 1 || at.getDate() !== d) return null
  return at
}

/** Why the chosen time cannot be used, or "" when it can. */
export function scheduleProblem(at: Date | null, now = new Date()): string {
  if (!at) return 'Enter a date and a time'
  if (at.getTime() <= now.getTime()) return 'Pick a time in the future'
  return ''
}

/** The parts of a date, for prefilling the dialog. */
export function partsOf(at: Date): { date: DateParts; time: string } {
  const p = (n: number) => String(n).padStart(2, '0')
  return {
    date: { day: String(at.getDate()), month: String(at.getMonth() + 1), year: String(at.getFullYear()) },
    time: `${p(at.getHours())}:${p(at.getMinutes())}`,
  }
}

/** "Publishes 24 Dec 2026, 09:00" in the person's locale. */
export function scheduleLabel(iso: string, locale = 'en-GB'): string {
  return new Date(iso).toLocaleString(locale, { dateStyle: 'medium', timeStyle: 'short' })
}
