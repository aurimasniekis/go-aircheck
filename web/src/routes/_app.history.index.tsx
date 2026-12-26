import { SearchInput } from '@aurimasniekis/ts-x-ui'
import { ListLayout, Page } from '@aurimasniekis/ts-x-ui/layouts'
import { asText, searchParams } from '@aurimasniekis/ts-x-ui/router'
import { createFileRoute } from '@tanstack/react-router'
import { ChannelFilter } from '@/shared/broadcast'
import { PeriodPicker, periodParams, rangeOf } from '@/shared/period'
import { ExportMenu, Playbacks } from '@/shared/playbacks'
import { asFlag, asList, joined, listOf, orNone } from '@/shared/search'
import { useSearchText } from '@/shared/search-text'
import { HistoryTabs } from '@/shared/tabs'
import { useZone } from '@/shared/time'
import { Toggle } from '@/shared/toggle'

export const Route = createFileRoute('/_app/history/')({ validateSearch: searchParams({ ...periodParams, q: asText, channels: asList, segments: asFlag }), component: Played })

function Played() {
  const search = Route.useSearch()
  const navigate = Route.useNavigate()
  const zone = useZone()
  const channels = listOf(search.channels)
  const ask = (patch: Partial<typeof search>) => void navigate({ search: (old) => ({ ...old, ...patch }), replace: true })
  const [text, setText] = useSearchText(search.q, (q) => ask({ q }))
  const filter = { ...rangeOf(search, zone, 'all'), channel: orNone(channels), q: search.q, include_segments: search.segments }
  return (
    <ListLayout
      header={<Page.Header title="History" description="What stations played." tabs={<HistoryTabs />} actions={<ExportMenu path="/exports/playbacks" filter={filter} />} />}
      toolbar={
        <>
          <SearchInput aria-label="Search title or artist" placeholder="Search title or artist" value={text} onValueChange={setText} className="min-w-48 flex-1 sm:max-w-xs" />
          <ChannelFilter type="radio" value={channels} onChange={(v) => ask({ channels: joined(v) })} className="min-w-48 flex-1 sm:max-w-xs" />
          <PeriodPicker value={search} onChange={ask} fallback="all" />
          <Toggle label="Also what is not music" checked={search.segments} onChange={(segments) => ask({ segments })} />
        </>
      }
    >
      <Playbacks filter={filter} />
    </ListLayout>
  )
}
