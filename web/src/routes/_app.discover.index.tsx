import { Button, EmptyState, SearchInput, Segmented, Select, Skeleton } from '@aurimasniekis/ts-x-ui'
import { cursorPaging, flatPages, LoadMore, QueryBoundary } from '@aurimasniekis/ts-x-ui/api'
import { ListLayout, Page } from '@aurimasniekis/ts-x-ui/layouts'
import { NavLink } from '@aurimasniekis/ts-x-ui/navigation'
import { asNumber, asOneOf, asText, searchParams } from '@aurimasniekis/ts-x-ui/router'
import { useInfiniteQuery, useQuery } from '@tanstack/react-query'
import { createFileRoute } from '@tanstack/react-router'
import { Clapperboard } from 'lucide-react'
import { api } from '@/api'
import { ChannelFilter } from '@/shared/broadcast'
import { PosterCard } from '@/shared/media'
import { genresQuery } from '@/shared/queries'
import { asList, joined, listOf, orNone } from '@/shared/search'
import { useSearchText } from '@/shared/search-text'
import { DiscoverTabs } from '@/shared/tabs'
import { dayClock, useZone } from '@/shared/time'
import { Credits } from '@/shared/credits'

const whens = [
  { value: 'tonight', label: 'Tonight' },
  { value: 'today', label: 'Today' },
  { value: 'week', label: '7 days' },
  { value: 'upcoming', label: 'Upcoming' },
  { value: 'any', label: 'Ever' },
] as const
const sorts = [
  { value: 'soonest', label: 'Soonest first' },
  { value: 'rating', label: 'Best rated first' },
  { value: 'title', label: 'By title' },
  { value: 'year', label: 'Newest first' },
] as const

export const Route = createFileRoute('/_app/discover/')({
  validateSearch: searchParams({ q: asText, kind: asOneOf(['movie', 'series']), genre: asText, rating: asNumber, votes: asNumber, year: asNumber, when: asOneOf(whens.map((w) => w.value)), sort: asOneOf(sorts.map((s) => s.value)), channels: asList }),
  component: Discover,
})

const all = 'all'

function Discover() {
  const search = Route.useSearch()
  const navigate = Route.useNavigate()
  const zone = useZone()
  const channels = listOf(search.channels)
  const genres = useQuery(genresQuery)
  const ask = (patch: Partial<typeof search>) => void navigate({ search: (old) => ({ ...old, ...patch }), replace: true })
  const [text, setText] = useSearchText(search.q, (q) => ask({ q }))
  const query = { q: search.q, kind: search.kind, genre: search.genre, min_rating: search.rating, min_votes: search.votes, year: search.year, when: search.when ?? 'upcoming', sort: search.sort ?? 'soonest', channel: orNone(channels), tz: zone, limit: 48 } as const
  const q = useInfiniteQuery({ queryKey: ['media', 'list', query], queryFn: ({ pageParam, signal }) => api.get('/media', { query: { ...query, cursor: pageParam }, signal }), ...cursorPaging, placeholderData: (old) => old })
  const filtered = !!(search.q || search.kind || search.genre || search.rating || search.votes || search.year || search.when || channels.length)
  return (
    <ListLayout
      header={<Page.Header title="Discover" description="Films and series on the channels you collect." tabs={<DiscoverTabs />} />}
      toolbar={
        <>
          <SearchInput aria-label="Search films and series" placeholder="Search films and series" value={text} onValueChange={setText} className="min-w-48 flex-1 sm:max-w-xs" />
          <div className="no-scrollbar max-w-full overflow-x-auto">
            <Segmented label="When" value={search.when ?? 'upcoming'} onValueChange={(v) => ask({ when: v === 'upcoming' ? undefined : v })} options={whens} />
          </div>
          <Select aria-label="Kind" className="w-44" value={search.kind ?? all} onValueChange={(v) => ask({ kind: v === all ? undefined : (v as 'movie' | 'series') })} options={[{ value: all, label: 'Films and series' }, { value: 'movie', label: 'Films' }, { value: 'series', label: 'Series' }]} />
          <Select aria-label="Genre" className="w-40" value={search.genre ?? all} onValueChange={(v) => ask({ genre: v === all ? undefined : v })} options={[{ value: all, label: 'Every genre' }, ...(genres.data?.items ?? []).map((g) => ({ value: g, label: g }))]} />
          <Select aria-label="Rating" className="w-36" value={String(search.rating ?? all)} onValueChange={(v) => ask({ rating: v === all ? undefined : Number(v) })} options={[{ value: all, label: 'Any rating' }, ...[6, 7, 8].map((n) => ({ value: String(n), label: `${n} or better` }))]} />
          <Select aria-label="Votes" className="w-40" value={String(search.votes ?? all)} onValueChange={(v) => ask({ votes: v === all ? undefined : Number(v) })} options={[{ value: all, label: 'Any votes' }, ...[100, 1000, 10000].map((n) => ({ value: String(n), label: `${n}+ votes` }))]} />
          <Select aria-label="Order" className="w-40" value={search.sort ?? 'soonest'} onValueChange={(v) => ask({ sort: v === 'soonest' ? undefined : v })} options={sorts} />
          <ChannelFilter type="television" value={channels} onChange={(v) => ask({ channels: joined(v) })} className="min-w-48 flex-1 sm:max-w-xs" />
        </>
      }
    >
      <QueryBoundary
        query={q}
        title="The films and series could not be loaded"
        loading={
          <div className={gridClass} aria-busy="true" aria-label="Loading">
            {Array.from({ length: 12 }, (_, i) => (
              <Skeleton key={i} className="aspect-2/3 w-full rounded-md" />
            ))}
          </div>
        }
        isEmpty={(d) => !flatPages(d)?.length}
        empty={
          <EmptyState
            icon={Clapperboard}
            title={filtered ? 'Nothing fits these filters' : 'No films or series are known yet'}
            description={filtered ? 'Try fewer filters, or a longer time.' : 'They appear when a metadata provider knows what the channels show.'}
            action={
              filtered ? (
                <Button onClick={() => (setText(''), void navigate({ search: {}, replace: true }))}>Clear filters</Button>
              ) : (
                <Button asChild variant="primary">
                  <NavLink to="/settings/metadata-providers">Open metadata providers</NavLink>
                </Button>
              )
            }
          />
        }
      >
        {(d) => (
          <div className="flex flex-col gap-4">
            <div className={gridClass}>
              {flatPages(d)?.map((m) => (
                <PosterCard key={m.id} media={m}>
                  {m.next_at && (
                    <span className="truncate text-meta text-secondary">
                      {dayClock(m.next_at, zone)}
                      {m.channel && ` · ${m.channel.name}`}
                    </span>
                  )}
                </PosterCard>
              ))}
            </div>
            <LoadMore query={q} />
          </div>
        )}
      </QueryBoundary>
      <Credits of="movies" />
    </ListLayout>
  )
}

const gridClass = 'grid grid-cols-2 gap-x-4 gap-y-6 sm:grid-cols-4 lg:grid-cols-5 xl:grid-cols-6'
