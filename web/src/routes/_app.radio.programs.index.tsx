import { EmptyState, formatCount, RelativeTime } from '@aurimasniekis/ts-x-ui'
import { ListLayout, Page } from '@aurimasniekis/ts-x-ui/layouts'
import { NavLink } from '@aurimasniekis/ts-x-ui/navigation'
import { DataTable, type Column } from '@aurimasniekis/ts-x-ui/tables'
import { useQuery } from '@tanstack/react-query'
import { createFileRoute } from '@tanstack/react-router'
import { Mic } from 'lucide-react'
import type { Schemas } from '@/api'
import { programsQuery } from '@/shared/queries'
import { programTimes } from '@/shared/program'
import { RadioTabs } from '@/shared/tabs'

type Program = Schemas['RadioProgram']

export const Route = createFileRoute('/_app/radio/programs/')({ component: Programs })

const columns: Column<Program>[] = [
  {
    id: 'name',
    header: 'Programme',
    rowHeader: true,
    sortable: true,
    cell: (p) => (
      <span className="flex min-w-0 flex-col">
        <NavLink to={`/radio/programs/${p.id}`} className="truncate text-item leading-6 text-primary hover:underline">
          {p.name}
        </NavLink>
        {p.presenter && <span className="truncate text-meta text-muted">{p.presenter}</span>}
      </span>
    ),
  },
  { id: 'channel', header: 'Station', from: 'md', sortable: true, value: (p) => p.channel.name, cell: (p) => p.channel.name },
  { id: 'times', header: 'On air', from: 'lg', cell: programTimes },
  { id: 'plays', header: 'Plays', align: 'right', width: '6rem', sortable: true, cell: (p) => formatCount(p.plays) },
  { id: 'last_at', header: 'Last heard', align: 'right', from: 'sm', width: '10rem', sortable: true, cell: (p) => <RelativeTime value={p.last_at} /> },
]

function Programs() {
  const q = useQuery(programsQuery)
  return (
    <ListLayout header={<Page.Header title="Programmes" description="What the stations call their hours." tabs={<RadioTabs />} />}>
      <DataTable
        label="Programmes"
        columns={columns}
        rows={q.data?.items ?? undefined}
        rowId={(p) => String(p.id)}
        error={q.error}
        errorTitle="The programmes could not be loaded"
        onRetry={() => void q.refetch()}
        defaultSort={{ id: 'last_at', desc: true }}
        toolbar={<DataTable.Search placeholder="Search programmes" />}
        empty={<EmptyState icon={Mic} title="No programmes yet" description="They appear here when a station names them." />}
      />
    </ListLayout>
  )
}
