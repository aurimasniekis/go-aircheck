import * as React from 'react'
import { Badge, Button, Card, Chip, Collapsible, Dialog, EmptyState, KVList, RelativeTime, Text } from '@aurimasniekis/ts-x-ui'
import { QueryBoundary, useAppMutation } from '@aurimasniekis/ts-x-ui/api'
import { serverSubmit, useAppForm } from '@aurimasniekis/ts-x-ui/forms'
import { DetailLayout, Page } from '@aurimasniekis/ts-x-ui/layouts'
import { NavLink } from '@aurimasniekis/ts-x-ui/navigation'
import { useCan } from '@aurimasniekis/ts-x-ui/permissions'
import { useQuery } from '@tanstack/react-query'
import { createFileRoute } from '@tanstack/react-router'
import { UserRound } from 'lucide-react'
import { api, queryClient, type Schemas } from '@/api'
import { AiringRow, Rows, useNow } from '@/shared/broadcast'
import { Artwork, ImdbLink, kindName, pages, Poster, RatingMark, sourceName } from '@/shared/media'
import { Conflict, isConflict, useOpened } from '@/shared/opened'
import { airingsQuery, mediaQuery, seasonQuery, type Media } from '@/shared/queries'
import { minutesText } from '@/shared/time'
import { WatchButton } from '@/shared/watchlist-dialog'
import { Credits } from '@/shared/credits'

export const Route = createFileRoute('/_app/discover/$id')({ component: MediaPage })

function MediaPage() {
  const id = Number(Route.useParams().id)
  const correct = useCan('metadata:correct')
  const now = useNow(10 * 60_000)
  const minute = new Date(Math.floor(now / 600_000) * 600_000).toISOString()
  const q = useQuery(mediaQuery(id))
  const next = useQuery(airingsQuery({ media_id: id, from: minute, limit: 20 }))
  const past = useQuery(airingsQuery({ media_id: id, to: minute, order: 'latest', limit: 20 }))
  const editing = useOpened<{ media: Media; etag?: string }>()
  const refresh = useAppMutation({ mutationFn: () => api.post('/media/{id}/refresh', { path: { id } }), success: 'It is fetched again shortly.' })
  return (
    <QueryBoundary query={q} title="The title could not be loaded">
      {({ data: m, etag }) => {
        const cast = m.credits?.filter((c) => c.role === 'actor') ?? []
        const crew = m.credits?.filter((c) => c.role !== 'actor') ?? []
        const by = (role: string) => crew.filter((c) => c.role === role)
        // IMDb has its link at the top of the page.
        const elsewhere = m.external_ids?.filter((x) => pages[x.namespace] && x.namespace !== 'imdb') ?? []
        return (
          <DetailLayout
            header={
              <Page.Header
                title={m.title}
                breadcrumbs={[{ label: 'Discover', to: '/discover' }, { label: m.title }]}
                back={{ to: '/discover', label: 'Discover' }}
                description={m.tagline}
                eyebrow={
                  // On a phone the buttons are right above: the link keeps clear of them.
                  <span className="flex flex-wrap items-center gap-2 max-md:has-[a]:pt-2">
                    {[kindName(m.kind), m.year, m.runtime_minutes && minutesText(m.runtime_minutes), m.original_title !== m.title && m.original_title].filter(Boolean).join(' · ')}
                    <RatingMark rating={m.rating} />
                    <ImdbLink media={m} />
                    {m.certification && <Badge>{m.certification}</Badge>}
                    {m.anime && <Badge tone="info">Anime</Badge>}
                  </span>
                }
                actions={
                  <>
                    <WatchButton name={m.title} target="television" condition={{ field: 'media', op: 'is', values: [String(id)] }} />
                    {correct && (
                    <>
                      <Button onClick={() => refresh.mutate()} loading={refresh.isPending}>
                        Fetch again
                      </Button>
                      <Button onClick={() => editing.open({ media: m, etag })}>Correct</Button>
                    </>
                    )}
                  </>
                }
              />
            }
            aside={
              <>
                <Poster media={m} className="w-full max-w-60" />
                <Card title="Facts">
                  <KVList
                    items={[
                      ...(m.ratings ?? []).map((r) => ({ key: r.source, label: `Rating on ${sourceName(r.source)}`, value: `${r.value.toFixed(1)} of ${r.scale}${r.votes ? ` (${r.votes.toLocaleString('en-GB')})` : ''}` })),
                      m.released_on && { label: m.kind === 'series' ? 'First shown' : 'Released', value: m.released_on },
                      m.status && { label: 'State', value: m.status },
                      m.countries?.length && { label: 'Country', value: m.countries.join(', ') },
                      m.original_language && { label: 'Language', value: m.original_language },
                      m.companies?.length && { label: 'Made by', value: m.companies.slice(0, 3).join(', ') },
                      { label: 'Fetched', value: <RelativeTime value={m.refreshed_at} /> },
                      { label: 'Source', value: sourceName(m.provider) },
                    ]}
                  />
                </Card>
                {!!elsewhere.length && (
                  <Card title="Elsewhere">
                    <ul className="flex flex-wrap gap-2">
                      {elsewhere.map((x) => (
                        <li key={`${x.namespace} ${x.entity} ${x.value}`}>
                          <Button asChild size="sm">
                            <a href={pages[x.namespace]!(m, x.value)} target="_blank" rel="noreferrer">
                              {sourceName(x.namespace)}
                            </a>
                          </Button>
                        </li>
                      ))}
                    </ul>
                  </Card>
                )}
              </>
            }
          >
            <div className="flex flex-col gap-(--space-form)">
            <div className="flex flex-col gap-3">
              <Text tone={m.overview ? 'secondary' : 'muted'}>{m.overview || 'No description is known.'}</Text>
              <span className="flex flex-wrap gap-1.5">
                {m.genres?.map((g) => (
                  <NavLink key={g} to={`/discover?genre=${encodeURIComponent(g)}`}>
                    <Chip>{g}</Chip>
                  </NavLink>
                ))}
              </span>
              <KVList
                items={(['creator', 'director', 'writer'] as const).map(
                  (role) =>
                    by(role).length > 0 && {
                      label: { creator: 'Created by', director: 'Directed by', writer: 'Written by' }[role],
                      value: by(role)
                        .slice(0, 4)
                        .map((c, i) => (
                          <React.Fragment key={c.person_id}>
                            {i > 0 && ', '}
                            <NavLink to={`/discover/people/${c.person_id}`} className="underline">
                              {c.name}
                            </NavLink>
                          </React.Fragment>
                        )),
                    },
                )}
              />
            </div>
            <Page.Section title="On next">
              <Times query={next} none="No broadcast is scheduled." />
            </Page.Section>
            {!!cast.length && (
              <Page.Section title="Cast">
                <ul className="grid gap-2 sm:grid-cols-2">
                  {cast.slice(0, 12).map((c) => (
                    <li key={`${c.person_id} ${c.character}`}>
                      <NavLink to={`/discover/people/${c.person_id}`} className="flex items-center gap-3 rounded-md p-1 hover:bg-surface-hover">
                        <Artwork url={c.image_url} className="size-10 shrink-0 rounded-full" fallback={<UserRound className="size-5" />} />
                        <span className="flex min-w-0 flex-col">
                          <span className="truncate text-item text-primary">{c.name}</span>
                          <span className="truncate text-meta text-muted">{c.character}</span>
                        </span>
                      </NavLink>
                    </li>
                  ))}
                </ul>
              </Page.Section>
            )}
            {m.kind === 'series' && !!m.seasons?.length && (
              <Page.Section title="Seasons">
                <div className="flex flex-col divide-y divide-subtle rounded-lg border border-subtle bg-surface px-4">
                  {m.seasons.map((s) => (
                    <Season key={s.number} media={m.id} season={s} />
                  ))}
                </div>
              </Page.Section>
            )}
            <Page.Section title="Was on">
              <Times query={past} none="It was not on while AirCheck was collecting." />
            </Page.Section>
            <Credits of="movies" />
            {editing.opened && <CorrectDialog key={editing.opened.key} {...editing.opened.value} onClose={editing.opened.close} />}
            </div>
          </DetailLayout>
        )
      }}
    </QueryBoundary>
  )
}

function Times({ query, none }: { query: React.ComponentProps<typeof QueryBoundary<{ items: Schemas['GuideAiring'][] | null }>>['query']; none: string }) {
  return (
    <QueryBoundary query={query} title="The broadcasts could not be loaded" isEmpty={(d) => !d.items?.length} empty={<Text tone="muted">{none}</Text>}>
      {({ items }) => (
        <Rows label="Broadcasts">
          {items?.map((a) => (
            <AiringRow key={a.id} airing={a} day />
          ))}
        </Rows>
      )}
    </QueryBoundary>
  )
}

function Season({ media, season: s }: { media: number; season: Schemas['MediaSeason'] }) {
  const [open, setOpen] = React.useState(false)
  const q = useQuery({ ...seasonQuery(media, s.number), enabled: open, refetchInterval: (r) => (r.state.data?.ready === false ? 3000 : false) })
  return (
    <Collapsible open={open} onOpenChange={setOpen} className="py-2" title={[s.name || `Season ${s.number}`, s.episodes && `${s.episodes} episodes`, s.air_date?.slice(0, 4)].filter(Boolean).join(' · ')}>
      {open && (
        <QueryBoundary query={q} title="The episodes could not be loaded">
          {(d) =>
            !d.ready ? (
              <Text tone="muted">The episodes are being fetched.</Text>
            ) : d.items?.length ? (
              <ol className="flex flex-col gap-1.5">
                {d.items.map((e) => (
                  <li key={e.number} className="flex gap-3 text-meta">
                    <span className="w-8 shrink-0 text-right tabular-nums text-muted">{e.number}</span>
                    <span className="flex-1 text-secondary">{e.title || 'Untitled'}</span>
                    {e.airings > 0 && <span className="text-accent-fg">On {e.airings === 1 ? 'once' : `${e.airings} times`}</span>}
                    <span className="tabular-nums text-muted">{e.air_date}</span>
                  </li>
                ))}
              </ol>
            ) : (
              <EmptyState title="No episodes are known" />
            )
          }
        </QueryBoundary>
      )}
    </Collapsible>
  )
}

/** CorrectDialog overrides single fields. They stay when the provider is asked again. */
function CorrectDialog({ media: m, etag, onClose }: { media: Media; etag?: string; onClose: () => void }) {
  type Values = { title: string; year: number | undefined; overview: string; poster_url: string }
  const save = useAppMutation({
    mutationFn: (v: Values) => api.put('/media/{id}', { path: { id: m.id }, body: { title: v.title || undefined, year: v.year, overview: v.overview || undefined, poster_url: v.poster_url || undefined }, ifMatch: etag }),
    success: 'Your correction was saved.',
    invalidate: [['media'], ['schedule']],
    silentErrors: true,
    // Opening it again must find their version, also without live updates.
    onError: (e) => void (isConflict(e) && queryClient.invalidateQueries({ queryKey: ['media'] })),
  })
  const o = m.overrides
  const form = useAppForm({
    defaultValues: { title: o.title ?? '', year: o.year, overview: o.overview ?? '', poster_url: o.poster_url ?? '' } as Values,
    ...serverSubmit(async (v: Values) => {
      await save.mutateAsync(v)
      onClose()
    }, ['title', 'year', 'overview', 'poster_url']),
  })
  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <Dialog.Content
        title={`Correct ${m.title}`}
        description="An empty field shows what the provider says. Your corrections stay when it is asked again."
        footer={
          <form.AppForm>
            <Button variant="ghost" onClick={onClose}>
              Cancel
            </Button>
            <form.SubmitButton form="correct-form">Save</form.SubmitButton>
          </form.AppForm>
        }
      >
        <form.AppForm>
          <form.FormRoot id="correct-form">
            {isConflict(save.error) ? <Conflict what="title" /> : <form.FormErrors />}
            <form.AppField name="title">{(f) => <f.TextField label="Title" placeholder={m.title} maxLength={300} />}</form.AppField>
            <form.AppField name="year">{(f) => <f.NumberField label="Year" integer placeholder={String(m.year ?? '')} />}</form.AppField>
            <form.AppField name="overview">{(f) => <f.TextareaField label="Description" maxLength={5000} />}</form.AppField>
            <form.AppField name="poster_url">{(f) => <f.URLField label="Poster" hint="An address on image.tmdb.org, artworks.thetvdb.com or the Cover Art Archive" />}</form.AppField>
          </form.FormRoot>
        </form.AppForm>
      </Dialog.Content>
    </Dialog>
  )
}
