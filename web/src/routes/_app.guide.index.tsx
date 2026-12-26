import { Badge, Button, Card, EmptyState } from '@aurimasniekis/ts-x-ui'
import { QueryBoundary } from '@aurimasniekis/ts-x-ui/api'
import { ListLayout, Page } from '@aurimasniekis/ts-x-ui/layouts'
import { NavLink } from '@aurimasniekis/ts-x-ui/navigation'
import { searchParams } from '@aurimasniekis/ts-x-ui/router'
import { useQuery } from '@tanstack/react-query'
import { createFileRoute } from '@tanstack/react-router'
import { CalendarClock } from 'lucide-react'
import { AiringMarks, ChannelFilter, ChannelMark, episodeText, OnAir, StateBadge, useNow } from '@/shared/broadcast'
import { Poster, RatingMark } from '@/shared/media'
import { nowNextQuery } from '@/shared/queries'
import { asFlag, asList, joined, listOf, orNone } from '@/shared/search'
import { GuideTabs } from '@/shared/tabs'
import { clock, useZone } from '@/shared/time'
import { Toggle } from '@/shared/toggle'
import { Credits } from '@/shared/credits'

export const Route = createFileRoute('/_app/guide/')({ validateSearch: searchParams({ channels: asList, favorites: asFlag }), component: NowAndNext })

function NowAndNext() {
  const search = Route.useSearch()
  const navigate = Route.useNavigate()
  const zone = useZone()
  const now = useNow()
  const channels = listOf(search.channels)
  const q = useQuery(nowNextQuery({ channel: orNone(channels), favorites: search.favorites, next: 2 }))
  const ask = (patch: Partial<typeof search>) => void navigate({ search: (old) => ({ ...old, ...patch }), replace: true })
  return (
    <ListLayout
      header={<Page.Header title="Guide" description="What the schedules say is on. Channels sometimes differ from them." tabs={<GuideTabs />} />}
      toolbar={
        <>
          <ChannelFilter type="television" value={channels} onChange={(v) => ask({ channels: joined(v) })} className="min-w-60 flex-1 sm:max-w-md" />
          <Toggle label="Favourites" checked={search.favorites} onChange={(favorites) => ask({ favorites })} />
        </>
      }
    >
      <QueryBoundary query={q} title="The guide could not be loaded">
        {({ items }) =>
          items?.length ? (
            <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-3">
              {items.map((c) => (
                <Card key={c.channel.id} className="flex flex-col gap-3 p-4">
                  <span className="flex items-center gap-2">
                    <ChannelMark channel={c.channel} />
                    <span className="min-w-0 flex-1 truncate text-item text-primary">{c.channel.name}</span>
                    {c.status !== 'current' && <StateBadge state={c.status} />}
                  </span>
                  {c.now ? (
                    <NavLink to={`/guide/airing/${c.now.id}`} className="flex min-w-0 gap-3 rounded-md">
                      {c.now.media && <Poster media={c.now.media} className="w-14 shrink-0" />}
                      <span className="flex min-w-0 flex-1 flex-col gap-1">
                        <span className="line-clamp-2 text-item text-primary">{c.now.title}</span>
                        <span className="flex flex-wrap items-center gap-2 text-meta text-muted">
                          <span className="tabular-nums">
                            {clock(c.now.start_at, zone)}–{clock(c.now.end_at, zone)}
                          </span>
                          {episodeText(c.now)}
                          <RatingMark rating={c.now.media?.rating} />
                          <AiringMarks airing={c.now} />
                        </span>
                        <OnAir airing={c.now} now={now} />
                      </span>
                    </NavLink>
                  ) : (
                    <span className="text-meta text-muted">Nothing is scheduled now, or the schedule is not known.</span>
                  )}
                  {!!c.next?.length && (
                    <ul className="flex flex-col gap-1 border-t border-subtle pt-2" aria-label={`Next on ${c.channel.name}`}>
                      {c.next.map((a) => (
                        <li key={a.id}>
                          <NavLink to={`/guide/airing/${a.id}`} className="flex min-h-6 items-center gap-3 rounded-sm text-meta text-secondary hover:text-primary">
                            <span className="tabular-nums text-muted">{clock(a.start_at, zone)}</span>
                            <span className="truncate">{a.title}</span>
                            {a.premiere && <Badge tone="accent">Premiere</Badge>}
                          </NavLink>
                        </li>
                      ))}
                    </ul>
                  )}
                </Card>
              ))}
            </div>
          ) : (
            <NoChannels filtered={channels.length > 0 || !!search.favorites} />
          )
        }
      </QueryBoundary>
      <Credits of="program_schedule" />
    </ListLayout>
  )
}

export function NoChannels({ filtered }: { filtered: boolean }) {
  return filtered ? (
    <EmptyState icon={CalendarClock} title="No channel fits these filters" description="Choose other channels, or mark some as favourites under Settings, Channels." />
  ) : (
    <EmptyState
      icon={CalendarClock}
      title="No television channel is collected yet"
      description="Add a broadcast provider, then turn on the channels you want."
      action={
        <Button asChild variant="primary">
          <NavLink to="/settings/channels">Open channels</NavLink>
        </Button>
      }
    />
  )
}
