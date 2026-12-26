import * as React from 'react'
import { Badge, Chip, cn, tintFor, toneDot, Tooltip } from '@aurimasniekis/ts-x-ui'
import { NavLink } from '@aurimasniekis/ts-x-ui/navigation'
import { MultiSelect } from '@aurimasniekis/ts-x-ui/inputs'
import { useQuery } from '@tanstack/react-query'
import { AudioLines, Mic, Music2 } from 'lucide-react'
import { Artwork, MatchBadge, Poster, RatingMark } from './media'
import { channelsQuery, type Airing, type ChannelRef, type Playback, type State } from './queries'
import { clock, dayClock, lengthOf, minutesText, useZone } from './time'

export const categories = [
  { value: 'movie', label: 'Films' },
  { value: 'series', label: 'Series' },
  { value: 'news', label: 'News' },
  { value: 'sports', label: 'Sports' },
  { value: 'documentary', label: 'Documentaries' },
  { value: 'entertainment', label: 'Entertainment' },
  { value: 'music', label: 'Music' },
  { value: 'children', label: 'Children' },
  { value: 'unknown', label: 'Other' },
] as const
export const categoryValues = categories.map((c) => c.value)
export const categoryName = (id: string) => categories.find((c) => c.value === id)?.label ?? (id === 'off_air' ? 'Off air' : id)

const states: Record<State, { label: string; tone: React.ComponentProps<typeof Badge>['tone']; about: string }> = {
  off: { label: 'Off', tone: 'neutral', about: 'Nothing is collected. The history stays.' },
  waiting: { label: 'Waiting', tone: 'neutral', about: 'Not asked yet.' },
  current: { label: 'Current', tone: 'success', about: 'The last answer is recent.' },
  stale: { label: 'Out of date', tone: 'warning', about: 'The last answer is older than it should be.' },
  failing: { label: 'Failing', tone: 'danger', about: 'The provider does not answer. It is asked again.' },
}
/** StateBadge says whether what is shown of a channel can be trusted to be current. */
export const StateBadge = ({ state, error }: { state: State; error?: string }) => (
  <Tooltip content={error || states[state].about}>
    <Badge tone={states[state].tone}>{states[state].label}</Badge>
  </Tooltip>
)

/** ChannelMark is a channel's logo, or its first letters on its colour. */
export function ChannelMark({ channel, className }: { channel: Pick<ChannelRef, 'name' | 'logo_url'>; className?: string }) {
  const letters = channel.name.replace(/[^\p{L}\p{N} ]/gu, '').split(' ').filter(Boolean).map((w) => w[0]).join('').slice(0, 3).toUpperCase()
  return (
    <Artwork
      url={channel.logo_url}
      className={cn('size-8 shrink-0 rounded-md', className)}
      fallback={
        <span className="flex flex-col items-center gap-0.5 text-micro font-semibold text-secondary">
          {letters}
          <span className={cn('h-0.5 w-3 rounded-full', toneDot[tintFor(channel.name)])} />
        </span>
      }
    />
  )
}

export const episodeText = (a: Pick<Airing, 'season' | 'episode'>) => (a.season && a.episode ? `S${a.season} E${a.episode}` : a.episode ? `Episode ${a.episode}` : a.season ? `Season ${a.season}` : '')

export function AiringMarks({ airing: a }: { airing: Airing }) {
  return (
    <>
      {a.live && <Badge tone="danger">Live</Badge>}
      {a.premiere && <Badge tone="accent">Premiere</Badge>}
      {a.removed && <Badge tone="warning">Taken off</Badge>}
    </>
  )
}

/** OnAir is how far a programme is, by the schedule. */
export function OnAir({ airing: a, now }: { airing: Airing; now: number }) {
  const start = Date.parse(a.start_at)
  const share = Math.min(1, Math.max(0, (now - start) / (Date.parse(a.end_at) - start)))
  return (
    <span className="flex items-center gap-2 text-meta text-muted">
      <span aria-hidden="true" className="h-1 min-w-12 flex-1 overflow-hidden rounded-full bg-surface-hover">
        <span className="block h-full rounded-full bg-accent-solid" style={{ width: `${share * 100}%` }} />
      </span>
      <span className="shrink-0 tabular-nums">{minutesText(Math.max(0, (Date.parse(a.end_at) - now) / 60_000))} left</span>
    </span>
  )
}

/** AiringRow is one programme in a list: when, where, what. */
export function AiringRow({ airing: a, day, channel = true }: { airing: Airing; day?: boolean; channel?: boolean }) {
  const zone = useZone()
  const facts = [channel && a.channel.name, episodeText(a), a.media?.year ?? a.year, a.genre, minutesText(lengthOf(a))].filter(Boolean)
  return (
    <NavLink to={`/guide/airing/${a.id}`} className="flex min-w-0 items-center gap-3 px-4 py-2.5 hover:bg-surface-hover">
      <span className={cn('shrink-0 text-meta tabular-nums text-secondary', day ? 'w-28' : 'w-11')}>{day ? dayClock(a.start_at, zone) : clock(a.start_at, zone)}</span>
      {a.media ? <Poster media={a.media} className="w-8 shrink-0 rounded-sm" /> : channel ? <ChannelMark channel={a.channel} /> : null}
      <span className="flex min-w-0 flex-1 flex-col gap-0.5">
        <span className="flex min-w-0 items-center gap-2">
          <span className={cn('truncate text-item text-primary', a.removed && 'line-through')}>{a.title}</span>
          <AiringMarks airing={a} />
        </span>
        <span className="truncate text-meta text-muted">{facts.join(' · ')}</span>
      </span>
      <RatingMark rating={a.media?.rating} />
      {(a.match === 'ambiguous' || a.match === 'failed') && <span className="max-sm:hidden"><MatchBadge state={a.match} /></span>}
    </NavLink>
  )
}

export function Rows({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <ul aria-label={label} className="divide-y divide-subtle overflow-hidden rounded-lg border border-subtle bg-surface">
      {React.Children.map(children, (c) => c && <li>{c}</li>)}
    </ul>
  )
}

export function Cover({ playback: p, className }: { playback: Pick<Playback, 'track'>; className?: string }) {
  const Icon = p.track.kind === 'segment' ? Mic : Music2
  return <Artwork url={p.track.artwork_url} className={cn('size-10 shrink-0 rounded-md', className)} fallback={<Icon className="size-2/5" strokeWidth={1.5} />} />
}

export function TrackName({ track: t }: { track: Playback['track'] }) {
  return (
    <span className="flex min-w-0 flex-col">
      <NavLink to={`/radio/tracks/${t.id}`} className="truncate text-item leading-6 text-primary hover:underline">
        {t.title}
      </NavLink>
      {t.artist ? (
        <NavLink to={`/radio/artists/${t.artist.id}`} className="truncate text-meta leading-6 text-muted hover:underline">
          {t.artist.name}
        </NavLink>
      ) : (
        <span className="text-meta text-muted">{t.kind === 'segment' ? 'Not music' : 'Unknown artist'}</span>
      )}
    </span>
  )
}

/** Uncertain marks what was seen, but may have started or ended elsewhen. */
export const Uncertain = ({ playback: p }: { playback: Playback }) =>
  p.uncertain ? (
    <Tooltip content={p.reason === 'continuity_gap' ? 'Collection was interrupted just before: it may have been a second play.' : 'The station did not report the start: this is when it was first seen.'}>
      <Chip tone="warning" icon={AudioLines}>
        About
      </Chip>
    </Tooltip>
  ) : null

/** ChannelFilter chooses channels by slug. */
export function ChannelFilter({ type, value, onChange, className }: { type?: 'radio' | 'television'; value: readonly string[]; onChange: (slugs: string[]) => void; className?: string }) {
  const q = useQuery(channelsQuery({ type }))
  const options = React.useMemo(() => (q.data?.items ?? []).filter((c) => c.enabled || c.state.first_success_at || value.includes(c.slug)).map((c) => ({ value: c.slug, label: c.name, keywords: [c.slug, ...(c.tags ?? [])] })), [q.data, value])
  return <MultiSelect aria-label="Channels" placeholder={value.length ? '' : 'All channels'} options={options} value={value} onValueChange={(v) => onChange(v)} className={className} />
}

/** useNow is the present, renewed every half minute. */
export function useNow(every = 30_000) {
  const [now, setNow] = React.useState(() => Date.now())
  React.useEffect(() => {
    const t = setInterval(() => setNow(Date.now()), every)
    return () => clearInterval(t)
  }, [every])
  return now
}
