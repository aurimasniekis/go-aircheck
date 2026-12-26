import { Badge, EmptyState, formatCount } from '@aurimasniekis/ts-x-ui'
import { QueryBoundary } from '@aurimasniekis/ts-x-ui/api'
import { Page } from '@aurimasniekis/ts-x-ui/layouts'
import { NavLink } from '@aurimasniekis/ts-x-ui/navigation'
import { useQuery } from '@tanstack/react-query'
import type { Schemas } from '@/api'
import type { StatsFilter } from './airplay'
import { Cover, Rows, TrackName } from './broadcast'
import { topQuery } from './queries'
import { useZone } from './time'

type Ranked = Schemas['RadioRanked']

/** Move compares a rank with the period of the same length before. */
function Move({ item: i }: { item: Ranked }) {
  if (!i.previous_rank) return i.change.state === 'new' ? <Badge tone="accent">New</Badge> : null
  const by = i.previous_rank - i.rank
  if (by === 0) return <span className="text-meta text-muted">Same place</span>
  return <span className={by > 0 ? 'text-meta text-success-fg' : 'text-meta text-danger-fg'}>{by > 0 ? `Up ${by}` : `Down ${-by}`}</span>
}

function Name({ item: i }: { item: Ranked }) {
  if (i.track) return <TrackName track={i.track} />
  const [to, name, more] = i.artist ? [`/radio/artists/${i.artist.id}`, i.artist.name, `${i.tracks} tracks`] : [`/radio/programs/${i.program?.id}`, i.program?.name, i.program?.presenter]
  return (
    <span className="flex min-w-0 flex-col">
      <NavLink to={to} className="truncate text-item leading-6 text-primary hover:underline">
        {name}
      </NavLink>
      <span className="truncate text-meta text-muted">{more}</span>
    </span>
  )
}

/** TopList is what was played most, and how that changed. */
export function TopList({ filter, by, title, limit = 20 }: { filter: StatsFilter; by: 'track' | 'artist' | 'program'; title: string; limit?: number }) {
  const zone = useZone()
  const q = useQuery(topQuery({ ...filter, by, limit, tz: zone }))
  return (
    <Page.Section title={title}>
      <QueryBoundary query={q} title="The list could not be loaded" isEmpty={(d) => !d.items?.length} empty={<EmptyState title="Nothing was played in this time" />}>
        {({ items }) => (
          <Rows label={title}>
            {items?.map((i) => (
              <div key={i.rank} className="flex items-center gap-3 px-4 py-2">
                <span className="w-6 shrink-0 text-right text-meta tabular-nums text-muted">{i.rank}</span>
                {i.track && <Cover playback={{ track: i.track }} className="size-8" />}
                <Name item={i} />
                <span className="ml-auto flex shrink-0 flex-col items-end">
                  <span className="text-item tabular-nums text-primary">{formatCount(i.plays)}</span>
                  <Move item={i} />
                </span>
              </div>
            ))}
          </Rows>
        )}
      </QueryBoundary>
    </Page.Section>
  )
}
