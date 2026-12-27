import * as React from 'react'
import { Button, Card, EmptyState, Field, Notice, RelativeTime, Text } from '@aurimasniekis/ts-x-ui'
import { QueryBoundary } from '@aurimasniekis/ts-x-ui/api'
import { DateTimeInput } from '@aurimasniekis/ts-x-ui/inputs'
import { ListLayout, Page } from '@aurimasniekis/ts-x-ui/layouts'
import { NavLink } from '@aurimasniekis/ts-x-ui/navigation'
import { NativeSelect } from '@aurimasniekis/ts-x-ui'
import { useQuery } from '@tanstack/react-query'
import { createFileRoute } from '@tanstack/react-router'
import { Radio } from 'lucide-react'
import type { Schemas } from '@/api'
import { ChannelMark, Cover, StateBadge, TrackName, Uncertain } from '@/shared/broadcast'
import { Playbacks } from '@/shared/playbacks'
import { nowPlayingQuery, playbackAtQuery, type Playback } from '@/shared/queries'
import { RadioTabs } from '@/shared/tabs'
import { dayClock, useZone } from '@/shared/time'

export const Route = createFileRoute('/_app/radio/')({ component: RadioPage })

export function NowPlayingCard({ station: s }: { station: Schemas['RadioNowPlaying'] }) {
  return (
    <Card className="flex flex-col gap-3 p-4">
      <span className="flex items-center gap-2">
        <ChannelMark channel={s.channel} />
        <span className="min-w-0 flex-1 truncate text-item text-primary">{s.channel.name}</span>
        <StateBadge state={s.freshness.status} error={s.freshness.error} />
      </span>
      {s.current ? (
        <span className="flex min-w-0 items-center gap-3">
          <Cover playback={s.current} className="size-14" />
          <span className="flex min-w-0 flex-col gap-1">
            <TrackName track={s.current.track} />
            <span className="flex items-center gap-2 text-meta text-muted">
              <RelativeTime value={s.current.started_at} />
              {s.current.program && <span className="truncate">{s.current.program.name}</span>}
              <Uncertain playback={s.current} />
            </span>
          </span>
        </span>
      ) : (
        <Text size="meta" tone="muted">
          Nothing is known to be playing. The station may be talking, or does not answer.
        </Text>
      )}
      {s.previous && (
        <span className="truncate border-t border-subtle pt-2 text-meta text-muted">
          Before: {[s.previous.track.artist?.name, s.previous.track.title].filter(Boolean).join(' – ')}
        </span>
      )}
    </Card>
  )
}

function RadioPage() {
  const q = useQuery(nowPlayingQuery)
  return (
    <ListLayout header={<Page.Header title="Radio" description="What stations play now, and played before." tabs={<RadioTabs />} />}>
      <QueryBoundary
        query={q}
        title="The stations could not be loaded"
        isEmpty={(d) => !d.items?.length}
        empty={
          <EmptyState
            icon={Radio}
            title="No radio station is collected yet"
            description="Add a broadcast provider, then turn on its stations."
            action={
              <Button asChild variant="primary">
                <NavLink to="/settings/channels">Open channels</NavLink>
              </Button>
            }
          />
        }
      >
        {({ items }) => (
          <div className="flex flex-col gap-(--space-section)">
            <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-3">{items?.map((s) => <NowPlayingCard key={s.channel.id} station={s} />)}</div>
            <WhatWasIt channels={(items ?? []).map((s) => s.channel)} />
            <Page.Section
              title="Just played"
              actions={
                <Button asChild variant="ghost" size="sm">
                  <NavLink to="/history">All of the history</NavLink>
                </Button>
              }
            >
              <Playbacks filter={{}} />
            </Page.Section>
          </div>
        )}
      </QueryBoundary>
    </ListLayout>
  )
}

/** WhatWasIt answers "what was that song at ten past eight?". */
function WhatWasIt({ channels }: { channels: Schemas['ChannelsRef'][] }) {
  const zone = useZone()
  const [slug, setSlug] = React.useState(channels[0]?.slug ?? '')
  const [at, setAt] = React.useState<string>()
  const timeRef = React.useRef<HTMLInputElement>(null)
  const boxRef = React.useRef<HTMLDivElement>(null)
  const q = useQuery({ ...playbackAtQuery({ channel: slug, at: at ?? '' }), enabled: !!slug && !!at })
  // Clear empties the text too: an iPhone's own Reset leaves what was typed in
  // the field. The button goes away, so the focus moves to the box around the
  // field, not to the field: there an iPhone would likely open its picker, which
  // writes the current time.
  const clear = () => {
    setAt(undefined)
    if (timeRef.current) timeRef.current.value = ''
    boxRef.current?.focus()
  }
  return (
    <Card title="What was that song?" description="Choose the station and when you heard it.">
      <div className="flex flex-col gap-4">
        <div className="grid gap-3 sm:grid-cols-2 lg:max-w-xl">
          <Field label="Station">
            {(p) => (
              <NativeSelect {...p} value={slug} onChange={(e) => setSlug(e.target.value)}>
                {channels.map((c) => (
                  <option key={c.id} value={c.slug}>
                    {c.name}
                  </option>
                ))}
              </NativeSelect>
            )}
          </Field>
          <Field label="Time">
            {(p) => (
              <div ref={boxRef} role="group" aria-label="When you heard it" tabIndex={-1} className="flex min-w-0 items-center gap-2 rounded-md">
                <DateTimeInput {...p} ref={timeRef} className="min-w-0 flex-1" value={at} onValueChange={setAt} max={new Date().toISOString()} />
                {at && (
                  <Button size="sm" variant="ghost" className="shrink-0 max-sm:min-h-11" aria-label="Clear the time" onClick={clear}>
                    Clear
                  </Button>
                )}
              </div>
            )}
          </Field>
        </div>
        {at && (
          <QueryBoundary query={q} title="The time could not be looked up">
            {(r) => (
              <div className="flex flex-col gap-3" aria-live="polite">
                {r.certainty === 'unknown' && <Notice tone="warning">{r.gap ? 'Nothing was collected then, so what played is not known.' : 'What played then is not known.'}</Notice>}
                {r.certainty === 'likely' && <Notice>Most likely this one. The station did not report exact times then.</Notice>}
                <ol className="flex flex-col gap-2">
                  {([
                    ['Before', r.previous],
                    ['Then', r.match],
                    ['After', r.next],
                  ] as [string, Playback | undefined][]).map(
                    ([label, p]) =>
                      p && (
                        <li key={label} className={label === 'Then' ? 'flex items-center gap-3 rounded-md bg-accent-soft p-2' : 'flex items-center gap-3 p-2'}>
                          <span className="w-12 text-meta text-secondary">{label}</span>
                          <Cover playback={p} />
                          <TrackName track={p.track} />
                          <span className="ml-auto shrink-0 text-meta tabular-nums text-secondary">{dayClock(p.started_at, zone)}</span>
                        </li>
                      ),
                  )}
                </ol>
              </div>
            )}
          </QueryBoundary>
        )}
      </div>
    </Card>
  )
}
