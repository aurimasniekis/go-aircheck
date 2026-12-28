import { Badge, Button, Card, KVList, RelativeTime, Text } from '@aurimasniekis/ts-x-ui'
import { cursorPaging, flatPages, LoadMore, QueryBoundary } from '@aurimasniekis/ts-x-ui/api'
import { DetailLayout, Page } from '@aurimasniekis/ts-x-ui/layouts'
import { useCan } from '@aurimasniekis/ts-x-ui/permissions'
import { useInfiniteQuery, useQuery } from '@tanstack/react-query'
import { createFileRoute } from '@tanstack/react-router'
import { api } from '@/api'
import { useOpened } from '@/shared/opened'
import { watchlistQuery, watchMatchesQuery, type Watchlist } from '@/shared/queries'
import { minutesText } from '@/shared/time'
import { Matches } from '@/shared/watch-match'
import { conditionText } from '@/shared/watchlist'
import { useDeleteWatchlist } from '@/shared/watchlist-actions'
import { WatchlistDialog } from '@/shared/watchlist-dialog'

export const Route = createFileRoute('/_app/watchlists/$id')({ component: WatchlistPage })

function WatchlistPage() {
  const { id } = Route.useParams()
  const navigate = Route.useNavigate()
  const manage = useCan('watchlists:manage')
  const q = useQuery(watchlistQuery(id))
  const upcoming = useQuery(watchMatchesQuery({ watchlist: id, upcoming: true, limit: 50 }))
  const all = useInfiniteQuery({ queryKey: ['watchlists', 'matches', id, 'all'], queryFn: ({ pageParam, signal }) => api.get('/watchlist-matches', { query: { watchlist: id, limit: 50, cursor: pageParam }, signal }), ...cursorPaging })
  const editing = useOpened<{ watchlist: Watchlist; etag?: string }>()
  const remove = useDeleteWatchlist()
  return (
    <QueryBoundary query={q} title="The watchlist could not be loaded">
      {({ data: w, etag }) => (
        <DetailLayout
          header={
            <Page.Header
              title={w.name}
              breadcrumbs={[{ label: 'Watchlists', to: '/watchlists' }, { label: w.name }]}
              back={{ to: '/watchlists', label: 'Watchlists' }}
              eyebrow={!w.enabled && <Badge>Off</Badge>}
              actions={
                manage && (
                  <>
                    <Button onClick={() => editing.open({ watchlist: w, etag })}>Edit</Button>
                    <Button variant="danger" onClick={() => void remove(w).then((gone) => void (gone && navigate({ to: '/watchlists' })))}>
                      Delete
                    </Button>
                  </>
                )
              }
            />
          }
          aside={
            <Card title="Rule">
              <ul className="mb-3 flex list-disc flex-col gap-1 pl-4 text-body text-secondary">{w.rule.conditions?.map((c, i) => <li key={i}>{conditionText(c)}</li>)}</ul>
              <KVList
                items={[
                  (w.rule.conditions?.length ?? 0) > 1 && { label: 'Must hold', value: w.rule.match === 'any' ? 'Any of these' : 'All of these' },
                  { label: 'Channels', value: w.rule.channels?.length ? w.rule.channels.join(', ') : 'All' },
                  w.rule.target === 'television' && { label: 'Reminders', value: w.rule.lead_minutes?.length ? w.rule.lead_minutes.map((m) => (m ? `${minutesText(m)} before` : 'at the start')).join(', ') : 'None' },
                  !!w.rule.cooldown_minutes && { label: 'Quiet for', value: minutesText(w.rule.cooldown_minutes) },
                  { label: 'Changed', value: <RelativeTime value={w.updated_at} /> },
                ]}
              />
            </Card>
          }
        >
          <div className="flex flex-col gap-(--space-form)">
          {w.rule.target === 'television' && (
            <Page.Section title="Coming up">
              <QueryBoundary query={upcoming} title="The matches could not be loaded" isEmpty={(d) => !d.items?.length} empty={<Text tone="muted">Nothing that is scheduled fits.</Text>}>
                {(d) => <Matches items={d.items ?? []} list={false} label="Coming up" />}
              </QueryBoundary>
            </Page.Section>
          )}
          <Page.Section title="Everything it found">
            <QueryBoundary query={all} title="The matches could not be loaded" isEmpty={(d) => !flatPages(d)?.length} empty={<Text tone="muted">Nothing yet. Only what is collected from now on counts, not the history.</Text>}>
              {(d) => (
                <div className="flex flex-col gap-4">
                  <Matches items={flatPages(d) ?? []} list={false} label="Everything it found" />
                  <LoadMore query={all} />
                </div>
              )}
            </QueryBoundary>
          </Page.Section>
          {editing.opened && <WatchlistDialog key={editing.opened.key} {...editing.opened.value} onClose={editing.opened.close} />}
          </div>
        </DetailLayout>
      )}
    </QueryBoundary>
  )
}
