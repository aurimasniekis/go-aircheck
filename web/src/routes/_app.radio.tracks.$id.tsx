import { Card, formatCount, KVList, MetricCard } from '@aurimasniekis/ts-x-ui'
import { QueryBoundary } from '@aurimasniekis/ts-x-ui/api'
import { DetailLayout, Page } from '@aurimasniekis/ts-x-ui/layouts'
import { NavLink } from '@aurimasniekis/ts-x-ui/navigation'
import { useQuery } from '@tanstack/react-query'
import { createFileRoute } from '@tanstack/react-router'
import { Airplay, WhenPlayed } from '@/shared/airplay'
import { Cover } from '@/shared/broadcast'
import { FirstLast, MusicFacts, Playbacks } from '@/shared/playbacks'
import { trackQuery } from '@/shared/queries'
import { WatchButton } from '@/shared/watchlist-dialog'

export const Route = createFileRoute('/_app/radio/tracks/$id')({ component: TrackPage })

function TrackPage() {
  const id = Number(Route.useParams().id)
  const q = useQuery(trackQuery(id))
  return (
    <QueryBoundary query={q} title="The track could not be loaded">
      {(t) => (
        <DetailLayout
          header={
            <Page.Header
              title={t.title}
              breadcrumbs={[{ label: 'Tracks', to: '/radio/tracks' }, { label: t.title }]}
              back={{ to: '/radio/tracks', label: 'Tracks' }}
              actions={t.kind === 'music' && <WatchButton name={t.title} target="radio" condition={{ field: 'track', op: 'is', values: [t.title] }} />}
              eyebrow={
                t.artist ? (
                  <NavLink to={`/radio/artists/${t.artist.id}`} className="underline">
                    {t.artist.name}
                  </NavLink>
                ) : t.kind === 'segment' ? (
                  'Not music'
                ) : undefined
              }
            />
          }
          aside={
            <>
              <Cover playback={{ track: t }} className="size-auto aspect-square w-full max-w-64" />
              <MetricCard label="Plays" value={formatCount(t.plays)} hint="on every station you may see" />
              <Card title="Facts">
                {t.album && <KVList items={[{ label: 'Album', value: t.album }]} />}
                <FirstLast first={t.first_play_at} last={t.last_play_at} />
                <MusicFacts kind="track" id={id} />
              </Card>
            </>
          }
        >
          <div className="flex flex-col gap-(--space-form)">
          <Airplay filter={{ track_id: id }} />
          <WhenPlayed filter={{ track_id: id }} />
          <Page.Section title="Every time">
            <Playbacks filter={{ track_id: id, include_segments: true }} track={false} />
          </Page.Section>
          </div>
        </DetailLayout>
      )}
    </QueryBoundary>
  )
}
