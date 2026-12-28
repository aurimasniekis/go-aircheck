import * as React from 'react'
import { cn } from '@aurimasniekis/ts-x-ui'
import { useIsMobile } from '@aurimasniekis/ts-x-ui/hooks'
import { NavLink } from '@aurimasniekis/ts-x-ui/navigation'
import { useVirtualizer } from '@tanstack/react-virtual'
import type { Schemas } from '@/api'
import { categoryName, ChannelMark, episodeText, StateBadge } from './broadcast'
import type { Airing } from './queries'
import { clock } from './time'

const HOUR = 3_600_000
const ROW = 64
const AXIS = 32

const looks: Partial<Record<Airing['category'], string>> = {
  movie: 'border-l-tint1',
  series: 'border-l-tint2',
  news: 'border-l-tint3',
  sports: 'border-l-tint4',
  documentary: 'border-l-tint5',
  children: 'border-l-tint6',
}

/**
 * Timeline is the programme guide: channels down, time across. Only the rows
 * and the hours in view are in the page, so hundreds of channels stay quick.
 * Both axes stay in place while it scrolls.
 */
export function Timeline({ rows, from, to, zone, now, scrollTo, opened }: { rows: readonly Schemas['GuideRow'][]; from: number; to: number; zone: string; now: number; /** The time shown first. */ scrollTo: number; /** The day the reader asked for. "today" stays the same one over midnight. */ opened: string }) {
  const mobile = useIsMobile()
  const side = mobile ? 88 : 200
  const hourWidth = mobile ? 180 : 240
  const x = (t: number) => ((t - from) / HOUR) * hourWidth
  const width = x(to)
  const box = React.useRef<HTMLDivElement>(null)
  const virtual = useVirtualizer({ count: rows.length, getScrollElement: () => box.current, estimateSize: () => ROW, overscan: 4, scrollMargin: 0 })
  const [view, setView] = React.useState({ left: 0, right: 3000 })

  // Whole hours, so that scrolling renders only now and then.
  const look = React.useCallback(() => {
    const e = box.current
    if (!e) return
    const left = Math.floor(e.scrollLeft / hourWidth) * hourWidth
    const right = Math.ceil((e.scrollLeft + e.clientWidth) / hourWidth) * hourWidth
    setView((v) => (v.left === left && v.right === right ? v : { left, right }))
  }, [hourWidth])

  // On opening, the grid goes to the time. Only today follows later ones, and
  // only while the grid stands where it put itself: another day, and a reader
  // who has moved the grid, are left alone.
  const placed = React.useRef({ opened: '', left: 0 })
  React.useLayoutEffect(() => {
    const e = box.current
    const key = `${opened} ${hourWidth}`
    // Compared with what was read back, which the browser may have rounded or cut off.
    if (e && (placed.current.opened !== key || (opened === 'today' && e.scrollLeft === placed.current.left))) {
      e.scrollLeft = Math.max(0, ((scrollTo - from) / HOUR) * hourWidth - hourWidth / 2)
      placed.current = { opened: key, left: e.scrollLeft }
    }
    look()
  }, [opened, scrollTo, from, hourWidth, look])

  const hours: number[] = []
  for (let t = Math.ceil(from / HOUR) * HOUR; t < to; t += HOUR / 2) if (x(t) >= view.left - hourWidth && x(t) <= view.right) hours.push(t)
  const line = now > from && now < to ? x(now) : undefined

  return (
    // A day keeps its own position. Without a name per day the router takes the
    // one of the day before along to the new address and puts it back.
    <section ref={box} onScroll={look} data-scroll-restoration-id={`timeline-${from}`} aria-label="Programme guide" className="relative h-[calc(100dvh-15rem)] min-h-80 overflow-auto rounded-lg border border-subtle bg-surface">
      <div className="relative" style={{ width: side + width, height: AXIS + virtual.getTotalSize() }}>
        <div aria-hidden="true" className="sticky top-0 z-20 border-b border-subtle bg-surface" style={{ height: AXIS }}>
          <div className="sticky left-0 z-10 h-full border-r border-subtle bg-surface" style={{ width: side }} />
          {hours.map((t) => (
            <span key={t} className="absolute top-0 flex h-full items-center border-l border-subtle pl-2 text-meta tabular-nums text-muted" style={{ left: side + x(t) }}>
              {clock(t, zone)}
            </span>
          ))}
        </div>
        {virtual.getVirtualItems().map((v) => {
          const row = rows[v.index]!
          return (
            <section key={row.channel.id} aria-label={row.channel.name} className="absolute left-0 border-b border-subtle" style={{ top: AXIS + v.start, height: ROW, width: side + width }}>
              <div className="sticky left-0 z-10 flex h-full items-center gap-2 border-r border-subtle bg-surface px-3 max-sm:px-2" style={{ width: side }}>
                <ChannelMark channel={row.channel} className="max-sm:hidden" />
                <span className="flex min-w-0 flex-col items-start gap-0.5">
                  <span className="line-clamp-2 text-meta text-primary">{row.channel.name}</span>
                  {row.status !== 'current' && <StateBadge state={row.status} />}
                </span>
              </div>
              {row.airings?.map((a) => {
                const left = Math.max(0, x(Date.parse(a.start_at)))
                const right = Math.min(width, x(Date.parse(a.end_at)))
                if (right <= view.left - hourWidth || left >= view.right + hourWidth || right <= left) return null
                const on = Date.parse(a.start_at) <= now && Date.parse(a.end_at) > now
                return (
                  <NavLink
                    key={a.id}
                    to={`/guide/airing/${a.id}`}
                    title={`${a.title}, ${clock(a.start_at, zone)}–${clock(a.end_at, zone)}`}
                    className={cn('absolute inset-y-1 flex overflow-clip rounded-sm border border-l-2 border-subtle px-2 py-1 hover:bg-surface-hover focus-visible:z-10', on ? 'bg-accent-soft' : 'bg-elevated', looks[a.category] ?? 'border-l-strong')}
                    style={{ left: side + left, width: right - left - 2 }}
                  >
                    {/* The title stays in view while a long programme scrolls out. */}
                    <span className="sticky flex min-w-0 flex-col self-center" style={{ left: side + 8 }}>
                      <span className="truncate text-meta text-primary">{a.title}</span>
                      {right - left > 60 && <span className="truncate text-micro text-secondary">{[clock(a.start_at, zone), episodeText(a), a.category !== 'unknown' && categoryName(a.category)].filter(Boolean).join(' · ')}</span>}
                    </span>
                  </NavLink>
                )
              })}
              {!row.airings?.length && (
                <span className="absolute inset-y-0 flex items-center text-meta text-muted" style={{ left: side + view.left + 16 }}>
                  No schedule for this day
                </span>
              )}
            </section>
          )
        })}
        {line !== undefined && <div aria-hidden="true" data-now className="pointer-events-none absolute z-[5] w-0.5 bg-danger" style={{ left: side + line, top: AXIS, bottom: 0 }} />}
      </div>
    </section>
  )
}
