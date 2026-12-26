import { Badge, EmptyState, RelativeTime, Select } from '@aurimasniekis/ts-x-ui'
import { cursorPaging, flatPages, LoadMore, QueryBoundary } from '@aurimasniekis/ts-x-ui/api'
import { ListLayout, Page } from '@aurimasniekis/ts-x-ui/layouts'
import { NavLink } from '@aurimasniekis/ts-x-ui/navigation'
import { asOneOf, searchParams } from '@aurimasniekis/ts-x-ui/router'
import { useInfiniteQuery } from '@tanstack/react-query'
import { createFileRoute } from '@tanstack/react-router'
import { History } from 'lucide-react'
import { api } from '@/api'
import { ChannelFilter, ChannelMark, Rows } from '@/shared/broadcast'
import { changeKinds, ChangeText } from '@/shared/changes'
import { PeriodPicker, periodParams, rangeOf } from '@/shared/period'
import { asList, joined, listOf, orNone } from '@/shared/search'
import { HistoryTabs } from '@/shared/tabs'
import { dayClock, useZone } from '@/shared/time'

const kinds = ['rescheduled', 'updated', 'removed', 'restored'] as const
export const Route = createFileRoute('/_app/history/changes')({ validateSearch: searchParams({ ...periodParams, channels: asList, kind: asOneOf(kinds) }), component: Changes })

function Changes() {
  const search = Route.useSearch()
  const navigate = Route.useNavigate()
  const zone = useZone()
  const channels = listOf(search.channels)
  const ask = (patch: Partial<typeof search>) => void navigate({ search: (old) => ({ ...old, ...patch }), replace: true })
  const filter = { ...rangeOf(search, zone, 'week'), channel: orNone(channels), kind: search.kind }
  const q = useInfiniteQuery({ queryKey: ['schedule', 'changes', filter], queryFn: ({ pageParam, signal }) => api.get('/schedule-changes', { query: { ...filter, limit: 50, cursor: pageParam }, signal }), ...cursorPaging, placeholderData: (old) => old })
  return (
    <ListLayout
      header={<Page.Header title="History" description="How the schedules changed after they were first seen." tabs={<HistoryTabs />} />}
      toolbar={
        <>
          <ChannelFilter type="television" value={channels} onChange={(v) => ask({ channels: joined(v) })} className="min-w-48 flex-1 sm:max-w-xs" />
          <Select aria-label="Change" className="w-40" value={search.kind ?? 'all'} onValueChange={(v) => ask({ kind: v === 'all' ? undefined : (v as typeof search.kind) })} options={[{ value: 'all', label: 'Every change' }, ...kinds.map((k) => ({ value: k, label: changeKinds[k].label }))]} />
          <PeriodPicker value={search} onChange={ask} />
        </>
      }
    >
      <QueryBoundary query={q} title="The changes could not be loaded" isEmpty={(d) => !flatPages(d)?.length} empty={<EmptyState icon={History} title="No schedule changed in this time" />}>
        {(d) => (
          <div className="flex flex-col gap-4">
            <Rows label="Schedule changes">
              {flatPages(d)?.map((r) => (
                <div key={r.id} className="flex items-start gap-3 px-4 py-3">
                  {r.airing && <ChannelMark channel={r.airing.channel} />}
                  <span className="flex min-w-0 flex-1 flex-col gap-1">
                    {r.airing && (
                      <NavLink to={`/guide/airing/${r.airing.id}`} className="truncate text-item leading-6 text-primary hover:underline">
                        {r.airing.title}
                      </NavLink>
                    )}
                    {r.airing && (
                      <span className="text-meta text-muted">
                        {r.airing.channel.name}, {dayClock(r.airing.start_at, zone)}
                      </span>
                    )}
                    <span className="text-meta text-secondary">
                      <ChangeText changes={r.changes} zone={zone} />
                    </span>
                  </span>
                  <span className="flex shrink-0 flex-col items-end gap-1">
                    <Badge tone={changeKinds[r.kind].tone}>{changeKinds[r.kind].label}</Badge>
                    <RelativeTime value={r.detected_at} className="text-meta text-muted" />
                  </span>
                </div>
              ))}
            </Rows>
            <LoadMore query={q} />
          </div>
        )}
      </QueryBoundary>
    </ListLayout>
  )
}
