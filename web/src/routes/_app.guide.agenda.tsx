import { Button, EmptyState, SearchInput, Select, Text } from '@aurimasniekis/ts-x-ui'
import { flatPages, LoadMore, QueryBoundary, cursorPaging } from '@aurimasniekis/ts-x-ui/api'
import { useDebounced } from '@aurimasniekis/ts-x-ui/hooks'
import { ListLayout, Page } from '@aurimasniekis/ts-x-ui/layouts'
import { asNumber, asOneOf, asText, searchParams } from '@aurimasniekis/ts-x-ui/router'
import { useInfiniteQuery } from '@tanstack/react-query'
import { createFileRoute } from '@tanstack/react-router'
import { CalendarSearch } from 'lucide-react'
import * as React from 'react'
import { api } from '@/api'
import { AiringRow, categories, categoryValues, ChannelFilter, Rows, useNow } from '@/shared/broadcast'
import { DayPicker } from '@/shared/day-picker'
import type { Airing } from '@/shared/queries'
import { asDay, asFlag, asList, joined, listOf, orNone } from '@/shared/search'
import { GuideTabs } from '@/shared/tabs'
import { addDays, dayLabel, dayOf, startOf, useZone } from '@/shared/time'
import { Credits } from '@/shared/credits'

export const Route = createFileRoute('/_app/guide/agenda')({
  validateSearch: searchParams({ q: asText, day: asDay, channels: asList, category: asOneOf(categoryValues), rating: asNumber, live: asFlag, premiere: asFlag }),
  component: Agenda,
})

const all = 'all'

function Agenda() {
  const search = Route.useSearch()
  const navigate = Route.useNavigate()
  const zone = useZone()
  const now = useNow(5 * 60_000)
  const today = dayOf(now, zone)
  const day = search.day ?? today
  const channels = listOf(search.channels)
  const [text, setText] = React.useState(search.q ?? '')
  const typed = useDebounced(text, 250)
  const ask = (patch: Partial<typeof search>) => void navigate({ search: (old) => ({ ...old, ...patch }), replace: true })
  React.useEffect(() => {
    void navigate({ search: (old) => ({ ...old, q: typed || undefined }), replace: true })
  }, [typed, navigate])
  // Today starts now: what is over is under History.
  const from = day === today ? new Date(Math.floor(now / 300_000) * 300_000) : startOf(day, zone)
  // A search looks at everything that is known from there on.
  const to = search.q ? undefined : startOf(addDays(day, 1), zone).toISOString()
  const query = { from: from.toISOString(), to, channel: orNone(channels), q: search.q, category: search.category, min_rating: search.rating, live: search.live, premiere: search.premiere, limit: 60 }
  const q = useInfiniteQuery({
    queryKey: ['schedule', 'agenda', query],
    queryFn: ({ pageParam, signal }) => api.get('/airings', { query: { ...query, cursor: pageParam }, signal }),
    ...cursorPaging,
    placeholderData: (old) => old,
  })
  const days = new Map<string, Airing[]>()
  for (const a of flatPages(q.data) ?? []) {
    const d = dayOf(a.start_at, zone)
    days.set(d, [...(days.get(d) ?? []), a])
  }
  const filtered = !!(search.q || channels.length || search.category || search.rating || search.live || search.premiere)
  return (
    <ListLayout
      header={<Page.Header title="Guide" description={`What starts next, on every channel. Times are in ${zone}.`} tabs={<GuideTabs />} />}
      toolbar={
        <>
          <SearchInput aria-label="Search programmes" placeholder="Search programmes" value={text} onValueChange={setText} className="min-w-48 flex-1 sm:max-w-xs" />
          <DayPicker day={day} zone={zone} onChange={(d) => ask({ day: d })} />
          <ChannelFilter type="television" value={channels} onChange={(v) => ask({ channels: joined(v) })} className="min-w-48 flex-1 sm:max-w-xs" />
          <Select aria-label="Category" className="w-40" value={search.category ?? all} onValueChange={(v) => ask({ category: v === all ? undefined : (v as typeof search.category) })} options={[{ value: all, label: 'All categories' }, ...categories]} />
          <Select
            aria-label="Rating"
            className="w-36"
            value={String(search.rating ?? all)}
            onValueChange={(v) => ask({ rating: v === all ? undefined : Number(v) })}
            options={[{ value: all, label: 'Any rating' }, ...[6, 7, 8].map((n) => ({ value: String(n), label: `${n} or better` }))]}
          />
        </>
      }
    >
      <QueryBoundary
        query={q}
        title="The agenda could not be loaded"
        isEmpty={() => days.size === 0}
        empty={
          <EmptyState
            icon={CalendarSearch}
            title={filtered ? 'Nothing fits these filters' : 'Nothing more is known for this day'}
            description={filtered ? 'Try fewer filters or another day.' : 'Schedules are fetched some days ahead. Settings, Collection says how many.'}
            action={filtered && <Button onClick={() => (setText(''), void navigate({ search: {}, replace: true }))}>Clear filters</Button>}
          />
        }
      >
        {() => (
          <div className="flex flex-col gap-(--space-section)">
            {[...days].map(([d, list]) => (
              <section key={d} className="flex flex-col gap-2">
                <Text asChild size="section" tone="secondary">
                  <h2>{dayLabel(d, zone)}</h2>
                </Text>
                <Rows label={dayLabel(d, zone)}>
                  {list.map((a) => (
                    <AiringRow key={a.id} airing={a} />
                  ))}
                </Rows>
              </section>
            ))}
            <LoadMore query={q} />
          </div>
        )}
      </QueryBoundary>
      <Credits of="program_schedule" />
    </ListLayout>
  )
}
