import { Heatmap } from '@aurimasniekis/ts-x-ui/charts'
import { TimeChart, type TimeChartProps } from '@aurimasniekis/ts-x-ui/charts-time'
import { useQuery } from '@tanstack/react-query'
import { airplayQuery, distributionQuery } from './queries'
import { clock, dayClock, dayName, dayOf, shortDay, startOf, thinned, useZone } from './time'

export interface StatsFilter {
  channel?: string[]
  from?: string
  to?: string
  track_id?: number
  artist_id?: number
  program_id?: number
}

export const weekdays = ['Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday', 'Sunday']
const hours = Array.from({ length: 24 }, (_, h) => `${String(h).padStart(2, '0')}:00`)

// A day's label belongs under its bar. Without this the axis has labels at round
// times of the browser's zone, and names a day twice.
const underBars: NonNullable<TimeChartProps['options']> = (o) => ({
  ...o,
  axes: o.axes?.map((axis, i) => (i ? axis : { ...axis, splits: (u) => thinned([...(u.data[0] ?? [])], u.width / 72) })),
})

/** Airplay is how often something was played over time. */
export function Airplay({ filter, title = 'Plays over time' }: { filter: StatsFilter; title?: string }) {
  const zone = useZone()
  const q = useQuery(airplayQuery({ ...filter, tz: zone }))
  const points = q.data?.points ?? undefined
  const byHour = q.data?.bucket === 'hour'
  return (
    <TimeChart
      title={title}
      description={q.data && `By ${q.data.bucket}, in ${zone}`}
      height={220}
      times={q.data ? (points ?? []).map((p) => Date.parse(p.start)) : undefined}
      series={[{ label: 'Plays', kind: 'bars', values: (points ?? []).map((p) => p.plays), format: (v) => String(v ?? 0) }]}
      yMin={0}
      formatTime={(ms) => (byHour ? dayClock(ms, zone) : dayName(ms, zone))}
      formatTick={(ms) => (byHour && ms !== startOf(dayOf(ms, zone), zone).getTime() ? clock(ms, zone) : shortDay(ms, zone))}
      options={underBars}
      loading={q.isPending}
      busy={q.isPlaceholderData}
      error={q.error}
      onRetry={() => void q.refetch()}
      empty="Nothing was played in this time."
      note={points?.some((p) => p.partial) ? 'The first or last bar covers only a part of its time.' : undefined}
    />
  )
}

/** WhenPlayed is the hours of the week something is played in. */
export function WhenPlayed({ filter }: { filter: StatsFilter }) {
  const zone = useZone()
  const q = useQuery(distributionQuery({ ...filter, tz: zone }))
  return (
    <Heatmap
      title="Hours of the week"
      description={`Plays by weekday and hour, in ${zone}`}
      rows={weekdays}
      columns={hours}
      values={q.data && (q.data.weekday_hours ?? []).map((r) => r ?? [])}
      labelEvery={6}
      loading={q.isPending}
      busy={q.isPlaceholderData}
      error={q.error}
      onRetry={() => void q.refetch()}
      format={(n) => `${n} plays`}
    />
  )
}
