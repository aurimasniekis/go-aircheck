import { Card, EmptyState, formatCount, formatDuration, MetricCard, Notice } from '@aurimasniekis/ts-x-ui'
import { QueryBoundary } from '@aurimasniekis/ts-x-ui/api'
import { DashboardLayout, Page } from '@aurimasniekis/ts-x-ui/layouts'
import { searchParams } from '@aurimasniekis/ts-x-ui/router'
import { useQuery } from '@tanstack/react-query'
import { createFileRoute } from '@tanstack/react-router'
import type { Schemas } from '@/api'
import { Airplay, WhenPlayed, type StatsFilter } from '@/shared/airplay'
import { ChannelFilter, Rows, TrackName } from '@/shared/broadcast'
import { PeriodPicker, periodParams, rangeOf } from '@/shared/period'
import { rotationQuery, summaryQuery } from '@/shared/queries'
import { asList, joined, listOf, orNone } from '@/shared/search'
import { StatisticsTabs } from '@/shared/tabs'
import { minutesText, useZone } from '@/shared/time'
import { TopList } from '@/shared/top-list'

export const Route = createFileRoute('/_app/statistics/')({ validateSearch: searchParams({ ...periodParams, channels: asList }), component: RadioStatistics })

function trend(c: Schemas['AnalyticsChange']) {
  if (c.state === 'new' || c.state === 'none' || !c.previous || c.percent === null) return undefined
  return { direction: c.delta > 0 ? ('up' as const) : c.delta < 0 ? ('down' as const) : ('flat' as const), label: `${c.delta > 0 ? '+' : ''}${c.percent.toFixed(0)}% against before` }
}

function RadioStatistics() {
  const search = Route.useSearch()
  const navigate = Route.useNavigate()
  const zone = useZone()
  const channels = listOf(search.channels)
  const ask = (patch: Partial<typeof search>) => void navigate({ search: (old) => ({ ...old, ...patch }), replace: true })
  const filter: StatsFilter = { ...rangeOf(search, zone), channel: orNone(channels) }
  const summary = useQuery(summaryQuery({ ...filter, tz: zone }))
  const s = summary.data
  return (
    <DashboardLayout
      header={
        <>
          <Page.Header title="Statistics" description="What stations played. Announcements and advertising are not counted." tabs={<StatisticsTabs />} />
          <div className="mb-(--space-form) flex flex-wrap items-center gap-2">
            <PeriodPicker value={search} onChange={ask} />
            <ChannelFilter type="radio" value={channels} onChange={(v) => ask({ channels: joined(v) })} className="min-w-52 flex-1 sm:max-w-xs" />
          </div>
        </>
      }
      metrics={
        <>
          <MetricCard label="Plays" value={s && formatCount(s.plays)} trend={s && trend(s.change)} />
          <MetricCard label="Tracks" value={s && formatCount(s.tracks)} hint={s && `${formatCount(s.new_tracks)} for the first time`} />
          <MetricCard label="Artists" value={s && formatCount(s.artists)} />
          <MetricCard label="Covered" value={s && `${s.coverage.percent.toFixed(0)}%`} hint={s && (s.coverage.gap_seconds ? `${formatDuration(s.coverage.gap_seconds * 1000)} are missing` : 'Nothing is missing')} />
        </>
      }
    >
      {s && s.plays > 0 && !s.coverage.complete && (
        <Notice tone="warning" className="lg:col-span-full">
          Some of this time was not collected, so the numbers are lower than what was played. History, Coverage shows when.
        </Notice>
      )}
      <Card className="p-4 lg:col-span-2">
        <Airplay filter={filter} />
      </Card>
      <Card className="p-4">
        <WhenPlayed filter={filter} />
      </Card>
      <TopList filter={filter} by="track" title="Top tracks" />
      <TopList filter={filter} by="artist" title="Top artists" />
      <TopList filter={filter} by="program" title="Top programmes" />
      <div className="lg:col-span-full">
        <Rotation filter={filter} />
      </div>
    </DashboardLayout>
  )
}

function Rotation({ filter }: { filter: StatsFilter }) {
  const zone = useZone()
  const q = useQuery(rotationQuery({ ...filter, tz: zone }))
  return (
    <Page.Section title="Rotation" description="How often the stations repeat themselves.">
      <QueryBoundary query={q} title="The rotation could not be loaded" isEmpty={(d) => !d.plays} empty={<EmptyState title="Nothing was played in this time" />}>
        {(r) => (
          <div className="flex flex-col gap-4">
            <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
              <MetricCard label="Plays of a track" value={r.plays_per_track.toFixed(1)} hint="on average" />
              <MetricCard label="Until it returns" value={r.median_repeat_minutes ? minutesText(r.median_repeat_minutes) : '–'} hint="for half of the repeats" />
              <MetricCard label="Repeats" value={`${(r.repeat_share * 100).toFixed(0)}%`} hint="of all plays" />
              <MetricCard label="Only once" value={formatCount(r.once_only)} hint={`of ${formatCount(r.tracks)} tracks`} />
            </div>
            <div className="grid gap-4 lg:grid-cols-3">
              <Tracks title="Quickest to return" items={r.fastest} hint={(t) => (t.median_repeat_minutes ? `after ${minutesText(t.median_repeat_minutes)}` : '')} />
              <Tracks title="New in rotation" items={r.new} hint={(t) => `${t.plays} plays`} />
              <Tracks title="Gone from rotation" items={r.gone} hint={(t) => `${t.plays} plays before`} />
            </div>
          </div>
        )}
      </QueryBoundary>
    </Page.Section>
  )
}

function Tracks({ title, items, hint }: { title: string; items: Schemas['RadioRotationTrack'][] | null; hint: (t: Schemas['RadioRotationTrack']) => string }) {
  return (
    <div className="flex flex-col gap-2">
      <h3 className="text-section text-secondary">{title}</h3>
      {items?.length ? (
        <Rows label={title}>
          {items.map((t) => (
            <div key={t.track.id} className="flex items-center gap-3 px-4 py-2">
              <TrackName track={t.track} />
              <span className="ml-auto shrink-0 text-meta text-secondary">{hint(t)}</span>
            </div>
          ))}
        </Rows>
      ) : (
        <p className="text-meta text-muted">None in this time.</p>
      )}
    </div>
  )
}
