import * as React from 'react'
import { cn } from '@aurimasniekis/ts-x-ui'
import { TimelineView, type TimelineEvent } from '@aurimasniekis/ts-x-ui/calendar'
import { useIsMobile } from '@aurimasniekis/ts-x-ui/hooks'
import type { Schemas } from '@/api'
import { categoryName, ChannelMark, episodeText, StateBadge } from './broadcast'
import type { Airing } from './queries'
import { clock, dayOf } from './time'

const looks: Partial<Record<Airing['category'], string>> = {
  movie: 'border-l-tint1',
  series: 'border-l-tint2',
  news: 'border-l-tint3',
  sports: 'border-l-tint4',
  documentary: 'border-l-tint5',
  children: 'border-l-tint6',
}

// The tint lets through what is under it, and the grid has lines there.
const tinted = 'bg-surface bg-linear-to-r from-accent-soft to-accent-soft'

const about = (a: Airing) => [episodeText(a), a.category !== 'unknown' && categoryName(a.category)].filter(Boolean).join(' · ')

type Props = {
  rows: readonly Schemas['GuideRow'][]
  from: number
  to: number
  zone: string
  now: number
  /** The time shown first, and on today the one that is followed. */
  scrollTo: number
  /** The day the reader asked for. "today" stays the same one over midnight. */
  opened: string
  busy?: boolean
}

/**
 * Timeline is the programme guide: channels down, time across. The library
 * draws only what is in view; this says what a channel and a programme look like.
 */
export function Timeline(props: Props) {
  // Each day is a view of its own, so none starts where another was left.
  return <Day key={props.opened} {...props} />
}

function Day({ rows, from, to, zone, now, scrollTo, opened, busy }: Props) {
  const mobile = useIsMobile()
  const channels = React.useMemo(() => new Map(rows.map((r) => [r.channel.id, r])), [rows])
  const airings = React.useMemo(() => new Map(rows.flatMap((r) => r.airings ?? []).map((a) => [String(a.id), a])), [rows])
  const lines = React.useMemo(() => rows.map((r) => ({ id: r.channel.id, title: r.channel.name, empty: 'No schedule for this day' })), [rows])
  // As text, so that the events are made anew when what is on changes and not at every tick of the clock.
  const on = [...airings].filter(([, a]) => Date.parse(a.start_at) <= now && Date.parse(a.end_at) > now).map(([id]) => id).join()
  const events = React.useMemo(() => {
    const live = new Set(on.split(','))
    return rows.flatMap((r) =>
      (r.airings ?? []).map((a): TimelineEvent => ({
        id: String(a.id),
        row: r.channel.id,
        title: a.title,
        start: a.start_at,
        end: a.end_at,
        to: `/guide/airing/${a.id}`,
        className: cn('border border-l-2 border-subtle', looks[a.category] ?? 'border-l-strong', live.has(String(a.id)) ? tinted : 'bg-elevated'),
      })),
    )
  }, [rows, on])
  const label = React.useCallback((e: TimelineEvent, own: string) => [own, about(airings.get(e.id)!)].filter(Boolean).join(', '), [airings])
  const range = React.useMemo(() => ({ from: new Date(from), to: new Date(to) }), [from, to])

  // Where a day starts: today goes with the clock until the reader moves it
  // sideways; another day opens at its time and stays. The library keeps this,
  // so that a first scroll does not draw every row again.
  const today = opened === 'today'
  const following = React.useRef(today)

  // Today becomes a new day at midnight, and the library then shows the start of
  // it to a reader who has moved the view. Such a view stays where it is.
  const box = React.useRef<HTMLDivElement>(null)
  const left = React.useRef(0)
  React.useLayoutEffect(() => {
    if (box.current && !following.current && left.current) box.current.scrollLeft = left.current
  }, [from])

  return (
    <TimelineView
      ref={box}
      label="Programme guide"
      rows={lines}
      events={events}
      range={range}
      showTime={new Date(scrollTo)}
      defaultFollow={today}
      onFollowChange={(f) => (following.current = f)}
      timeZone={zone}
      hourWidth={mobile ? 180 : 240}
      rowHeight={64}
      busy={busy}
      eventLabel={label}
      maxHeight="none"
      className="h-[calc(100dvh-15rem)] min-h-80"
      slotProps={{
        // A day keeps its own position. Without a name per day the router takes the
        // one of the day before along to the new address and puts it back.
        root: { 'data-scroll-restoration-id': `timeline-${from}`, onScroll: (e: React.UIEvent<HTMLDivElement>) => (left.current = e.currentTarget.scrollLeft) },
        now: { 'data-now': '' },
      }}
      renderRowHead={(row) => {
        const r = channels.get(row.id)!
        return (
          <span className="flex min-w-0 flex-1 items-center gap-2">
            <ChannelMark channel={r.channel} className="max-sm:hidden" />
            <span className="flex min-w-0 flex-col items-start gap-0.5">
              <span title={row.title} className="line-clamp-2 text-meta break-words text-primary">
                {row.title}
              </span>
              {r.status !== 'current' && <StateBadge state={r.status} />}
            </span>
          </span>
        )
      }}
      renderEvent={(e, own, size) => <Programme airing={airings.get(e.id)!} zone={zone} own={own} {...size} />}
    />
  )
}

function Programme({ airing: a, zone, own, width, height }: { airing: Airing; zone: string; own: React.ReactNode; width: number; height: number }) {
  // A lane of half the height has room for the title only, and a narrow box for nothing else.
  const more = height >= 40 && width > 60
  // The times of one that leaves its day need dates, so the library writes those.
  if (dayOf(a.start_at, zone) !== dayOf(Date.parse(a.end_at) - 1, zone))
    return (
      <span className="flex min-w-0 flex-col">
        {own}
        {more && about(a) && <span className="truncate text-micro text-secondary">{about(a)}</span>}
      </span>
    )
  return (
    <span className="flex min-w-0 flex-col">
      <span className="truncate text-meta text-primary">{a.title}</span>{' '}
      {more && <span className="truncate text-micro text-secondary">{[`${clock(a.start_at, zone)} – ${clock(a.end_at, zone)}`, about(a)].filter(Boolean).join(' · ')}</span>}
    </span>
  )
}
