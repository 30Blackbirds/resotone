// A date with time is stored as an instant (RFC 3339, in UTC) and typed as a
// clock time. Which clock is decided here and nowhere else: the browser's.

/** The instant as a `datetime-local` input takes it; '' for none, and for a
 *  stored value that is no date. */
export function toClock(stored: string): string {
  const d = new Date(stored)
  if (!stored || Number.isNaN(d.getTime())) return ''
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`
}

/** What was typed in a `datetime-local` input as the instant to store; '' for none. */
export function fromClock(typed: string): string {
  const d = new Date(typed)
  return typed && !Number.isNaN(d.getTime()) ? d.toISOString() : ''
}
