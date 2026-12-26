import { Card, formatCount, MetricCard } from '@aurimasniekis/ts-x-ui'
import { QueryBoundary } from '@aurimasniekis/ts-x-ui/api'
import { DetailLayout, Page } from '@aurimasniekis/ts-x-ui/layouts'
import { useQuery } from '@tanstack/react-query'
import { createFileRoute } from '@tanstack/react-router'
import { Airplay, WhenPlayed } from '@/shared/airplay'
import { Cover, Rows, TrackName } from '@/shared/broadcast'
import { FirstLast, MusicFacts, Playbacks } from '@/shared/playbacks'
import { artistQuery, tracksQuery } from '@/shared/queries'
import { WatchButton } from '@/shared/watchlist-dialog'

export const Route = createFileRoute('/_app/radio/artists/$id')({ component: ArtistPage })

function ArtistPage() {
  const id = Number(Route.useParams().id)
  const q = useQuery(artistQuery(id))
  const tracks = useQuery(tracksQuery({ artist_id: id, sort: 'plays', limit: 10 }))
  return (
    <QueryBoundary query={q} title="The artist could not be loaded">
      {(a) => (
        <DetailLayout
          header={<Page.Header title={a.name} breadcrumbs={[{ label: 'Artists', to: '/radio/artists' }, { label: a.name }]} back={{ to: '/radio/artists', label: 'Artists' }} actions={<WatchButton name={a.name} target="radio" condition={{ field: 'artist', op: 'contains', values: [a.name] }} />} />}
          aside={
            <>
              <MetricCard label="Plays" value={formatCount(a.plays)} hint={a.tracks === 1 ? 'of one track' : `of ${formatCount(a.tracks)} tracks`} />
              <Card title="Facts">
                <FirstLast first={a.first_play_at} last={a.last_play_at} />
                <MusicFacts kind="artist" id={id} />
              </Card>
            </>
          }
        >
          <div className="flex flex-col gap-(--space-form)">
          <Page.Section title="Most played tracks">
            <QueryBoundary query={tracks} title="The tracks could not be loaded">
              {({ items }) => (
                <Rows label="Most played tracks">
                  {items?.map((t) => (
                    <div key={t.id} className="flex items-center gap-3 px-4 py-2.5">
                      <Cover playback={{ track: t }} className="size-8" />
                      <TrackName track={t} />
                      <span className="ml-auto shrink-0 text-meta tabular-nums text-secondary">{formatCount(t.plays)} plays</span>
                    </div>
                  ))}
                </Rows>
              )}
            </QueryBoundary>
          </Page.Section>
          <Airplay filter={{ artist_id: id }} />
          <WhenPlayed filter={{ artist_id: id }} />
          <Page.Section title="Every time">
            <Playbacks filter={{ artist_id: id }} />
          </Page.Section>
          </div>
        </DetailLayout>
      )}
    </QueryBoundary>
  )
}
