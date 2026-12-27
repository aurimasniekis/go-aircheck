import * as React from 'react'
import { Badge, cn, Tooltip } from '@aurimasniekis/ts-x-ui'
import { NavLink } from '@aurimasniekis/ts-x-ui/navigation'
import { Clapperboard, ExternalLink, Star, Tv } from 'lucide-react'
import type { Airing, Media, MediaRef, Rating } from './queries'

const proxied = (url: string) => `/api/v1/artwork?url=${encodeURIComponent(url)}`

/** Artwork is a picture from a provider, through the server's cache. Without one, or when it fails, `fallback` stands in. */
export function Artwork({ url, alt = '', className, fallback }: { url?: string; alt?: string; className?: string; fallback?: React.ReactNode }) {
  const [failed, setFailed] = React.useState<string>()
  const box = cn('overflow-hidden bg-surface-hover', className)
  if (!url || failed === url)
    return (
      <span role={alt ? 'img' : undefined} aria-label={alt || undefined} aria-hidden={alt ? undefined : true} className={cn(box, 'grid place-items-center text-muted')}>
        {fallback}
      </span>
    )
  return <img src={proxied(url)} alt={alt} loading="lazy" decoding="async" onError={() => setFailed(url)} className={cn(box, 'object-cover')} />
}

export function Poster({ media, className }: { media: Pick<MediaRef, 'kind' | 'poster_url'>; className?: string }) {
  const Icon = media.kind === 'series' ? Tv : Clapperboard
  return <Artwork url={media.poster_url} className={cn('aspect-2/3 rounded-md', className)} fallback={<Icon className="size-1/4 min-h-4 min-w-4" strokeWidth={1.5} />} />
}

const sources: Record<string, string> = { tmdb: 'TMDB', tvdb: 'TheTVDB', imdb: 'IMDb' }
export const sourceName = (id: string) => sources[id] ?? id

/** RatingMark names whose rating it is: scales and voters differ. */
export function RatingMark({ rating, className }: { rating?: Rating; className?: string }) {
  if (!rating) return null
  const text = rating.value.toFixed(1)
  return (
    <Tooltip content={`${text} of ${rating.scale} on ${sourceName(rating.source)}${rating.votes ? `, ${rating.votes.toLocaleString('en-GB')} votes` : ''}`}>
      <span className={cn('inline-flex shrink-0 items-center gap-1 text-meta tabular-nums text-secondary', className)}>
        <Star aria-hidden="true" className="size-3 fill-current text-warning" />
        <span className="sr-only">Rating on {sourceName(rating.source)}: </span>
        {text}
      </span>
    </Tooltip>
  )
}

export const kindName = (kind: string) => (kind === 'series' ? 'Series' : 'Film')

/** pages are the addresses of a title in other databases, by the database of its number. */
export const pages: Record<string, (m: Pick<Media, 'kind'>, id: string) => string> = {
  tmdb: (m, id) => `https://www.themoviedb.org/${m.kind === 'series' ? 'tv' : 'movie'}/${id}`,
  imdb: (_, id) => `https://www.imdb.com/title/${id}`,
  tvdb: (m, id) => `https://thetvdb.com/dereferrer/${m.kind === 'series' ? 'series' : 'movie'}/${id}`,
}

// Numbers come from providers. Anything else would make a link to somewhere else.
const imdbNumber = /^tt[0-9]+$/

/** ImdbLink goes to the title on IMDb. Without its number there is none. */
export function ImdbLink({ media }: { media?: Pick<Media, 'kind' | 'title' | 'external_ids'> }) {
  const number = media?.external_ids?.find((x) => x.namespace === 'imdb' && imdbNumber.test(x.value))
  if (!media || !number) return null
  return (
    <a
      href={pages.imdb!(media, number.value)}
      target="_blank"
      rel="noreferrer"
      aria-label={`${media.title} on IMDb (opens in a new tab)`}
      className="inline-flex min-h-6 shrink-0 items-center gap-1 text-meta text-accent-fg underline"
    >
      {sourceName('imdb')}
      <ExternalLink aria-hidden="true" className="size-3" />
    </a>
  )
}

export const matchStates: Record<Airing['match'], { label: string; tone: React.ComponentProps<typeof Badge>['tone']; about: string }> = {
  automatic: { label: 'Matched', tone: 'success', about: 'Found automatically, with enough evidence.' },
  manual: { label: 'Chosen', tone: 'accent', about: 'A person chose this.' },
  ambiguous: { label: 'Needs a look', tone: 'warning', about: 'Several titles fit, or none fits well enough.' },
  pending: { label: 'Waiting', tone: 'neutral', about: 'Not looked up yet.' },
  unmatched: { label: 'Not found', tone: 'neutral', about: 'No provider knows it. Local programmes often have no entry.' },
  rejected: { label: 'Refused', tone: 'neutral', about: 'A person refused what was found.' },
  ignored: { label: 'Ignored', tone: 'neutral', about: 'It is not looked up.' },
  failed: { label: 'Failed', tone: 'danger', about: 'The provider could not be asked. It is tried again.' },
}
export const MatchBadge = ({ state }: { state: Airing['match'] }) => <Badge tone={matchStates[state].tone}>{matchStates[state].label}</Badge>

/** PosterCard is one film or series of a grid. */
export function PosterCard({ media, children }: { media: MediaRef; children?: React.ReactNode }) {
  return (
    <NavLink to={`/discover/${media.id}`} className="group flex min-w-0 flex-col gap-2 rounded-lg">
      <Poster media={media} className="w-full transition-opacity group-hover:opacity-85" />
      <span className="flex min-w-0 flex-col gap-0.5">
        <span className="line-clamp-2 text-item text-primary">{media.title}</span>
        <span className="flex items-center gap-2 text-meta text-muted">
          {media.year ? <span>{media.year}</span> : null}
          <span>{kindName(media.kind)}</span>
          <RatingMark rating={media.rating} />
        </span>
        {children}
      </span>
    </NavLink>
  )
}
