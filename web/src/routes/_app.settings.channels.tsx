import * as React from 'react'
import { Badge, Button, Chip, cn, EmptyState, IconButton, NativeSelect, RelativeTime, tintFor } from '@aurimasniekis/ts-x-ui'
import { useAppMutation } from '@aurimasniekis/ts-x-ui/api'
import { NavLink } from '@aurimasniekis/ts-x-ui/navigation'
import { useConfirm } from '@aurimasniekis/ts-x-ui/notifications'
import { useCan } from '@aurimasniekis/ts-x-ui/permissions'
import { asOneOf, asText, searchParams } from '@aurimasniekis/ts-x-ui/router'
import { SettingsPage } from '@aurimasniekis/ts-x-ui/settings'
import { DataTable, type Column } from '@aurimasniekis/ts-x-ui/tables'
import { useQuery } from '@tanstack/react-query'
import { createFileRoute } from '@tanstack/react-router'
import { ListVideo, Star } from 'lucide-react'
import { api, queryClient, type Schemas } from '@/api'
import { ChannelDialog } from '@/shared/channel-dialog'
import { ChannelMark, StateBadge } from '@/shared/broadcast'
import { useOpened } from '@/shared/opened'
import { channelQuery, channelsQuery, type Channel } from '@/shared/queries'

const yes = ['true', 'false'] as const
export const Route = createFileRoute('/_app/settings/channels')({ validateSearch: searchParams({ q: asText, type: asOneOf(['radio', 'television']), enabled: asOneOf(yes), region: asText, tag: asText }), component: Channels })

const regionNames = new Intl.DisplayNames(['en'], { type: 'region' })
const regionName = (id: string) => {
  try {
    return regionNames.of(id.toUpperCase()) ?? id
  } catch {
    return id
  }
}
const distinct = (values: string[]) => [...new Set(values.filter(Boolean))].sort((a, b) => a.localeCompare(b))

function Channels() {
  const search = Route.useSearch()
  const navigate = Route.useNavigate()
  const manage = useCan('channels:manage')
  const mayDelete = useCan('history:delete')
  const confirm = useConfirm()
  const q = useQuery(channelsQuery({}))
  const editing = useOpened<{ channel: Channel; etag?: string }>()
  const ask = (patch: Partial<typeof search>) => void navigate({ search: (old) => ({ ...old, ...patch }), replace: true })
  const invalidate = [['channels'], ['schedule'], ['playback']]
  const bulk = useAppMutation({
    mutationFn: (body: Schemas['ChannelsBulk']) => api.post('/channels/bulk', { body }),
    success: (_: unknown, b: Schemas['ChannelsBulk']) => {
      const n = b.channels?.length ?? 0
      const what = n === 1 ? 'One channel' : `${n} channels`
      return b.enabled === true ? `${what} will be collected.` : b.enabled === false ? `${what} will not be collected any more. The history stays.` : `${what} changed.`
    },
    invalidate,
  })
  const erase = useAppMutation({ mutationFn: (c: Channel) => api.delete('/channels/{id}/history', { path: { id: c.id }, query: { confirm: c.slug } }), success: (_: unknown, c: Channel) => `The history of ${c.name} was deleted.`, invalidate })
  const change = bulk.mutate
  const all = q.data?.items ?? []
  const edit = (c: Channel) =>
    editing.load(async () => {
      const { data, etag } = await queryClient.fetchQuery({ ...channelQuery(c.id), staleTime: 0 })
      return { channel: data, etag }
    })
  const columns = React.useMemo<Column<Channel>[]>(
    () => [
      {
        id: 'name',
        header: 'Channel',
        rowHeader: true,
        sortable: true,
        cell: (c) => (
          <span className="flex min-w-0 items-center gap-3">
            <ChannelMark channel={c} />
            <span className="flex min-w-0 flex-col">
              <span className="truncate text-item text-primary">{c.name}</span>
              <span className="truncate text-meta text-muted">{[c.provider_name, c.region && regionName(c.region)].filter(Boolean).join(' · ')}</span>
            </span>
          </span>
        ),
        value: (c) => `${c.name} ${c.original_name} ${c.slug}`,
      },
      {
        id: 'favorite',
        header: <span className="sr-only">Favourite</span>,
        label: 'Favourite',
        width: '3.5rem',
        cell: (c) => (
          <IconButton
            label={c.favorite ? `${c.name} is a favourite` : `Make ${c.name} a favourite`}
            aria-pressed={c.favorite}
            icon={<Star className={cn(c.favorite && 'fill-current text-warning')} />}
            variant="ghost"
            size="icon-sm"
            disabled={!manage}
            onClick={() => change({ channels: [c.id], favorite: !c.favorite })}
          />
        ),
      },
      { id: 'type', header: 'Kind', from: 'xl', width: '7rem', sortable: true, cell: (c) => (c.type === 'radio' ? 'Radio' : 'Television') },
      {
        id: 'tags',
        header: 'Tags',
        from: 'lg',
        value: (c) => c.tags ?? [],
        filter: (c, wanted) => !!c.tags?.includes(String(wanted)),
        cell: (c) => (
          <span className="flex flex-wrap gap-1">
            {c.tags?.map((t) => (
              <Chip key={t} tone={tintFor(t)}>
                {t}
              </Chip>
            ))}
          </span>
        ),
      },
      {
        id: 'enabled',
        header: 'Collecting',
        width: '9rem',
        sortable: true,
        value: (c) => String(c.enabled),
        cell: (c) => (c.enabled ? c.available ? <StateBadge state={c.state.status} error={c.state.last_error} /> : <Badge tone="warning">Gone</Badge> : <Badge>Off</Badge>),
      },
      { id: 'last', header: 'Last answer', from: 'xl', align: 'right', width: '9rem', value: (c) => c.state.last_success_at ?? '', cell: (c) => <RelativeTime value={c.state.last_success_at} /> },
    ],
    [manage, change],
  )
  return (
    <SettingsPage title="Channels" description="Only channels that you turn on are collected. The others are just known.">
      <DataTable
        label="Channels"
        mode="client"
        columns={columns}
        rows={q.data ? all.filter((c) => !search.region || c.region === search.region) : undefined}
        rowId={(c) => c.id}
        rowLabel={(c) => c.name}
        error={q.error}
        errorTitle="The channels could not be loaded"
        onRetry={() => void q.refetch()}
        search={search.q ?? ''}
        onSearchChange={(v) => ask({ q: v || undefined })}
        filters={{ type: search.type, enabled: search.enabled, tags: search.tag }}
        onFiltersChange={(f) => ask({ type: f.type as typeof search.type, enabled: f.enabled as typeof search.enabled, tag: (f.tags as string) || undefined })}
        selectable={manage}
        defaultSort={{ id: 'enabled', desc: true }}
        rowActions={(c) => [
          manage && { label: c.enabled ? 'Stop collecting' : 'Collect', onSelect: () => change({ channels: [c.id], enabled: !c.enabled }) },
          manage && { label: 'Edit', onSelect: () => edit(c) },
          mayDelete &&
            !!c.state.first_success_at && {
              label: 'Delete its history',
              destructive: true,
              separated: true,
              disabled: c.enabled,
              onSelect: () => {
                editing.drop()
                void confirm({ title: `Delete the history of ${c.name}?`, description: 'Everything that was collected of this channel goes. It cannot be brought back.', tone: 'danger', confirmLabel: 'Delete the history', typeToConfirm: c.slug }).then((ok) => ok && erase.mutate(c))
              },
            },
        ]}
        bulkActions={({ ids, clear }) => (
          <>
            <Button size="sm" variant="primary" loading={bulk.isPending} onClick={() => bulk.mutate({ channels: [...ids], enabled: true }, { onSuccess: clear })}>
              Collect
            </Button>
            <Button size="sm" loading={bulk.isPending} onClick={() => bulk.mutate({ channels: [...ids], enabled: false }, { onSuccess: clear })}>
              Stop
            </Button>
            <Button size="sm" loading={bulk.isPending} onClick={() => bulk.mutate({ channels: [...ids], favorite: true }, { onSuccess: clear })}>
              Favourite
            </Button>
          </>
        )}
        toolbar={
          <>
            <DataTable.Search placeholder="Search channels" />
            <DataTable.Filter column="type" label="Kind" options={[{ value: 'radio', label: 'Radio' }, { value: 'television', label: 'Television' }]} />
            <DataTable.Filter column="enabled" label="Collecting" options={[{ value: 'true', label: 'Collected' }, { value: 'false', label: 'Off' }]} />
            <NativeSelect aria-label="Region" className="w-auto max-w-44" value={search.region ?? ''} onChange={(e) => ask({ region: e.target.value || undefined })}>
              <option value="">Every region</option>
              {distinct(all.map((c) => c.region)).map((r) => (
                <option key={r} value={r}>
                  {regionName(r)}
                </option>
              ))}
            </NativeSelect>
            <DataTable.Filter column="tags" label="Tag" options={distinct(all.flatMap((c) => c.tags ?? [])).map((t) => ({ value: t, label: t }))} />
          </>
        }
        empty={
          <EmptyState
            icon={ListVideo}
            title="No channels are known yet"
            description="Add a provider and let it look for channels."
            action={
              <Button asChild variant="primary">
                <NavLink to="/settings/providers">Open providers</NavLink>
              </Button>
            }
          />
        }
      />
      {editing.opened && <ChannelDialog key={editing.opened.key} {...editing.opened.value} onClose={editing.opened.close} />}
    </SettingsPage>
  )
}
