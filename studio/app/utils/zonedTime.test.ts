// The clock dates with a time are shown and typed on (US-R227), in a time zone
// that need not be the one of the machine this runs on.
import { describe, expect, it } from 'vitest'
import { allZones, cityOf, clockRange, findZones, fromClock, knowsZone, toClock } from './zonedTime'

const CPH = 'Europe/Copenhagen'

describe('a stored time on a clock, and back', () => {
  it.each([
    ['winter', '2027-01-15T18:30:00.000Z', CPH, '2027-01-15T19:30'],
    ['summer', '2027-07-15T17:30:00.000Z', CPH, '2027-07-15T19:30'],
    ['another zone', '2027-01-15T18:30:00.000Z', 'Europe/Lisbon', '2027-01-15T18:30'],
    ['the day before', '2027-01-15T03:00:00.000Z', 'America/New_York', '2027-01-14T22:00'],
    ['the day after', '2026-12-31T23:00:00.000Z', 'Pacific/Kiritimati', '2027-01-01T13:00'],
    ['midnight', '2027-01-14T23:00:00.000Z', CPH, '2027-01-15T00:00'],
    ['half an hour off', '2027-01-15T18:30:00.000Z', 'Asia/Kolkata', '2027-01-16T00:00'],
    ['UTC', '2027-01-15T18:30:00.000Z', 'UTC', '2027-01-15T18:30'],
    ['far from now', '2150-08-01T10:00:00.000Z', CPH, '2150-08-01T12:00'],
    ['before there was summer time', '1955-08-01T11:00:00.000Z', CPH, '1955-08-01T12:00'],
    ['the year 50', '0050-06-01T12:00:00.000Z', 'UTC', '0050-06-01T12:00'],
  ])('%s', (_, stored, zone, clock) => {
    expect(toClock(stored, zone)).toBe(clock)
    expect(fromClock(clock, zone)).toBe(stored)
  })

  it('comes back as it was in every zone, all year', () => {
    for (const { zone } of allZones()) {
      for (const stored of ['2027-02-10T10:20:00.000Z', '2027-08-10T22:40:00.000Z']) expect(fromClock(toClock(stored, zone), zone), zone).toBe(stored)
    }
  })

  it('an hour that does not exist is as long after the change as it was typed after it', () => {
    // 28 March 2027: 02:00 becomes 03:00.
    expect(fromClock('2027-03-28T02:30', CPH)).toBe('2027-03-28T01:30:00.000Z')
    expect(toClock('2027-03-28T01:30:00Z', CPH)).toBe('2027-03-28T03:30')
    expect(fromClock('2027-03-28T01:59', CPH)).toBe('2027-03-28T00:59:00.000Z')
    expect(fromClock('2027-03-28T03:00', CPH)).toBe('2027-03-28T01:00:00.000Z')
  })

  it('an hour that comes twice is the first of the two', () => {
    // 31 October 2027: 03:00 becomes 02:00.
    expect(fromClock('2027-10-31T02:30', CPH)).toBe('2027-10-31T00:30:00.000Z')
    expect(toClock('2027-10-31T00:30:00Z', CPH)).toBe('2027-10-31T02:30')
    expect(toClock('2027-10-31T01:30:00Z', CPH)).toBe('2027-10-31T02:30')
    expect(fromClock('2027-10-31T03:00', CPH)).toBe('2027-10-31T02:00:00.000Z')
  })

  it('is nothing for what is no date or no time', () => {
    for (const stored of ['', 'soon']) expect(toClock(stored, CPH)).toBe('')
    for (const typed of ['', 'soon', '2027-02-31T10:00', '2027-13-01T10:00', '2027-01-01T25:00', '2027-01-01T10:60']) expect(fromClock(typed, CPH), typed).toBe('')
  })
})

describe('the limits of a field (US-R227)', () => {
  const range = { earliest: '2027-06-01', latest: '2027-06-30' }
  it('are whole days on the clock of the project', () => {
    expect(clockRange(range, CPH, CPH)).toEqual({ min: '2027-06-01T00:00', max: '2027-06-30T23:59' })
  })
  it('are days in UTC, shown on the reader’s clock, for a project with none', () => {
    expect(clockRange(range, 'UTC', 'Europe/Lisbon')).toEqual({ min: '2027-06-01T01:00', max: '2027-07-01T00:59' })
  })
  it('are only those the field has', () => {
    expect(clockRange({ earliest: '2027-06-01' }, CPH, CPH)).toEqual({ min: '2027-06-01T00:00', max: undefined })
  })
})

describe('finding a time zone', () => {
  const zones = ['America/New_York', 'Europe/Lisbon', 'Europe/Copenhagen', 'America/Port_of_Spain', 'America/Sao_Paulo'].map((zone) => ({ zone, city: cityOf(zone) }))
  const found = (text: string) => findZones(zones, text).map((z) => z.city)
  it.each([
    ['lis', ['Lisbon']],
    ['po', ['Port of Spain']],
    ['new york', ['New York']],
    ['america/new_y', ['New York']],
    ['europe', ['Lisbon', 'Copenhagen']],
    ['São', ['Sao Paulo']],
    // A city that begins with it is before one that has it.
    ['s', ['Sao Paulo', 'Lisbon', 'Port of Spain']],
    ['atlantis', []],
  ])('%s', (text, want) => expect(found(text)).toEqual(want))
  it('all of them for no text', () => expect(found(' ')).toHaveLength(5))
  it('knows UTC, and not a name nobody has', () => {
    expect(allZones().map((z) => z.zone)).toEqual(expect.arrayContaining(['UTC', CPH, 'Europe/Lisbon']))
    expect([knowsZone(CPH), knowsZone('Mars/Olympus')]).toEqual([true, false])
  })
})
