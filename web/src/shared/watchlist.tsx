import type { Schemas } from '@/api'
import { categories, categoryName } from './broadcast'
import type { WatchCondition, WatchRule } from './queries'

export type Field = WatchCondition['field']
export type Op = NonNullable<WatchCondition['op']>

interface FieldInfo {
  label: string
  targets: readonly WatchRule['target'][]
  ops: readonly Op[]
  /** How its values are entered. */
  input: 'texts' | 'category' | 'weekday' | 'number' | 'none'
  hint?: string
}
const tv = ['television'] as const
const radio = ['radio'] as const

/** The fields a rule can look at, in the order they are offered. */
export const fields: Record<Field, FieldInfo> = {
  title: { label: 'Title', targets: ['television', 'radio'], ops: ['contains', 'is'], input: 'texts', hint: 'Accents and capitals do not matter' },
  category: { label: 'Kind of programme', targets: tv, ops: ['is'], input: 'category' },
  genre: { label: 'Genre', targets: tv, ops: ['is'], input: 'texts', hint: 'Such as Science Fiction' },
  person: { label: 'Person', targets: tv, ops: ['is', 'contains'], input: 'texts', hint: 'Actor, director or writer' },
  media: { label: 'Film or series', targets: tv, ops: ['is'], input: 'texts', hint: 'The number in its address under Discover' },
  rating: { label: 'Rating', targets: tv, ops: ['at_least', 'at_most'], input: 'number' },
  year: { label: 'Year', targets: tv, ops: ['is', 'at_least', 'at_most'], input: 'number' },
  live: { label: 'Live', targets: tv, ops: ['is'], input: 'none' },
  premiere: { label: 'Premiere', targets: tv, ops: ['is'], input: 'none' },
  artist: { label: 'Artist', targets: radio, ops: ['is', 'contains'], input: 'texts' },
  track: { label: 'Track', targets: radio, ops: ['contains', 'is'], input: 'texts' },
  time: { label: 'Time of day', targets: ['television', 'radio'], ops: ['is'], input: 'texts', hint: 'Such as 18:00-23:30, in the time zone of the channel' },
  weekday: { label: 'Day of the week', targets: ['television', 'radio'], ops: ['is'], input: 'weekday' },
  tag: { label: 'Tag of the channel', targets: ['television', 'radio'], ops: ['is'], input: 'texts' },
}
export const opNames: Record<Op, string> = { is: 'is', contains: 'contains', at_least: 'is at least', at_most: 'is at most' }
export const weekdayOptions = ['Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday', 'Sunday'].map((label, i) => ({ value: String(i + 1), label }))
export const categoryOptions = categories.map((c) => ({ value: c.value as string, label: c.label }))

/** conditionText says a condition in words. */
export function conditionText(c: WatchCondition): string {
  const f = fields[c.field]
  if (f.input === 'none') return `${c.not ? 'not ' : ''}${f.label.toLowerCase()}`
  const values = (c.values ?? []).map((v) => (f.input === 'weekday' ? (weekdayOptions.find((o) => o.value === v)?.label ?? v) : f.input === 'category' ? categoryName(v) : v))
  const op = opNames[c.op ?? 'is']
  return `${f.label.toLowerCase()} ${c.not ? (op.startsWith('is') ? op.replace('is', 'is not') : `does not ${op.replace('contains', 'contain')}`) : op} ${values.join(' or ')}`
}

export const ruleText = (r: Schemas['WatchRule']) => (r.conditions ?? []).map(conditionText).join(r.match === 'any' ? ', or ' : ', and ')
