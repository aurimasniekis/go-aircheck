import * as React from 'react'
import { Button, Card, DropdownMenu, EmptyState, formatCount, KVList, MetricCard, Notice, RelativeTime } from '@aurimasniekis/ts-x-ui'
import { cursorPaging, flatPages, QueryBoundary, useAppMutation } from '@aurimasniekis/ts-x-ui/api'
import { useCan } from '@aurimasniekis/ts-x-ui/permissions'
import { asOneOf, asText, searchParams } from '@aurimasniekis/ts-x-ui/router'
import { SettingsPage, SettingsSection } from '@aurimasniekis/ts-x-ui/settings'
import { DataTable, type Column } from '@aurimasniekis/ts-x-ui/tables'
import { useInfiniteQuery, useQuery } from '@tanstack/react-query'
import { createFileRoute } from '@tanstack/react-router'
import { ScanSearch } from 'lucide-react'
import { api } from '@/api'
import { MatchDialog } from '@/shared/match-dialog'
import { MatchBadge, matchStates } from '@/shared/media'
import { useOpened } from '@/shared/opened'
import { queueQuery, type Listing } from '@/shared/queries'
import { dayClock, useZone } from '@/shared/time'

const statuses = ['ambiguous', 'unmatched', 'failed', 'pending', 'automatic', 'manual', 'rejected', 'ignored'] as const
export const Route = createFileRoute('/_app/settings/metadata-matching')({ validateSearch: searchParams({ q: asText, status: asOneOf(statuses) }), component: Matching })

const work: Record<string, string> = { listing: 'Programmes to recognise', media: 'Details to fetch', season: 'Seasons to fetch', artist: 'Artists to recognise', track: 'Tracks to recognise' }

function Matching() {
  return (
    <SettingsPage title="Matching" description="Which film, series or recording a programme or track is. Your corrections are kept.">
      <Progress />
      <Programmes />
    </SettingsPage>
  )
}

function Progress() {
  const correct = useCan('metadata:correct')
  const q = useQuery(queueQuery)
  const backfill = useAppMutation({
    mutationFn: (kind: 'listing' | 'track' | 'artist') => api.post('/metadata/backfill', { body: { kind } }),
    success: (r: { queued: number }) => (r.queued ? `${r.queued} were queued. What is on soon goes first.` : 'There is nothing to look up.'),
    invalidate: [['metadata']],
  })
  return (
    <SettingsSection
      title="Progress"
      bare
      actions={
        correct && (
          <DropdownMenu>
            <DropdownMenu.Trigger asChild>
              <Button size="sm">Look up the history</Button>
            </DropdownMenu.Trigger>
            <DropdownMenu.Content>
              <DropdownMenu.Item onSelect={() => backfill.mutate('listing')}>Programmes</DropdownMenu.Item>
              <DropdownMenu.Item onSelect={() => backfill.mutate('track')}>Tracks</DropdownMenu.Item>
              <DropdownMenu.Item onSelect={() => backfill.mutate('artist')}>Artists</DropdownMenu.Item>
            </DropdownMenu.Content>
          </DropdownMenu>
        )
      }
    >
      <QueryBoundary query={q} title="The progress could not be loaded">
        {(d) => (
          <div className="flex flex-col gap-3">
            <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
              <MetricCard label="Films" value={formatCount(d.media.movie ?? 0)} />
              <MetricCard label="Series" value={formatCount(d.media.series ?? 0)} />
              <MetricCard label="Need a look" value={formatCount(d.statuses.ambiguous ?? 0)} hint="programmes" />
              <MetricCard label="Tracks known" value={formatCount(d.music.automatic ?? 0)} hint={`of ${formatCount(d.tracks)}`} />
            </div>
            {!!d.waiting?.length && (
              <Card title="Waiting">
                <KVList
                  items={d.waiting.map((w) => ({
                    key: w.kind,
                    label: work[w.kind],
                    value: (
                      <>
                        {formatCount(w.count)}
                        {Date.parse(w.next_at) > Date.now() && (
                          <>
                            , next <RelativeTime value={w.next_at} />
                          </>
                        )}
                        {w.error && ` (${w.error})`}
                      </>
                    ),
                  }))}
                />
              </Card>
            )}
            {!!d.failed?.length && (
              <Notice tone="warning" title="These could not be looked up">
                <ul>
                  {d.failed.map((f) => (
                    <li key={`${f.kind} ${f.subject}`}>
                      {f.subject}: {f.error}
                    </li>
                  ))}
                </ul>
              </Notice>
            )}
          </div>
        )}
      </QueryBoundary>
    </SettingsSection>
  )
}

function Programmes() {
  const search = Route.useSearch()
  const navigate = Route.useNavigate()
  const zone = useZone()
  const correct = useCan('metadata:correct')
  const query = { q: search.q, status: search.status, limit: 50 }
  const q = useInfiniteQuery({ queryKey: ['metadata', 'matches', query], queryFn: ({ pageParam, signal }) => api.get('/matches', { query: { ...query, cursor: pageParam }, signal }), ...cursorPaging, placeholderData: (old) => old })
  const { opened, open } = useOpened<number>()
  const ask = (patch: Partial<typeof search>) => void navigate({ search: (old) => ({ ...old, ...patch }), replace: true })
  const columns = React.useMemo<Column<Listing>[]>(
    () => [
      {
        id: 'title',
        header: 'Programme',
        rowHeader: true,
        cell: (l) => (
          <span className="flex min-w-0 flex-col">
            {correct ? (
              <button type="button" onClick={() => open(l.id)} className="truncate text-left text-item leading-6 text-primary hover:underline">
                {l.title}
              </button>
            ) : (
              <span className="truncate text-item text-primary">{l.title}</span>
            )}
            <span className="truncate text-meta text-muted">{[l.original_title !== l.title && l.original_title, l.year].filter(Boolean).join(' · ')}</span>
          </span>
        ),
      },
      { id: 'media', header: 'Recognised as', from: 'sm', cell: (l) => (l.media ? [l.media.title, l.media.year].filter(Boolean).join(', ') : '–') },
      { id: 'status', header: 'State', width: '9rem', cell: (l) => <MatchBadge state={l.status} /> },
      { id: 'next', header: 'On next', width: '11rem', from: 'lg', align: 'right', cell: (l) => (l.next_at ? dayClock(l.next_at, zone) : '–') },
    ],
    [zone, correct, open],
  )
  return (
    <SettingsSection title="Programmes" description="Films and series. News and the like are not looked up." bare>
      <DataTable
        label="Programmes"
        mode="server"
        columns={columns}
        rows={flatPages(q.data)}
        rowId={(l) => String(l.id)}
        error={q.error}
        errorTitle="The programmes could not be loaded"
        onRetry={() => void q.refetch()}
        busy={q.isPlaceholderData}
        search={search.q ?? ''}
        onSearchChange={(v) => ask({ q: v || undefined })}
        filters={{ status: search.status }}
        onFiltersChange={(f) => ask({ status: f.status as typeof search.status })}
        loadMore={q}
        toolbar={
          <>
            <DataTable.Search placeholder="Search programmes" />
            <DataTable.Filter column="status" label="State" options={statuses.map((s) => ({ value: s, label: matchStates[s].label }))} />
          </>
        }
        empty={<EmptyState icon={ScanSearch} title="No films or series yet" description="They appear once a television channel is collected." />}
      />
      {opened && <MatchDialog key={opened.key} listing={opened.value} onClose={opened.close} />}
    </SettingsSection>
  )
}
