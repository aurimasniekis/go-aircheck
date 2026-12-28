import { useTimeZone } from '@aurimasniekis/ts-x-ui'

/**
 * Broadcast times are shown in the time zone of the installation, or of the
 * browser when none is set. Days are named YYYY-MM-DD in that zone, because a
 * day can have 23 or 25 hours.
 */
export const browserZone = Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC'

// The same zone as that of ts-x-ui, which its fields read and show times in.
export const useZone = (): string => useTimeZone() ?? browserZone

type Time = string | number | Date
const formats = new Map<string, Intl.DateTimeFormat>()
function format(zone: string, key: string, options: Intl.DateTimeFormatOptions) {
  const id = `${zone} ${key}`
  let f = formats.get(id)
  if (!f) formats.set(id, (f = new Intl.DateTimeFormat('en-GB', { ...options, timeZone: zone })))
  return f
}

/** 21:05 */
export const clock = (t: Time, zone: string) => format(zone, 'clock', { hour: '2-digit', minute: '2-digit', hourCycle: 'h23' }).format(new Date(t))
/** EET, or GMT+2 */
export const zoneName = (t: Time, zone: string) => format(zone, 'zone', { timeZoneName: 'short' }).formatToParts(new Date(t)).find((p) => p.type === 'timeZoneName')!.value
/** 26 Dec */
export const shortDay = (t: Time, zone: string) => format(zone, 'short', { day: 'numeric', month: 'short' }).format(new Date(t))
/** Sat 26 Dec */
export const dayName = (t: Time, zone: string) => format(zone, 'day', { weekday: 'short', day: 'numeric', month: 'short' }).format(new Date(t)).replace(',', '')
/** 26 Dec 2026 */
export const fullDay = (t: Time, zone: string) => format(zone, 'full', { day: 'numeric', month: 'short', year: 'numeric' }).format(new Date(t))
/** Sat 26 Dec, 21:05 */
export const dayClock = (t: Time, zone: string) => `${dayName(t, zone)}, ${clock(t, zone)}`
/** 2026-12-26 */
export function dayOf(t: Time, zone: string) {
  const p = Object.fromEntries(format(zone, 'key', { year: 'numeric', month: '2-digit', day: '2-digit' }).formatToParts(new Date(t)).map((x) => [x.type, x.value]))
  return `${p.year}-${p.month}-${p.day}`
}

/** The minutes a zone is ahead of UTC at a moment. */
function offset(ms: number, zone: string) {
  const p = Object.fromEntries(format(zone, 'parts', { year: 'numeric', month: 'numeric', day: 'numeric', hour: 'numeric', minute: 'numeric', second: 'numeric', hourCycle: 'h23' }).formatToParts(ms).map((x) => [x.type, Number(x.value)]))
  return Math.round((Date.UTC(p.year!, p.month! - 1, p.day, p.hour, p.minute, p.second) - ms) / 60_000)
}

/** startOf is the first moment of a day in a zone, or a time of that day. */
export function startOf(day: string, zone: string, time = '00:00'): Date {
  const wall = Date.parse(`${day}T${time}:00Z`)
  const first = wall - offset(wall, zone) * 60_000
  return new Date(wall - offset(first, zone) * 60_000)
}

/** addDays counts days of the calendar. */
export const addDays = (day: string, n: number) => new Date(Date.parse(`${day}T00:00:00Z`) + n * 86_400_000).toISOString().slice(0, 10)

/** Today, Tomorrow, Yesterday or the name of the day. */
export function dayLabel(day: string, zone: string, now: Time = Date.now()) {
  const today = dayOf(now, zone)
  if (day === today) return 'Today'
  if (day === addDays(today, 1)) return 'Tomorrow'
  if (day === addDays(today, -1)) return 'Yesterday'
  return dayName(`${day}T12:00:00Z`, 'UTC')
}

/** thinned is every so many of a list, so that at most `most` are left. */
export const thinned = <T>(list: readonly T[], most: number) => {
  const every = Math.max(1, Math.ceil(list.length / Math.max(1, most)))
  return list.filter((_, i) => i % every === 0)
}

/** 1 h 35 min */
export function minutesText(minutes: number) {
  const m = Math.round(minutes)
  if (m < 60) return `${m} min`
  return m % 60 ? `${Math.floor(m / 60)} h ${m % 60} min` : `${m / 60} h`
}
export const lengthOf = (a: { start_at: string; end_at: string }) => (Date.parse(a.end_at) - Date.parse(a.start_at)) / 60_000
