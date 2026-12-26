import { RelativeTime, type TimelineItem } from '@aurimasniekis/ts-x-ui'
import { categoryName } from './broadcast'
import type { Revision } from './queries'
import { dayClock } from './time'

export const changeKinds: Record<Revision['kind'], { label: string; tone: 'accent' | 'warning' | 'danger' | 'success' }> = {
  rescheduled: { label: 'Moved', tone: 'warning' },
  updated: { label: 'Changed', tone: 'accent' },
  removed: { label: 'Taken off', tone: 'danger' },
  restored: { label: 'Back again', tone: 'success' },
}
const fields: Record<string, string> = { start_at: 'Start', end_at: 'End', title: 'Title', description: 'Description', category: 'Kind', genre: 'Genre', season: 'Season', episode: 'Episode', year: 'Year', live: 'Live', repeat: 'Repeat', premiere: 'Premiere', age_rating: 'Age' }

function value(field: string, v: string, zone: string) {
  if (!v) return 'nothing'
  if (field.endsWith('_at')) return dayClock(v, zone)
  if (field === 'category') return categoryName(v)
  return v.length > 80 ? `${v.slice(0, 80)}…` : v
}

export function ChangeText({ changes, zone }: { changes: Revision['changes']; zone: string }) {
  return (
    <span className="flex flex-col gap-0.5">
      {changes?.map((c) => (
        <span key={c.field} className="wrap-anywhere">
          {fields[c.field] ?? c.field}: <del className="text-muted">{value(c.field, c.before, zone)}</del> → <ins className="no-underline">{value(c.field, c.after, zone)}</ins>
        </span>
      ))}
    </span>
  )
}

export const changeItems = (revisions: readonly Revision[], zone: string): TimelineItem[] =>
  revisions.map((r) => ({ id: String(r.id), title: changeKinds[r.kind].label, tone: changeKinds[r.kind].tone, time: <RelativeTime value={r.detected_at} />, description: r.changes?.length ? <ChangeText changes={r.changes} zone={zone} /> : undefined }))
