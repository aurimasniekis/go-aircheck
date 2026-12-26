import { Button, Card, EmptyState, Notice, Text } from '@aurimasniekis/ts-x-ui'
import { QueryBoundary } from '@aurimasniekis/ts-x-ui/api'
import { displayName, useAuth } from '@aurimasniekis/ts-x-ui/auth'
import { DashboardLayout, Page } from '@aurimasniekis/ts-x-ui/layouts'
import { NavLink } from '@aurimasniekis/ts-x-ui/navigation'
import { useCan } from '@aurimasniekis/ts-x-ui/permissions'
import { useQuery } from '@tanstack/react-query'
import { createFileRoute } from '@tanstack/react-router'
import { AudioLines } from 'lucide-react'
import { AiringRow, OnAir, Rows, useNow } from '@/shared/broadcast'
import { PosterCard } from '@/shared/media'
import { catalogQuery, channelsQuery, nowNextQuery, nowPlayingQuery, providersQuery, watchMatchesQuery } from '@/shared/queries'
import { TopList } from '@/shared/top-list'
import { dayClock, useZone } from '@/shared/time'
import { Matches } from '@/shared/watch-match'
import { NowPlayingCard } from './_app.radio.index'
import { rangeOf } from '@/shared/period'

export const Route = createFileRoute('/_app/')({ component: Home })

const more = (to: string, label: string) => (
  <Button asChild variant="ghost" size="sm">
    <NavLink to={to}>{label}</NavLink>
  </Button>
)

/** Home is what is on now, what comes tonight, and what needs attention. */
function Home() {
  const { me } = useAuth()
  const channels = useQuery(channelsQuery({ enabled: 'true' }))
  const has = (type: 'radio' | 'television') => channels.data?.items?.some((c) => c.type === type)
  return (
    <DashboardLayout header={<Page.Header title="Home" description={`Welcome, ${displayName(me)}.`} />}>
      <Trouble />
      <QueryBoundary query={channels} title="The channels could not be loaded" isEmpty={(d) => !d.items?.length} empty={<Start />}>
        {() => (
          <div className="flex min-w-0 flex-col gap-(--space-section) lg:col-span-full">
            {has('radio') && <Radio />}
            {has('television') && <OnTelevision />}
            <Upcoming />
            {has('television') && <Tonight />}
            {has('radio') && <Week />}
          </div>
        )}
      </QueryBoundary>
    </DashboardLayout>
  )
}

function Start() {
  const manage = useCan('providers:manage')
  return (
    <Card className="lg:col-span-full">
      <EmptyState
        icon={AudioLines}
        title="Nothing is collected yet"
        description={manage ? 'Add a provider of radio or television, find its channels, and turn on the ones you want.' : 'An administrator has to add a provider and turn on channels.'}
        action={
          manage && (
            <Button asChild variant="primary">
              <NavLink to="/settings/providers">Add a provider</NavLink>
            </Button>
          )
        }
      />
    </Card>
  )
}

/** Trouble names providers that do not work, for those who can do something about it. */
function Trouble() {
  const read = useCan('providers:read')
  const q = useQuery({ ...providersQuery(), enabled: read })
  const broken = (q.data?.items ?? []).filter((p) => p.enabled && ['unauthorized', 'unavailable', 'misconfigured', 'degraded'].includes(p.health.state))
  return broken.map((p) => (
    <Notice key={p.id} tone={p.health.state === 'degraded' ? 'warning' : 'danger'} className="lg:col-span-full" title={`${p.name} does not work as it should`} actions={more(p.family === 'broadcast' ? '/settings/providers' : '/settings/metadata-providers', 'Look at it')}>
      {p.health.last_error || 'Its last answers were errors.'} What was collected stays.
    </Notice>
  ))
}

function Radio() {
  const q = useQuery(nowPlayingQuery)
  if (!q.data?.items?.length) return null
  return (
    <Page.Section title="On the radio" actions={more('/radio', 'Radio')}>
      <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-3">
        {q.data.items.slice(0, 6).map((s) => (
          <NowPlayingCard key={s.channel.id} station={s} />
        ))}
      </div>
    </Page.Section>
  )
}

function OnTelevision() {
  const now = useNow()
  const favorites = useQuery(nowNextQuery({ favorites: true, next: 1 }))
  const none = favorites.data && !favorites.data.items?.length
  const all = useQuery({ ...nowNextQuery({ next: 1 }), enabled: !!none })
  const items = (none ? all : favorites).data?.items?.filter((c) => c.now).slice(0, 8)
  if (!items?.length) return null
  return (
    <Page.Section title="On television" description={none ? 'Mark channels as favourites to see those here.' : undefined} actions={more('/guide', 'Guide')}>
      <Rows label="On television">
        {items.map((c) => (
          <div key={c.channel.id} className="flex flex-col">
            <AiringRow airing={c.now!} />
            <span className="-mt-1 px-4 pb-2.5">
              <OnAir airing={c.now!} now={now} />
            </span>
          </div>
        ))}
      </Rows>
    </Page.Section>
  )
}

function Upcoming() {
  const read = useCan('watchlists:read')
  const q = useQuery({ ...watchMatchesQuery({ upcoming: true, limit: 6 }), enabled: read })
  if (!q.data?.items?.length) return null
  return (
    <Page.Section title="From your watchlists" actions={more('/watchlists', 'Watchlists')}>
      <Matches items={q.data.items} label="From your watchlists" />
    </Page.Section>
  )
}

function Tonight() {
  const zone = useZone()
  const q = useQuery(catalogQuery({ when: 'tonight', sort: 'rating', limit: 6, tz: zone }))
  if (!q.data?.items?.length) return null
  return (
    <Page.Section title="Best rated tonight" actions={more('/discover?when=tonight&sort=rating', 'Discover')}>
      <div className="grid grid-cols-2 gap-4 sm:grid-cols-3 lg:grid-cols-6">
        {q.data.items.map((m) => (
          <PosterCard key={m.id} media={m}>
            {m.next_at && (
              <Text as="span" size="meta" tone="secondary" truncate>
                {dayClock(m.next_at, zone)}
              </Text>
            )}
          </PosterCard>
        ))}
      </div>
    </Page.Section>
  )
}

function Week() {
  const zone = useZone()
  return <TopList filter={rangeOf({}, zone)} by="track" title="Most played in 7 days" limit={5} />
}
