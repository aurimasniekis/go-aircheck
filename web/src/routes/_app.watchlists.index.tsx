import { Badge, Button, EmptyState, RelativeTime } from '@aurimasniekis/ts-x-ui'
import { QueryBoundary } from '@aurimasniekis/ts-x-ui/api'
import { ListLayout, Page } from '@aurimasniekis/ts-x-ui/layouts'
import { NavLink } from '@aurimasniekis/ts-x-ui/navigation'
import { useCan } from '@aurimasniekis/ts-x-ui/permissions'
import { useQuery } from '@tanstack/react-query'
import { createFileRoute } from '@tanstack/react-router'
import { BellRing, Plus } from 'lucide-react'
import { Rows } from '@/shared/broadcast'
import { useOpened } from '@/shared/opened'
import { watchlistsQuery, watchMatchesQuery } from '@/shared/queries'
import { Matches } from '@/shared/watch-match'
import { ruleText } from '@/shared/watchlist'
import { WatchlistDialog } from '@/shared/watchlist-dialog'

export const Route = createFileRoute('/_app/watchlists/')({ component: Watchlists })

function Watchlists() {
  const manage = useCan('watchlists:manage')
  const q = useQuery(watchlistsQuery)
  const upcoming = useQuery(watchMatchesQuery({ upcoming: true, limit: 20 }))
  const creating = useOpened<true>()
  const create = manage && (
    <Button variant="primary" onClick={() => creating.open(true)}>
      <Plus aria-hidden="true" /> New watchlist
    </Button>
  )
  return (
    <ListLayout header={<Page.Header title="Watchlists" description="What you do not want to miss. Matches are published to webhooks and Pulse." actions={create} />}>
      <QueryBoundary query={q} title="The watchlists could not be loaded" isEmpty={(d) => !d.items?.length} empty={<EmptyState icon={BellRing} title="No watchlists yet" description="Follow a series, an actor, a kind of film in the evening, or a song on the radio." action={create} />}>
        {({ items }) => (
          <div className="flex flex-col gap-(--space-section)">
            <Rows label="Watchlists">
              {items?.map((w) => (
                <NavLink key={w.id} to={`/watchlists/${w.id}`} className="flex items-center gap-3 px-4 py-3 hover:bg-surface-hover">
                  <span className="flex min-w-0 flex-1 flex-col gap-0.5">
                    <span className="flex items-center gap-2 text-item text-primary">
                      <span className="truncate">{w.name}</span>
                      {!w.enabled && <Badge>Off</Badge>}
                    </span>
                    <span className="truncate text-meta text-muted">
                      {w.rule.target === 'radio' ? 'Radio' : 'Television'}: {ruleText(w.rule)}
                    </span>
                  </span>
                  <span className="flex shrink-0 flex-col items-end gap-0.5 text-meta text-secondary">
                    {w.upcoming > 0 && <span>{w.upcoming} coming up</span>}
                    {w.pending > 0 && <span className="text-muted">{w.pending} undecided</span>}
                    {w.last_match_at && (
                      <span className="text-muted">
                        <RelativeTime value={w.last_match_at} />
                      </span>
                    )}
                  </span>
                </NavLink>
              ))}
            </Rows>
            {!!upcoming.data?.items?.length && (
              <Page.Section title="Coming up">
                <Matches items={upcoming.data.items} label="Coming up" />
              </Page.Section>
            )}
          </div>
        )}
      </QueryBoundary>
      {creating.opened && <WatchlistDialog key={creating.opened.key} onClose={creating.opened.close} />}
    </ListLayout>
  )
}
