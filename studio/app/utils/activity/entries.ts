// The rows of Activity as the API answers them, for a project and for an
// organisation (US-R340), and the days they are shown under.
import { pickLanguage } from '~/i18n/languages'
import type { EditorStatus } from '~/utils/editor/types'
import type { Translate } from '~/utils/shell'
import { toClock } from '~/utils/zonedTime'

export interface ActivityEntry {
  id: string
  at: string
  action: string
  kind: string
  /** How many changes the row stands for; `at` is the newest one's. */
  count: number
  /** `person` is null for the server, and for someone who is no longer a member. */
  actor: { type: 'person' | 'api_key' | 'schedule' | 'system'; person: { id: string; name: string } | null }
  target: {
    type: string
    id: string
    title: string
    exists: boolean
    /** The technical name of a component, a list or a tag. */
    name?: string
    /** A page's content type; what a webhook sends. */
    subtype?: string
    status?: EditorStatus
    scheduledAt?: string
    scheduleFailed?: boolean
    /** Who made an invitation, in an organisation, while they are a member. */
    inviter?: string
  }
  details: { count?: number; role?: string; comment?: string; field?: string; from?: string; to?: string; type?: string; required?: boolean; status?: number; direction?: string }
  /** The pages a failed webhook told of that still exist. */
  pages?: { id: string; title: string }[]
}

export interface ActivityPage {
  entries: ActivityEntry[]
  nextCursor: string | null
  /** The project's; UTC when it has none, and for an organisation. */
  timeZone: string
  /** 0 is for ever. */
  daysKept: number
}

/** What the rows are narrowed by; '' is all of them. */
export interface ActivityFilter {
  member: string
  kind: string
}

/** What narrows the rows, and where the next page of them begins. */
export interface ActivityQuery {
  member?: string
  kind?: string
  cursor?: string
}

export interface Day {
  date: string
  label: string
  entries: ActivityEntry[]
}

/** The date in the zone, `days` later: 2026-12-24. */
const dateIn = (at: string | Date, zone: string, days = 0) => {
  const date = toClock(new Date(at).toISOString(), zone).slice(0, 10)
  return days ? new Date(Date.parse(date) + days * 86_400_000).toISOString().slice(0, 10) : date
}
const written = (locale: string, at: string, timeZone: string, how: Intl.DateTimeFormatOptions) => {
  const { code, format } = pickLanguage(locale)
  return new Intl.DateTimeFormat(format ?? code, { timeZone, ...how }).format(new Date(at))
}

/** The time of day in the zone, as the language writes it. */
export const timeOf = (locale: string, at: string, zone: string) => written(locale, at, zone, { hour: '2-digit', minute: '2-digit' })

/** A time that is near: the hour today, and the day too when it is another. */
export function nearTime(t: Translate, locale: string, at: string, zone: string, now = new Date()): string {
  const time = timeOf(locale, at, zone)
  switch (dateIn(at, zone)) {
    case dateIn(now, zone):
      return time
    case dateIn(now, zone, 1):
      return t('tomorrow {time}', { time })
    case dateIn(now, zone, -1):
      return t('yesterday {time}', { time })
  }
  return `${written(locale, at, zone, { dateStyle: 'medium' })} ${time}`
}

/** The rows under their days in the zone: today, yesterday, and then the
 *  date, with the year when it is another. They come newest first. */
export function daysOf(t: Translate, locale: string, entries: ActivityEntry[], zone: string, now = new Date()): Day[] {
  const label = (at: string, date: string) => {
    if (date === dateIn(now, zone)) return t('Today')
    if (date === dateIn(now, zone, -1)) return t('Yesterday')
    const year = date.slice(0, 4) === dateIn(now, zone).slice(0, 4) ? undefined : 'numeric'
    const day = written(locale, at, zone, { weekday: 'long', day: 'numeric', month: 'long', year })
    return day.charAt(0).toLocaleUpperCase(locale) + day.slice(1)
  }
  const out: Day[] = []
  for (const e of entries) {
    const date = dateIn(e.at, zone)
    if (out.at(-1)?.date !== date) out.push({ date, label: label(e.at, date), entries: [] })
    out.at(-1)!.entries.push(e)
  }
  return out
}
