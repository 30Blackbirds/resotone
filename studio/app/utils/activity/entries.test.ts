// The days and the times of Activity (US-R340 AC-3), in a zone.
import { expect, it } from 'vitest'
import { activity } from '~/test/activity'
import { t } from '~/test/nuxt'
import { daysOf, nearTime, timeOf } from './entries'

const NOW = new Date('2026-12-24T12:00:00Z') // a Thursday
const ZONE = 'Europe/Copenhagen'
const days = (ats: string[], zone = ZONE, locale = 'en') =>
  daysOf(t, locale, ats.map((at) => activity(undefined, { at })), zone, NOW).map((d) => [d.label, d.entries.length])

it('puts the rows under their days, which begin at midnight in the zone', () => {
  const ats = ['2026-12-24T10:00:00Z', '2026-12-23T23:30:00Z', '2026-12-23T22:30:00Z', '2026-12-21T09:00:00Z', '2026-12-18T09:00:00Z', '2026-12-17T09:00:00Z']
  expect(days(ats)).toEqual([['Today', 2], ['Yesterday', 1], [expect.stringMatching(/^Monday,? 21 December$/), 1], [expect.stringMatching(/^Friday,? 18 December$/), 1], [expect.stringMatching(/^Thursday,? 17 December$/), 1]])
  expect(days(ats, 'UTC').slice(0, 2)).toEqual([['Today', 1], ['Yesterday', 2]])
  expect(days(['2026-12-21T09:00:00Z', '2026-12-01T09:00:00Z'], ZONE, 'da')).toEqual([['Mandag 21. december', 1], ['Tirsdag 1. december', 1]])
  // The year is said when it is another.
  expect(days(['2025-12-01T09:00:00Z'], ZONE, 'da')).toEqual([['Mandag den 1. december 2025', 1]])
  expect(days([])).toEqual([])
})

it('writes the time in the zone, as the language does', () => {
  expect(timeOf('en', '2026-12-24T13:12:00Z', ZONE)).toBe('14:12')
  expect(timeOf('da', '2026-12-24T13:12:00Z', ZONE)).toBe('14.12')
})

it('says the day of a time when it is another than today', () => {
  const near = (at: string) => nearTime(t, 'en', at, ZONE, NOW)
  expect(near('2026-12-24T13:12:00Z')).toBe('14:12')
  expect(near('2026-12-24T23:12:00Z')).toBe('tomorrow 00:12')
  expect(near('2026-12-23T13:12:00Z')).toBe('yesterday 14:12')
  expect(near('2026-12-29T08:00:00Z')).toBe('29 Dec 2026 09:00')
})
