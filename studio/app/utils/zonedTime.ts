// A date with a time is stored as an instant (RFC 3339, in UTC) and shown and
// typed as a clock time. How a clock in a time zone reads an instant, and the
// reverse, is worked out here and nowhere else. Which time zone it is, is for
// useTimeZone to say. A zone is an IANA name such as Europe/Copenhagen.

/** The person's own time zone, as the browser has it. */
export const ownZone = (): string => new Intl.DateTimeFormat().resolvedOptions().timeZone

/** Whether this browser knows the time zone. An older one can lack a name the
 *  server has. */
export function knowsZone(zone: string): boolean {
  try {
    return !!new Intl.DateTimeFormat('en', { timeZone: zone })
  } catch {
    return false
  }
}

/** A place in a time zone's name, without the part of the world it is in. */
export const cityOf = (zone: string): string => zone.slice(zone.lastIndexOf('/') + 1).replaceAll('_', ' ')

const readers = new Map<string, Intl.DateTimeFormat>()
function reader(zone: string): Intl.DateTimeFormat {
  let r = readers.get(zone)
  if (!r) {
    r = new Intl.DateTimeFormat('en-US', {
      timeZone: zone, hourCycle: 'h23', year: 'numeric', month: 'numeric', day: 'numeric', hour: 'numeric', minute: 'numeric', second: 'numeric',
    })
    readers.set(zone, r)
  }
  return r
}

/** What a clock in the zone shows at an instant, as if that were UTC. */
function clockAt(ms: number, zone: string): number {
  const p = Object.fromEntries(reader(zone).formatToParts(ms).map((x) => [x.type, Number(x.value)]))
  return utc(p.year!, p.month!, p.day!, p.hour!, p.minute!, p.second!)
}
/** Date.UTC without its rule that the years 0 to 99 are in the 1900s. */
function utc(y: number, mo: number, d: number, h: number, mi: number, s = 0): number {
  const at = new Date(0)
  at.setUTCFullYear(y, mo - 1, d)
  return at.setUTCHours(h, mi, s)
}
/** How far ahead of UTC the zone is at an instant, in milliseconds. */
const offsetAt = (ms: number, zone: string) => clockAt(ms, zone) - Math.floor(ms / 1000) * 1000

const DAY = 86_400_000

/** The instant as a `datetime-local` input takes it; '' for none, and for a
 *  stored value that is no date. */
export function toClock(stored: string, zone: string): string {
  const ms = stored ? Date.parse(stored) : Number.NaN
  return Number.isNaN(ms) ? '' : new Date(clockAt(ms, zone)).toISOString().slice(0, 16)
}

/** What was typed in a `datetime-local` input as the instant to store; '' for
 *  none, and for a day or an hour no clock shows. When clocks go back an hour
 *  comes twice, and the first is meant. When they go forward an hour is left
 *  out: a time in it is as long after the change as it was typed after it. */
export function fromClock(typed: string, zone: string): string {
  const m = /^(\d{4,6})-(\d{2})-(\d{2})T(\d{2}):(\d{2})/.exec(typed)
  if (!m) return ''
  const [y, mo, d, h, mi] = m.slice(1).map(Number) as [number, number, number, number, number]
  const clock = utc(y, mo, d, h, mi)
  // The 31st of a month with 30 days would be the 1st of the next.
  if (Number.isNaN(clock) || new Date(clock).getUTCDate() !== d || mo > 12 || h > 23 || mi > 59) return ''
  const [before, after] = [clock - DAY, clock + DAY].map((ms) => offsetAt(ms, zone)) as [number, number]
  const at = [clock - before, clock - after].sort((a, b) => a - b).find((ms) => clockAt(ms, zone) === clock)
  return new Date(at ?? clock - before).toISOString()
}

/** The first and last time an input in `zone` takes, for a range of days in
 *  `rangeZone`, which is where the server counts them. */
export function clockRange(range: { earliest?: string; latest?: string }, rangeZone: string, zone: string): { min?: string; max?: string } {
  const at = (day: string | undefined, time: string) => (day && toClock(fromClock(`${day}T${time}`, rangeZone), zone)) || undefined
  return { min: at(range.earliest, '00:00'), max: at(range.latest, '23:59') }
}

/** What people search time zones by. */
export interface ZoneChoice {
  zone: string
  city: string
}

/** Every time zone this browser knows, by city. */
export const allZones = (): ZoneChoice[] =>
  [...new Set([...Intl.supportedValuesOf('timeZone'), 'UTC'])].map((zone) => ({ zone, city: cityOf(zone) })).sort((a, b) => a.city.localeCompare(b.city, 'en'))

/** Those with the text in them: cities that begin with it, then cities that
 *  have it, then the rest of the name. Accents do not matter. */
export function findZones(zones: ZoneChoice[], text: string): ZoneChoice[] {
  const q = text.trim().normalize('NFD').replaceAll(/\p{M}/gu, '').toLowerCase()
  if (!q) return zones
  const rank = ({ zone, city }: ZoneChoice) => {
    const at = city.toLowerCase().indexOf(q)
    if (at >= 0) return at ? 1 : 0
    return zone.toLowerCase().includes(q.replaceAll(' ', '_')) ? 2 : 3
  }
  return zones.map((z) => ({ z, r: rank(z) })).filter((x) => x.r < 3).sort((a, b) => a.r - b.r).map((x) => x.z)
}
