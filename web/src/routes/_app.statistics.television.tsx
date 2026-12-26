import { Card, EmptyState, formatCount, MetricCard, Notice } from '@aurimasniekis/ts-x-ui'
import { QueryBoundary } from '@aurimasniekis/ts-x-ui/api'
import { BarChart } from '@aurimasniekis/ts-x-ui/charts'
import { DashboardLayout, Page } from '@aurimasniekis/ts-x-ui/layouts'
import { NavLink } from '@aurimasniekis/ts-x-ui/navigation'
import { searchParams } from '@aurimasniekis/ts-x-ui/router'
import { DataTable, type Column } from '@aurimasniekis/ts-x-ui/tables'
import { useQuery } from '@tanstack/react-query'
import { createFileRoute } from '@tanstack/react-router'
import { Tv } from 'lucide-react'
import type { Schemas } from '@/api'
import { categoryName, ChannelFilter, ChannelMark, Rows } from '@/shared/broadcast'
import { Poster } from '@/shared/media'
import { PeriodPicker, periodParams, rangeOf } from '@/shared/period'
import { televisionQuery } from '@/shared/queries'
import { asList, joined, listOf, orNone } from '@/shared/search'
import { StatisticsTabs } from '@/shared/tabs'
import { useZone } from '@/shared/time'

type ChannelStats = Schemas['GuideChannelStats']
export const Route = createFileRoute('/_app/statistics/television')({ validateSearch: searchParams({ ...periodParams, channels: asList }), component: TelevisionStatistics })

const hoursText = (n: number) => `${n.toLocaleString('en-GB', { maximumFractionDigits: n < 10 ? 1 : 0 })} h`

const columns: Column<ChannelStats>[] = [
  {
    id: 'channel',
    header: 'Channel',
    rowHeader: true,
    sortable: true,
    value: (c) => c.channel.name,
    cell: (c) => (
      <span className="flex min-w-0 items-center gap-3">
        <ChannelMark channel={c.channel} />
        <span className="truncate">{c.channel.name}</span>
      </span>
    ),
  },
  { id: 'hours', header: 'Hours', align: 'right', width: '6rem', sortable: true, cell: (c) => hoursText(c.hours) },
  { id: 'programs', header: 'Programmes', align: 'right', from: 'sm', width: '8rem', sortable: true, cell: (c) => formatCount(c.programs) },
  { id: 'most', header: 'Mostly', from: 'md', cell: (c) => (c.shares ?? []).slice(0, 3).map((s) => categoryName(s.category)).join(', ') },
  { id: 'changes', header: 'Changes', align: 'right', from: 'sm', width: '6rem', sortable: true, cell: (c) => formatCount(c.changes) },
]

function TelevisionStatistics() {
  const search = Route.useSearch()
  const navigate = Route.useNavigate()
  const zone = useZone()
  const channels = listOf(search.channels)
  const ask = (patch: Partial<typeof search>) => void navigate({ search: (old) => ({ ...old, ...patch }), replace: true })
  const q = useQuery(televisionQuery({ ...rangeOf(search, zone), channel: orNone(channels), tz: zone }))
  const d = q.data
  return (
    <DashboardLayout
      header={
        <>
          <Page.Header title="Statistics" description="What was scheduled on television, by hours of the schedule." tabs={<StatisticsTabs />} />
          <div className="mb-(--space-form) flex flex-wrap items-center gap-2">
            <PeriodPicker value={search} onChange={ask} />
            <ChannelFilter type="television" value={channels} onChange={(v) => ask({ channels: joined(v) })} className="min-w-52 flex-1 sm:max-w-xs" />
          </div>
        </>
      }
      metrics={
        <>
          <MetricCard label="Scheduled" value={d && hoursText(d.hours)} hint={d && `${formatCount(d.airings)} broadcasts`} />
          <MetricCard label="Programmes" value={d && formatCount(d.programs)} hint="different ones" />
          <MetricCard label="Films" value={d && formatCount(d.movies)} hint="different ones" />
          <MetricCard label="Matched" value={d && (d.matchable ? `${Math.round((d.matched / d.matchable) * 100)}%` : '–')} hint="of films and series" />
        </>
      }
    >
      {!!d?.days_missing && (
        <Notice tone="warning" className="lg:col-span-full">
          {d.days_missing === 1 ? 'The schedule of one day and channel is missing.' : `The schedules of ${d.days_missing} days and channels are missing.`} History, Coverage shows which.
        </Notice>
      )}
      <Card className="p-4 lg:col-span-2">
        <BarChart title="Kinds of programmes" orientation="horizontal" height={280} data={d && (d.categories ?? []).map((c) => ({ key: c.category, label: categoryName(c.category), value: Math.round(c.hours * 10) / 10 }))} format={hoursText} loading={q.isPending} busy={q.isPlaceholderData} error={q.error} onRetry={() => void q.refetch()} empty="Nothing was scheduled in this time." />
      </Card>
      <Card className="p-4 lg:col-span-2">
        <BarChart title="Films and series by hour" description={`How many start in each hour, in ${zone}`} height={280} labelEvery={6} data={d && (d.hourly ?? []).map((v, h) => ({ key: String(h), label: String(h).padStart(2, '0'), title: `${String(h).padStart(2, '0')}:00`, value: v }))} format={formatCount} loading={q.isPending} busy={q.isPlaceholderData} error={q.error} onRetry={() => void q.refetch()} empty="Nothing was scheduled in this time." />
      </Card>
      <div className="lg:col-span-2">
        <Page.Section title="Channels">
          <DataTable label="Channels" columns={columns} rows={d && (d.channels ?? [])} rowId={(c) => c.channel.id} defaultSort={{ id: 'hours', desc: true }} error={q.error} onRetry={() => void q.refetch()} empty={<EmptyState icon={Tv} title="Nothing was scheduled in this time" />} />
        </Page.Section>
      </div>
      <Page.Section title="Most repeated">
        <QueryBoundary query={q} title="The list could not be loaded" isEmpty={(x) => !x.most_aired?.length} empty={<EmptyState title="Nothing was on twice" />}>
          {(x) => (
            <Rows label="Most repeated">
              {x.most_aired?.map((m) => (
                <div key={m.listing_id} className="flex items-center gap-3 px-4 py-2">
                  {m.media && <Poster media={m.media} className="w-7 shrink-0 rounded-sm" />}
                  <span className="flex min-w-0 flex-col">
                    <NavLink to={m.media ? `/discover/${m.media.id}` : `/history/broadcasts?q=${encodeURIComponent(m.title)}`} className="truncate text-item leading-6 text-primary hover:underline">
                      {m.title}
                    </NavLink>
                    <span className="text-meta text-muted">
                      {categoryName(m.category)}, {hoursText(m.hours)}
                    </span>
                  </span>
                  <span className="ml-auto shrink-0 text-item tabular-nums text-primary">{m.airings}×</span>
                </div>
              ))}
            </Rows>
          )}
        </QueryBoundary>
      </Page.Section>
    </DashboardLayout>
  )
}
