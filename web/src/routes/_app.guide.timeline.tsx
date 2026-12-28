import { NativeSelect } from '@aurimasniekis/ts-x-ui'
import { QueryBoundary } from '@aurimasniekis/ts-x-ui/api'
import { ListLayout, Page } from '@aurimasniekis/ts-x-ui/layouts'
import { asOneOf, searchParams } from '@aurimasniekis/ts-x-ui/router'
import { useQuery } from '@tanstack/react-query'
import { createFileRoute } from '@tanstack/react-router'
import { categories, categoryValues, ChannelFilter, useNow } from '@/shared/broadcast'
import { DayPicker } from '@/shared/day-picker'
import { gridQuery } from '@/shared/queries'
import { asDay, asFlag, asList, joined, listOf, orNone } from '@/shared/search'
import { GuideTabs } from '@/shared/tabs'
import { addDays, dayOf, startOf, useZone } from '@/shared/time'
import { Timeline } from '@/shared/timeline'
import { Toggle } from '@/shared/toggle'
import { NoChannels } from './_app.guide.index'
import { Credits } from '@/shared/credits'

export const Route = createFileRoute('/_app/guide/timeline')({ validateSearch: searchParams({ day: asDay, channels: asList, favorites: asFlag, category: asOneOf(categoryValues) }), component: GuideTimeline })

function GuideTimeline() {
  const search = Route.useSearch()
  const navigate = Route.useNavigate()
  const zone = useZone()
  const now = useNow()
  const today = dayOf(now, zone)
  const day = search.day ?? today
  const from = startOf(day, zone)
  const to = startOf(addDays(day, 1), zone)
  const channels = listOf(search.channels)
  const q = useQuery(gridQuery({ from: from.toISOString(), to: to.toISOString(), channel: orNone(channels), favorites: search.favorites, category: search.category }))
  const ask = (patch: Partial<typeof search>) => void navigate({ search: (old) => ({ ...old, ...patch }), replace: true })
  return (
    <ListLayout
      header={<Page.Header title="Guide" description={`Times are in ${zone}.`} tabs={<GuideTabs />} />}
      toolbar={
        <>
          <DayPicker day={day} zone={zone} onChange={(d) => ask({ day: d })} />
          <ChannelFilter type="television" value={channels} onChange={(v) => ask({ channels: joined(v) })} className="min-w-48 flex-1 sm:max-w-sm" />
          <NativeSelect aria-label="Category" value={search.category ?? ''} onChange={(e) => ask({ category: (e.target.value || undefined) as typeof search.category })} className="w-40">
            <option value="">All categories</option>
            {categories.map((c) => (
              <option key={c.value} value={c.value}>
                {c.label}
              </option>
            ))}
          </NativeSelect>
          <Toggle label="Favourites" checked={search.favorites} onChange={(favorites) => ask({ favorites })} />
        </>
      }
    >
      <QueryBoundary query={q} title="The guide could not be loaded">
        {(grid) =>
          grid.rows?.length ? (
            // The evening is what people look for on another day.
            <Timeline rows={grid.rows} from={from.getTime()} to={to.getTime()} zone={zone} now={now} opened={search.day ?? 'today'} busy={q.isPlaceholderData} scrollTo={day === today ? Math.floor(now / 1_800_000) * 1_800_000 : startOf(day, zone, '19:00').getTime()} />
          ) : (
            <NoChannels filtered={channels.length > 0 || !!search.favorites} />
          )
        }
      </QueryBoundary>
      <Credits of="program_schedule" />
    </ListLayout>
  )
}
