import { Badge, Button, Card, Collapsible, KVList, RelativeTime, Text, Timeline } from '@aurimasniekis/ts-x-ui'
import { QueryBoundary } from '@aurimasniekis/ts-x-ui/api'
import { DetailLayout, Page } from '@aurimasniekis/ts-x-ui/layouts'
import { NavLink } from '@aurimasniekis/ts-x-ui/navigation'
import { useCan } from '@aurimasniekis/ts-x-ui/permissions'
import { useQuery } from '@tanstack/react-query'
import { createFileRoute } from '@tanstack/react-router'
import { AiringMarks, AiringRow, categoryName, ChannelMark, episodeText, OnAir, Rows, useNow } from '@/shared/broadcast'
import { changeItems } from '@/shared/changes'
import { MatchDialog } from '@/shared/match-dialog'
import { ImdbLink, MatchBadge, matchStates, Poster, RatingMark } from '@/shared/media'
import { useOpened } from '@/shared/opened'
import { airingQuery, mediaQuery } from '@/shared/queries'
import { clock, dayClock, lengthOf, minutesText, useZone } from '@/shared/time'
import { Credits } from '@/shared/credits'

export const Route = createFileRoute('/_app/guide/airing/$id')({ component: AiringPage })

function AiringPage() {
  const id = Number(Route.useParams().id)
  const zone = useZone()
  const now = useNow()
  const correct = useCan('metadata:correct')
  const matching = useOpened<{ listing: number; airing: number }>()
  const q = useQuery(airingQuery(id))
  return (
    <QueryBoundary query={q} title="The programme could not be loaded">
      {(a) => {
        const on = Date.parse(a.start_at) <= now && Date.parse(a.end_at) > now && !a.removed
        const over = Date.parse(a.end_at) <= now
        return (
          <DetailLayout
            header={
              <Page.Header
                title={a.title}
                breadcrumbs={[{ label: 'Guide', to: '/guide' }, { label: a.title }]}
                back={{ to: '/guide', label: 'Guide' }}
                eyebrow={
                  <span className="flex flex-wrap items-center gap-2">
                    <ChannelMark channel={a.channel} className="size-6" /> {a.channel.name} · {dayClock(a.start_at, zone)}–{clock(a.end_at, zone)}
                    <AiringMarks airing={a} />
                    {a.repeat && <Badge>Repeat</Badge>}
                  </span>
                }
              />
            }
            aside={
              <>
                {a.media && (
                  <Card className="flex gap-3 p-4">
                    <Poster media={a.media} className="w-20 shrink-0" />
                    <span className="flex min-w-0 flex-col items-start gap-1">
                      <NavLink to={`/discover/${a.media.id}`} className="text-item text-primary hover:underline">
                        {a.media.title}
                      </NavLink>
                      <span className="text-meta text-muted">{[a.media.original_title !== a.media.title && a.media.original_title, a.media.year].filter(Boolean).join(' · ')}</span>
                      {/* One line with the rating: the number comes later, and nothing below moves. */}
                      <span className="flex min-h-6 items-center gap-3 empty:hidden">
                        <RatingMark rating={a.media.rating} />
                        <MatchedImdbLink media={a.media.id} />
                      </span>
                    </span>
                  </Card>
                )}
                <Card
                  title="Which film or series"
                  footer={
                    correct && (
                      <Button size="sm" onClick={() => matching.open({ listing: a.listing_id, airing: a.id })}>
                        {a.media ? 'Correct it' : 'Look at it'}
                      </Button>
                    )
                  }
                >
                  <span className="flex flex-col items-start gap-2">
                    <MatchBadge state={a.match} />
                    <Text size="meta" tone="muted">
                      {matchStates[a.match].about}
                    </Text>
                  </span>
                </Card>
                <Card title="Where this comes from">
                  <KVList
                    items={[
                      { label: 'First seen', value: <RelativeTime value={a.first_seen_at} /> },
                      { label: 'Last confirmed', value: <RelativeTime value={a.last_seen_at} /> },
                      { label: 'Changes', value: a.revision },
                      a.url && {
                        label: 'Source',
                        value: (
                          <a href={a.url} target="_blank" rel="noreferrer" className="text-accent-fg hover:underline">
                            Open
                          </a>
                        ),
                      },
                    ]}
                  />
                </Card>
              </>
            }
          >
            <div className="flex flex-col gap-(--space-form)">
            <Card className="flex flex-col gap-4 p-4">
              {on && <OnAir airing={a} now={now} />}
              {over && (
                <Text size="meta" tone="muted">
                  This is what was scheduled. Whether it was broadcast exactly so is not known.
                </Text>
              )}
              <Text tone={a.description ? 'secondary' : 'muted'} className="whitespace-pre-wrap">
                {a.description || 'The channel gave no description.'}
              </Text>
              <KVList
                items={[
                  { label: 'Kind', value: [categoryName(a.category), a.genre].filter(Boolean).join(', ') },
                  { label: 'Length', value: minutesText(lengthOf(a)) },
                  episodeText(a) && { label: 'Episode', value: [episodeText(a), a.episode_name].filter(Boolean).join(', ') },
                  a.source_title && a.source_title !== a.title && { label: 'Title of the channel', value: a.source_title },
                  a.year && { label: 'Year', value: a.year },
                  a.age_rating && { label: 'Age', value: a.age_rating },
                  a.countries?.length && { label: 'Country', value: a.countries.join(', ') },
                  a.directors?.length && { label: 'Director', value: a.directors.join(', ') },
                  a.actors?.length && { label: 'Cast', value: a.actors.join(', ') },
                ]}
              />
            </Card>
            {!!a.others?.length && (
              <Page.Section title="Other times">
                <Rows label="Other times">
                  {a.others.map((o) => (
                    <AiringRow key={o.id} airing={o} day />
                  ))}
                </Rows>
              </Page.Section>
            )}
            {!!a.revisions?.length && (
              <Collapsible title={`Changes of the schedule (${a.revisions.length})`}>
                <Timeline items={changeItems(a.revisions, zone)} />
              </Collapsible>
            )}
            <Credits of="program_schedule" />
            {matching.opened && <MatchDialog key={matching.opened.key} {...matching.opened.value} onClose={matching.opened.close} />}
            </div>
          </DetailLayout>
        )
      }}
    </QueryBoundary>
  )
}

/** The programme only names its title; the title's numbers are asked for apart. */
function MatchedImdbLink({ media }: { media: number }) {
  const q = useQuery(mediaQuery(media))
  return <ImdbLink media={q.data?.data} />
}
