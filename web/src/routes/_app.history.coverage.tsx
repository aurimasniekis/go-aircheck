import { Card, EmptyState, formatDuration, KVList, Notice, Tooltip } from '@aurimasniekis/ts-x-ui'
import { QueryBoundary } from '@aurimasniekis/ts-x-ui/api'
import { ListLayout, Page } from '@aurimasniekis/ts-x-ui/layouts'
import { searchParams } from '@aurimasniekis/ts-x-ui/router'
import { useQuery } from '@tanstack/react-query'
import { createFileRoute } from '@tanstack/react-router'
import { ShieldCheck } from 'lucide-react'
import type { Schemas } from '@/api'
import { ChannelMark, StateBadge } from '@/shared/broadcast'
import { PeriodPicker, periodParams, rangeOf } from '@/shared/period'
import { channelsQuery, coverageQuery, summaryQuery, type Channel } from '@/shared/queries'
import { HistoryTabs } from '@/shared/tabs'
import { addDays, dayClock, dayLabel, dayOf, useZone } from '@/shared/time'

export const Route = createFileRoute('/_app/history/coverage')({ validateSearch: searchParams(periodParams), component: Coverage })

const reasons: Record<Schemas['RadioGap']['reason'], string> = { provider_outage: 'The station did not answer', collector_down: 'Aircheck was not running', imported: 'Missing in the imported history' }

function Coverage() {
  const search = Route.useSearch()
  const navigate = Route.useNavigate()
  const zone = useZone()
  const channels = useQuery(channelsQuery({}))
  const seen = (channels.data?.items ?? []).filter((c) => c.enabled || c.state.first_success_at)
  const radio = seen.filter((c) => c.type === 'radio')
  const range = rangeOf(search, zone, 'week')
  return (
    <ListLayout
      header={<Page.Header title="History" description="How complete the history is, so that missing is not mistaken for silent." tabs={<HistoryTabs />} />}
      toolbar={<PeriodPicker value={search} onChange={(p) => void navigate({ search: p, replace: true })} without={['year', 'all']} />}
    >
      <QueryBoundary query={channels} title="The channels could not be loaded" isEmpty={() => !seen.length} empty={<EmptyState icon={ShieldCheck} title="No channel is collected yet" description="Turn channels on under Settings, Channels." />}>
        {() => (
          <div className="flex flex-col gap-(--space-section)">
            {!!radio.length && (
              <Page.Section title="Radio">
                <div className="grid gap-3 lg:grid-cols-2">
                  {radio.map((c) => (
                    <Station key={c.id} channel={c} range={range} zone={zone} />
                  ))}
                </div>
              </Page.Section>
            )}
            {seen.some((c) => c.type === 'television') && <Television />}
          </div>
        )}
      </QueryBoundary>
    </ListLayout>
  )
}

function Station({ channel: c, range, zone }: { channel: Channel; range: { from?: string; to?: string }; zone: string }) {
  const q = useQuery(summaryQuery({ ...range, channel: [c.slug], tz: zone }))
  return (
    <Card title={c.name} icon={<ChannelMark channel={c} />} actions={<StateBadge state={c.state.status} error={c.state.last_error} />}>
      <QueryBoundary query={q} title="The coverage could not be loaded">
        {({ coverage: v }) => (
          <div className="flex flex-col gap-3">
            <KVList
              items={[
                { label: 'Covered', value: `${v.percent.toFixed(v.percent > 99 && v.percent < 100 ? 2 : 0)}% of the time` },
                v.since && { label: 'Collected since', value: dayClock(v.since, zone) },
                { label: 'Missing', value: v.gap_seconds ? formatDuration(v.gap_seconds * 1000) : 'Nothing' },
              ]}
            />
            {!!v.gaps?.length && (
              <ul aria-label={`Gaps of ${c.name}`} className="flex max-h-48 flex-col gap-1 overflow-auto text-meta text-secondary" tabIndex={-1}>
                {v.gaps.map((g) => (
                  <li key={g.from}>
                    {dayClock(g.from, zone)}, {formatDuration(Date.parse(g.to) - Date.parse(g.from))}: {reasons[g.reason]}
                  </li>
                ))}
              </ul>
            )}
          </div>
        )}
      </QueryBoundary>
    </Card>
  )
}

/** Television is a square for every channel and day of the schedule. */
function Television() {
  const zone = useZone()
  const today = dayOf(Date.now(), zone)
  const days = Array.from({ length: 10 }, (_, i) => addDays(today, i - 2))
  const q = useQuery(coverageQuery({ from: days[0], to: days.at(-1) }))
  return (
    <Page.Section title="Television" description="Which days of the schedule are known. A day grows until the channel has published all of it.">
      <QueryBoundary query={q} title="The coverage could not be loaded" isEmpty={(d) => !d.items?.length} empty={<Notice>No schedule was fetched yet.</Notice>}>
        {({ items }) => {
          const rows = new Map<string, Schemas['GuideDayStatus'][]>()
          for (const d of items ?? []) rows.set(d.channel.id, [...(rows.get(d.channel.id) ?? []), d])
          return (
            // eslint-disable-next-line jsx-a11y/no-noninteractive-tabindex -- a scroll area has to be reachable with the keyboard
            <div role="region" aria-label="Days of the schedule" tabIndex={0} className="overflow-x-auto rounded-lg border border-subtle bg-surface">
              <table className="w-full text-meta">
                <thead>
                  <tr className="border-b border-subtle text-muted">
                    <th scope="col" className="sticky left-0 bg-surface px-4 py-2 text-left">
                      Channel
                    </th>
                    {days.map((d) => (
                      <th key={d} scope="col" className="px-2 py-2 whitespace-nowrap">
                        {dayLabel(d, zone)}
                      </th>
                    ))}
                  </tr>
                </thead>
                <tbody className="divide-y divide-subtle">
                  {[...rows].map(([id, list]) => (
                    <tr key={id}>
                      <th scope="row" className="sticky left-0 max-w-40 truncate bg-surface px-4 py-2 text-left text-primary">
                        {list[0]!.channel.name}
                      </th>
                      {days.map((d) => (
                        <Day key={d} status={list.find((x) => x.day === d)} />
                      ))}
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )
        }}
      </QueryBoundary>
    </Page.Section>
  )
}

function Day({ status: s }: { status?: Schemas['GuideDayStatus'] }) {
  const [look, text] = !s ? ['text-faint', '–'] : s.error && !s.collected_at ? ['text-danger-fg', 'Failed'] : s.airings ? ['text-secondary', String(s.airings)] : ['text-warning-fg', 'None']
  return (
    <td className={`px-2 py-2 text-center tabular-nums ${look}`}>
      {s?.error ? (
        <Tooltip content={s.error}>
          <button type="button" className="underline decoration-dotted">
            {text}
          </button>
        </Tooltip>
      ) : (
        text
      )}
    </td>
  )
}
