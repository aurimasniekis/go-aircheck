import { Button, cn, DropdownMenu, EmptyState, KVList, RelativeTime } from '@aurimasniekis/ts-x-ui'
import { cursorPaging, flatPages } from '@aurimasniekis/ts-x-ui/api'
import type { QueryOf } from '@aurimasniekis/ts-x-ui/api'
import { NavLink } from '@aurimasniekis/ts-x-ui/navigation'
import { DataTable, type Column } from '@aurimasniekis/ts-x-ui/tables'
import { useInfiniteQuery, useQuery } from '@tanstack/react-query'
import { Download, ListMusic } from 'lucide-react'
import * as React from 'react'
import { api } from '@/api'
import type { paths } from '@/api.gen'
import { Cover, TrackName, Uncertain } from './broadcast'
import { musicQuery, type Playback } from './queries'
import { clock, dayName, dayOf, shortDay, useZone } from './time'

type Filter = Omit<QueryOf<paths, '/playbacks'>, 'cursor' | 'limit'>

/**
 * Started is the day and time of a playback. On a phone the time comes first and
 * an older day sits under it, without its weekday, in a box of one width: the
 * column does not change with the days in the list. Today's day is left out
 * there.
 */
export function Started({ at, zone }: { at: string; zone: string }) {
  const today = dayOf(at, zone) === dayOf(Date.now(), zone)
  return (
    <span className="tabular-nums max-sm:flex max-sm:w-10.5 max-sm:flex-col-reverse">
      <span className={cn('whitespace-nowrap max-sm:text-micro max-sm:text-muted', today && 'max-sm:hidden')}>
        <span className="max-sm:hidden">{dayName(at, zone)}, </span>
        <span className="sm:hidden">{shortDay(at, zone)}</span>
      </span>
      <span className="whitespace-nowrap">{clock(at, zone)}</span>
    </span>
  )
}

/** Playbacks is what stations played, newest first. */
export function Playbacks({ filter, label = 'Playbacks', channel = true, track = true, empty }: { filter: Filter; label?: string; channel?: boolean; track?: boolean; empty?: React.ReactNode }) {
  const zone = useZone()
  const q = useInfiniteQuery({
    queryKey: ['playback', 'list', 'pages', filter],
    queryFn: ({ pageParam, signal }) => api.get('/playbacks', { query: { ...filter, limit: 50, cursor: pageParam }, signal }),
    ...cursorPaging,
    placeholderData: (old) => old,
  })
  const columns = React.useMemo<Column<Playback>[]>(
    () => [
      // On a phone the time's box has room to spare for the widest day, so the two
      // cells around the cover pad less: it is then as far from the time as from the title.
      { id: 'at', header: 'Started', width: '10.5rem', className: 'max-sm:pr-0', cell: (p) => <Started at={p.started_at} zone={zone} /> },
      ...(track
        ? [
            {
              id: 'track',
              header: 'Track',
              rowHeader: true,
              // Takes the room the others leave, and cuts long names off.
              className: 'w-full max-w-0 max-sm:pl-1.5',
              cell: (p: Playback) => (
                <span className="flex min-w-0 items-center gap-3">
                  <Cover playback={p} className="size-8" />
                  <TrackName track={p.track} />
                </span>
              ),
            },
          ]
        : []),
      ...(channel ? [{ id: 'channel', header: 'Station', from: 'md' as const, className: 'whitespace-nowrap', cell: (p: Playback) => p.channel.name }] : []),
      {
        id: 'program',
        header: 'Programme',
        from: 'lg',
        className: 'whitespace-nowrap',
        cell: (p) =>
          p.program ? (
            <NavLink to={`/radio/programs/${p.program.id}`} className="underline">
              {p.program.name}
            </NavLink>
          ) : (
            '–'
          ),
      },
      { id: 'uncertain', header: <span className="sr-only">Certainty</span>, label: 'Certainty', width: '6rem', align: 'right', from: 'sm', cell: (p) => <Uncertain playback={p} /> },
    ],
    [zone, channel, track],
  )
  return (
    <DataTable
      label={label}
      mode="server"
      columns={columns}
      rows={flatPages(q.data)}
      rowId={(p) => String(p.id)}
      error={q.error}
      errorTitle="The playbacks could not be loaded"
      onRetry={() => void q.refetch()}
      busy={q.isPlaceholderData}
      loadMore={q}
      autoLoad
      empty={empty ?? <EmptyState icon={ListMusic} title="Nothing was played in this time" description="Choose another time or other stations." />}
    />
  )
}

/** ExportMenu downloads what the filters show. */
export function ExportMenu({ path, filter }: { path: '/exports/playbacks' | '/exports/airings'; filter: Record<string, string | number | boolean | readonly string[] | undefined> }) {
  const href = (format: string) => {
    const p = new URLSearchParams({ format })
    for (const [k, v] of Object.entries(filter)) if (v !== undefined && v !== '') p.set(k, Array.isArray(v) ? v.join(',') : String(v))
    return `/api/v1${path}?${p}`
  }
  return (
    <DropdownMenu>
      <DropdownMenu.Trigger asChild>
        <Button>
          <Download aria-hidden="true" /> Export
        </Button>
      </DropdownMenu.Trigger>
      <DropdownMenu.Content>
        <DropdownMenu.Item asChild>
          <a href={href('csv')} download>
            As CSV
          </a>
        </DropdownMenu.Item>
        <DropdownMenu.Item asChild>
          <a href={href('json')} download>
            As JSON
          </a>
        </DropdownMenu.Item>
      </DropdownMenu.Content>
    </DropdownMenu>
  )
}

/** MusicFacts is what MusicBrainz knows of a track or artist. */
export function MusicFacts({ kind, id }: { kind: 'track' | 'artist'; id: number }) {
  const m = useQuery(musicQuery(kind, id)).data
  if (!m?.external_id) return null
  const entity = kind === 'track' ? 'recording' : 'artist'
  return (
    <KVList
      items={[
        m.name && { label: 'Known as', value: m.name },
        m.album && { label: 'Album', value: m.album },
        m.released_on && { label: 'Released', value: m.released_on },
        m.length_ms && { label: 'Length', value: `${Math.floor(m.length_ms / 60_000)}:${String(Math.round((m.length_ms % 60_000) / 1000)).padStart(2, '0')}` },
        m.country && { label: 'Country', value: m.country },
        m.isrc && { label: 'ISRC', value: m.isrc, mono: true },
        {
          label: 'Source',
          value: (
            <a href={`https://musicbrainz.org/${entity}/${m.external_id}`} target="_blank" rel="noreferrer" className="text-accent-fg hover:underline">
              MusicBrainz, {Math.round(m.confidence * 100)}% sure
            </a>
          ),
        },
      ]}
    />
  )
}

export const FirstLast = ({ first, last }: { first?: string; last?: string }) => (
  <KVList
    items={[
      { label: 'First played', value: <RelativeTime value={first} /> },
      { label: 'Last played', value: <RelativeTime value={last} /> },
    ]}
  />
)
