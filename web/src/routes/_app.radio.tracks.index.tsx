import { EmptyState, formatCount, RelativeTime } from '@aurimasniekis/ts-x-ui'
import { cursorPaging, flatPages } from '@aurimasniekis/ts-x-ui/api'
import { ListLayout, Page } from '@aurimasniekis/ts-x-ui/layouts'
import { asOneOf, asText, searchParams } from '@aurimasniekis/ts-x-ui/router'
import { DataTable, type Column } from '@aurimasniekis/ts-x-ui/tables'
import { useInfiniteQuery } from '@tanstack/react-query'
import { createFileRoute } from '@tanstack/react-router'
import { Music2 } from 'lucide-react'
import { api, type Schemas } from '@/api'
import { ChannelFilter, Cover, TrackName } from '@/shared/broadcast'
import { asList, joined, listOf, orNone } from '@/shared/search'
import { RadioTabs } from '@/shared/tabs'

type Track = Schemas['RadioTrack']
const sorts = ['recent', 'plays', 'name', 'first'] as const

export const Route = createFileRoute('/_app/radio/tracks/')({ validateSearch: searchParams({ q: asText, channels: asList, sort: asOneOf(sorts) }), component: Tracks })

const columns: Column<Track>[] = [
  {
    id: 'name',
    header: 'Track',
    rowHeader: true,
    sortable: true,
    cell: (t) => (
      <span className="flex min-w-0 items-center gap-3">
        <Cover playback={{ track: t }} className="size-8" />
        <TrackName track={t} />
      </span>
    ),
  },
  { id: 'plays', header: 'Plays', align: 'right', width: '6rem', sortable: true, cell: (t) => formatCount(t.plays) },
  { id: 'first', header: 'First played', align: 'right', from: 'md', width: '10rem', sortable: true, cell: (t) => <RelativeTime value={t.first_play_at} /> },
  { id: 'recent', header: 'Last played', align: 'right', from: 'sm', width: '10rem', sortable: true, cell: (t) => <RelativeTime value={t.last_play_at} /> },
]

function Tracks() {
  const search = Route.useSearch()
  const navigate = Route.useNavigate()
  const channels = listOf(search.channels)
  const query = { q: search.q, channel: orNone(channels), sort: search.sort, limit: 50 }
  const q = useInfiniteQuery({ queryKey: ['playback', 'tracks', query], queryFn: ({ pageParam, signal }) => api.get('/tracks', { query: { ...query, cursor: pageParam }, signal }), ...cursorPaging, placeholderData: (old) => old })
  const ask = (patch: Partial<typeof search>) => void navigate({ search: (old) => ({ ...old, ...patch }), replace: true })
  const sort = search.sort ?? 'recent'
  return (
    <ListLayout header={<Page.Header title="Tracks" description="Every track that was heard." tabs={<RadioTabs />} />}>
      <DataTable
        label="Tracks"
        mode="server"
        columns={columns}
        rows={flatPages(q.data)}
        rowId={(t) => String(t.id)}
        error={q.error}
        errorTitle="The tracks could not be loaded"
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
            <DataTable.Search placeholder="Search title or artist" />
            <ChannelFilter type="radio" value={channels} onChange={(v) => ask({ channels: joined(v) })} className="min-w-52" />
          </>
        }
        empty={<EmptyState icon={Music2} title="No tracks yet" description="They appear here once a station is collected." />}
      />
    </ListLayout>
  )
}
