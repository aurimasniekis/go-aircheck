import { Card, formatCount, KVList, MetricCard, RelativeTime } from '@aurimasniekis/ts-x-ui'
import { QueryBoundary } from '@aurimasniekis/ts-x-ui/api'
import { DetailLayout, Page } from '@aurimasniekis/ts-x-ui/layouts'
import { useQuery } from '@tanstack/react-query'
import { createFileRoute } from '@tanstack/react-router'
import { Airplay } from '@/shared/airplay'
import { Playbacks } from '@/shared/playbacks'
import { programTimes } from '@/shared/program'
import { programQuery } from '@/shared/queries'
import { TopList } from '@/shared/top-list'

export const Route = createFileRoute('/_app/radio/programs/$id')({ component: ProgramPage })

function ProgramPage() {
  const id = Number(Route.useParams().id)
  const q = useQuery(programQuery(id))
  return (
    <QueryBoundary query={q} title="The programme could not be loaded">
      {(p) => (
        <DetailLayout
          header={<Page.Header title={p.name} breadcrumbs={[{ label: 'Programmes', to: '/radio/programs' }, { label: p.name }]} back={{ to: '/radio/programs', label: 'Programmes' }} eyebrow={[p.channel.name, p.presenter].filter(Boolean).join(' · ')} />}
          aside={
            <>
              <MetricCard label="Plays" value={formatCount(p.plays)} hint={`of ${formatCount(p.tracks)} tracks`} />
              <Card title="Facts">
                <KVList
                  items={[
                    { label: 'On air', value: programTimes(p) },
                    { label: 'First heard', value: <RelativeTime value={p.first_at} /> },
                    { label: 'Last heard', value: <RelativeTime value={p.last_at} /> },
                    p.url && {
                      label: 'Page',
                      value: (
                        <a href={p.url} target="_blank" rel="noreferrer" className="text-accent-fg hover:underline">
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
          <TopList filter={{ program_id: id }} by="track" title="Most played here" limit={10} />
          <Airplay filter={{ program_id: id }} />
          <Page.Section title="Played here">
            <Playbacks filter={{ program_id: id, include_segments: true }} />
          </Page.Section>
          </div>
        </DetailLayout>
      )}
    </QueryBoundary>
  )
}
