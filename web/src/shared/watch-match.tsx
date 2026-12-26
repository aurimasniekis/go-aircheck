import { Badge, RelativeTime } from '@aurimasniekis/ts-x-ui'
import { NavLink } from '@aurimasniekis/ts-x-ui/navigation'
import type { Schemas } from '@/api'
import { ChannelMark, Cover, Rows } from './broadcast'
import { Poster } from './media'
import { dayClock, minutesText, useZone } from './time'

type Match = Schemas['WatchMatch']
const states: Record<Match['state'], { label: string; tone: 'success' | 'neutral' | 'warning' }> = {
  matched: { label: 'Fits', tone: 'success' },
  pending_metadata: { label: 'Waits for metadata', tone: 'neutral' },
  withdrawn: { label: 'No longer', tone: 'warning' },
}

/** Matches are what watchlists found. */
export function Matches({ items, list = true, label = 'Matches' }: { items: readonly Match[]; list?: boolean; label?: string }) {
  const zone = useZone()
  return (
    <Rows label={label}>
      {items.map((m) => {
        const a = m.airing
        const p = m.playback
        const next = m.reminders?.find((r) => r.state === 'waiting')
        return (
          <div key={m.id} className="flex items-center gap-3 px-4 py-2.5">
            {a?.media ? <Poster media={a.media} className="w-8 shrink-0 rounded-sm" /> : a ? <ChannelMark channel={a.channel} /> : p && <Cover playback={p} className="size-8" />}
            <span className="flex min-w-0 flex-1 flex-col">
              <NavLink to={a ? `/guide/airing/${a.id}` : `/radio/tracks/${p?.track.id}`} className="truncate text-item leading-6 text-primary hover:underline">
                {a?.title ?? [p?.track.artist?.name, p?.track.title].filter(Boolean).join(' – ')}
              </NavLink>
              <span className="truncate text-meta text-muted">
                {a && `${dayClock(a.start_at, zone)} · ${a.channel.name}`}
                {p && `${dayClock(p.started_at, zone)} · ${p.channel.name}`}
                {list && (
                  <>
                    {' · '}
                    <NavLink to={`/watchlists/${m.watchlist.id}`} className="underline">
                      {m.watchlist.name}
                    </NavLink>
                  </>
                )}
              </span>
            </span>
            {next && (
              <span className="shrink-0 text-meta text-secondary max-sm:hidden">
                Reminder {next.lead_minutes ? `${minutesText(next.lead_minutes)} before` : 'at the start'}, <RelativeTime value={next.due_at} />
              </span>
            )}
            {m.state !== 'matched' && <Badge tone={states[m.state].tone}>{states[m.state].label}</Badge>}
          </div>
        )
      })}
    </Rows>
  )
}
