import { EmptyState, SearchInput, Select } from '@aurimasniekis/ts-x-ui'
import { cursorPaging, flatPages, LoadMore, QueryBoundary } from '@aurimasniekis/ts-x-ui/api'
import { ListLayout, Page } from '@aurimasniekis/ts-x-ui/layouts'
import { asOneOf, asText, searchParams } from '@aurimasniekis/ts-x-ui/router'
import { useInfiniteQuery } from '@tanstack/react-query'
import { createFileRoute } from '@tanstack/react-router'
import { CalendarSearch } from 'lucide-react'
import { api } from '@/api'
import { AiringRow, categories, categoryValues, ChannelFilter, Rows, useNow } from '@/shared/broadcast'
import { PeriodPicker, periodParams, rangeOf } from '@/shared/period'
import { ExportMenu } from '@/shared/playbacks'
import { asList, joined, listOf, orNone } from '@/shared/search'
import { useSearchText } from '@/shared/search-text'
import { HistoryTabs } from '@/shared/tabs'
import { useZone } from '@/shared/time'

export const Route = createFileRoute('/_app/history/broadcasts')({ validateSearch: searchParams({ ...periodParams, q: asText, channels: asList, category: asOneOf(categoryValues) }), component: Broadcasts })

const all = 'all'

function Broadcasts() {
  const search = Route.useSearch()
  const navigate = Route.useNavigate()
  const zone = useZone()
  const now = useNow(10 * 60_000)
  const channels = listOf(search.channels)
  const ask = (patch: Partial<typeof search>) => void navigate({ search: (old) => ({ ...old, ...patch }), replace: true })
  const [text, setText] = useSearchText(search.q, (q) => ask({ q }))
  const range = rangeOf(search, zone, 'week')
  const filter = { from: range.from, to: range.to ?? new Date(Math.floor(now / 600_000) * 600_000).toISOString(), channel: orNone(channels), q: search.q, category: search.category, order: 'latest' as const }
  const q = useInfiniteQuery({ queryKey: ['schedule', 'past', filter], queryFn: ({ pageParam, signal }) => api.get('/airings', { query: { ...filter, limit: 50, cursor: pageParam }, signal }), ...cursorPaging, placeholderData: (old) => old })
  return (
    <ListLayout
      header={<Page.Header title="History" description="What was scheduled on television. Channels sometimes broadcast something else." tabs={<HistoryTabs />} actions={<ExportMenu path="/exports/airings" filter={filter} />} />}
      toolbar={
        <>
          <SearchInput aria-label="Search programmes" placeholder="Search programmes" value={text} onValueChange={setText} className="min-w-48 flex-1 sm:max-w-xs" />
          <ChannelFilter type="television" value={channels} onChange={(v) => ask({ channels: joined(v) })} className="min-w-48 flex-1 sm:max-w-xs" />
          <Select aria-label="Category" className="w-40" value={search.category ?? all} onValueChange={(v) => ask({ category: v === all ? undefined : (v as typeof search.category) })} options={[{ value: all, label: 'All categories' }, ...categories]} />
          <PeriodPicker value={search} onChange={ask} />
        </>
      }
    >
      <QueryBoundary query={q} title="The history could not be loaded" isEmpty={(d) => !flatPages(d)?.length} empty={<EmptyState icon={CalendarSearch} title="Nothing was scheduled in this time" description="Schedules are kept from the day a channel was turned on." />}>
        {(d) => (
          <div className="flex flex-col gap-4">
            <Rows label="Scheduled programmes">
              {flatPages(d)?.map((a) => (
                <AiringRow key={a.id} airing={a} day />
              ))}
            </Rows>
            <LoadMore query={q} />
          </div>
        )}
      </QueryBoundary>
    </ListLayout>
  )
}
