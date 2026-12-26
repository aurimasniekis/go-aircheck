import { EmptyState, formatCount, RelativeTime } from '@aurimasniekis/ts-x-ui'
import { cursorPaging, flatPages } from '@aurimasniekis/ts-x-ui/api'
import { ListLayout, Page } from '@aurimasniekis/ts-x-ui/layouts'
import { NavLink } from '@aurimasniekis/ts-x-ui/navigation'
import { asOneOf, asText, searchParams } from '@aurimasniekis/ts-x-ui/router'
import { DataTable, type Column } from '@aurimasniekis/ts-x-ui/tables'
import { useInfiniteQuery } from '@tanstack/react-query'
import { createFileRoute } from '@tanstack/react-router'
import { MicVocal } from 'lucide-react'
import { api, type Schemas } from '@/api'
import { ChannelFilter } from '@/shared/broadcast'
import { asList, joined, listOf, orNone } from '@/shared/search'
import { RadioTabs } from '@/shared/tabs'

type Artist = Schemas['RadioArtist']
const sorts = ['recent', 'plays', 'name', 'first'] as const

export const Route = createFileRoute('/_app/radio/artists/')({ validateSearch: searchParams({ q: asText, channels: asList, sort: asOneOf(sorts) }), component: Artists })

const columns: Column<Artist>[] = [
  {
    id: 'name',
    header: 'Artist',
    rowHeader: true,
    sortable: true,
    cell: (a) => (
      <NavLink to={`/radio/artists/${a.id}`} className="text-item text-primary hover:underline">
        {a.name}
      </NavLink>
    ),
  },
  { id: 'tracks', header: 'Tracks', align: 'right', width: '6rem', from: 'sm', cell: (a) => formatCount(a.tracks) },
  { id: 'plays', header: 'Plays', align: 'right', width: '6rem', sortable: true, cell: (a) => formatCount(a.plays) },
  { id: 'first', header: 'First played', align: 'right', from: 'md', width: '10rem', sortable: true, cell: (a) => <RelativeTime value={a.first_play_at} /> },
  { id: 'recent', header: 'Last played', align: 'right', from: 'sm', width: '10rem', sortable: true, cell: (a) => <RelativeTime value={a.last_play_at} /> },
]

function Artists() {
  const search = Route.useSearch()
  const navigate = Route.useNavigate()
  const channels = listOf(search.channels)
  const query = { q: search.q, channel: orNone(channels), sort: search.sort, limit: 50 }
  const q = useInfiniteQuery({ queryKey: ['playback', 'artists', query], queryFn: ({ pageParam, signal }) => api.get('/artists', { query: { ...query, cursor: pageParam }, signal }), ...cursorPaging, placeholderData: (old) => old })
  const ask = (patch: Partial<typeof search>) => void navigate({ search: (old) => ({ ...old, ...patch }), replace: true })
  const sort = search.sort ?? 'recent'
  return (
    <ListLayout header={<Page.Header title="Artists" description="Everyone who was played." tabs={<RadioTabs />} />}>
      <DataTable
        label="Artists"
        mode="server"
        columns={columns}
        rows={flatPages(q.data)}
        rowId={(a) => String(a.id)}
        error={q.error}
        errorTitle="The artists could not be loaded"
        onRetry={() => void q.refetch()}
        busy={q.isPlaceholderData}
        search={search.q ?? ''}
        onSearchChange={(v) => ask({ q: v || undefined })}
        sort={{ id: sort, desc: sort !== 'name' }}
        onSortChange={(s) => ask({ sort: s.id as (typeof sorts)[number] })}
        loadMore={q}
        autoLoad
        toolbar={
          <>
            <DataTable.Search placeholder="Search artists" />
            <ChannelFilter type="radio" value={channels} onChange={(v) => ask({ channels: joined(v) })} className="min-w-52" />
          </>
        }
        empty={<EmptyState icon={MicVocal} title="No artists yet" description="They appear here once a station is collected." />}
      />
    </ListLayout>
  )
}
