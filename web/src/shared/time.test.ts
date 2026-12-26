import { describe, expect, it } from 'vitest'
import { addDays, clock, dayLabel, dayOf, minutesText, startOf, thinned } from './time'

const V = 'Europe/Vilnius'

describe('days in a time zone', () => {
  it('start at midnight there', () => {
    expect(startOf('2026-12-26', V).toISOString()).toBe('2026-12-25T22:00:00.000Z')
    expect(startOf('2026-07-01', V).toISOString()).toBe('2026-06-30T21:00:00.000Z')
    expect(startOf('2026-07-01', 'America/New_York', '18:30').toISOString()).toBe('2026-07-01T22:30:00.000Z')
  })
  it('have 23 and 25 hours when the clocks change', () => {
    const hours = (d: string) => (startOf(addDays(d, 1), V).getTime() - startOf(d, V).getTime()) / 3_600_000
    expect([hours('2026-03-29'), hours('2026-10-25'), hours('2026-10-26')]).toEqual([23, 25, 24])
  })
  it('are named by the calendar of the zone', () => {
    expect(dayOf('2026-12-31T22:30:00Z', V)).toBe('2027-01-01')
    expect(dayOf('2026-12-31T22:30:00Z', 'UTC')).toBe('2026-12-31')
    expect(clock('2026-12-31T22:30:00Z', V)).toBe('00:30')
    expect(addDays('2026-12-31', 1)).toBe('2027-01-01')
  })
  it('have names near today', () => {
    const now = '2026-12-26T12:00:00Z'
    expect(['2026-12-25', '2026-12-26', '2026-12-27', '2026-12-28'].map((d) => dayLabel(d, V, now))).toEqual(['Yesterday', 'Today', 'Tomorrow', 'Mon 28 Dec'])
  })
})

it('thins a list out evenly', () => {
  expect(thinned([1, 2, 3, 4, 5, 6, 7], 10)).toEqual([1, 2, 3, 4, 5, 6, 7])
  expect(thinned([1, 2, 3, 4, 5, 6, 7], 3)).toEqual([1, 4, 7])
  expect(thinned([], 0)).toEqual([])
})

it('writes lengths', () => expect([5, 60, 95].map(minutesText)).toEqual(['5 min', '1 h', '1 h 35 min']))
