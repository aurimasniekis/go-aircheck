import * as React from 'react'
import { Badge, Button, DropdownMenu, EmptyState, IconButton, RelativeTime, Tooltip } from '@aurimasniekis/ts-x-ui'
import { QueryBoundary, useAppMutation } from '@aurimasniekis/ts-x-ui/api'
import { useConfirm } from '@aurimasniekis/ts-x-ui/notifications'
import { useCan } from '@aurimasniekis/ts-x-ui/permissions'
import { SettingsList, SettingsRow, SettingsSection } from '@aurimasniekis/ts-x-ui/settings'
import { useQuery } from '@tanstack/react-query'
import { Antenna, Clapperboard, MoreHorizontal, Plus } from 'lucide-react'
import { api, queryClient, type Schemas } from '@/api'
import { useOpened } from './opened'
import { ProviderDialog } from './provider-dialog'
import { providersQuery, providerTypesQuery, type Provider } from './queries'

const states: Record<Schemas['SourcesHealth']['state'], { label: string; tone: React.ComponentProps<typeof Badge>['tone'] }> = {
  disabled: { label: 'Off', tone: 'neutral' },
  unchecked: { label: 'Not asked yet', tone: 'neutral' },
  online: { label: 'Works', tone: 'success' },
  degraded: { label: 'Unsteady', tone: 'warning' },
  rate_limited: { label: 'Waiting', tone: 'warning' },
  unauthorized: { label: 'Key refused', tone: 'danger' },
  misconfigured: { label: 'Set up wrong', tone: 'danger' },
  unavailable: { label: 'Not reachable', tone: 'danger' },
}

/** ProviderList is the providers of a family, with what can be done to them. */
export function ProviderList({ family }: { family: 'broadcast' | 'metadata' }) {
  const manage = useCan('providers:manage')
  const discoverable = useCan('channels:manage')
  const q = useQuery(providersQuery(family))
  const types = useQuery(providerTypesQuery)
  const offered = (types.data?.items ?? []).filter((t) => t.family === family)
  const dialog = useOpened<{ provider?: Provider; etag?: string }>()
  const confirm = useConfirm()
  const invalidate = [['providers'], ['channels']]
  const test = useAppMutation({ mutationFn: (p: Provider) => api.post('/providers/{id}/test', { path: { id: p.id } }), success: (r: Schemas['SourcesTestResult'], p: Provider) => (r.ok ? `${p.name} works. It answered in ${r.latency_ms} ms.` : `${p.name} does not work: ${r.message}`), invalidate })
  const discover = useAppMutation({
    mutationFn: (p: Provider) => api.post('/providers/{id}/discover', { path: { id: p.id } }),
    success: (d: Schemas['ChannelsDiscovery']) => `${d.found} channels were found, ${d.added?.length ?? 0} of them new. Turn on the ones you want under Channels.`,
    invalidate,
  })
  const remove = useAppMutation({ mutationFn: (p: Provider) => api.delete('/providers/{id}', { path: { id: p.id } }), success: (_: unknown, p: Provider) => `${p.name} was removed.`, invalidate })
  const ask = async (p: Provider) => {
    dialog.drop()
    if (await confirm({ title: `Remove ${p.name}?`, description: 'Its channels go with it, so this is refused while they have history. Turn the provider off instead to keep it.', tone: 'danger', confirmLabel: 'Remove' })) remove.mutate(p)
  }
  const edit = (p: Provider) =>
    dialog.load(async () => {
      const { data, etag } = await queryClient.fetchQuery({ queryKey: ['providers', 'one', p.id], queryFn: () => api.getVersioned('/providers/{id}', { path: { id: p.id } }), staleTime: 0 })
      return { provider: data, etag }
    })
  const add = manage && (
    <Button size="sm" variant="primary" disabled={!offered.length} onClick={() => dialog.open({})}>
      <Plus aria-hidden="true" /> Add a provider
    </Button>
  )
  return (
    <SettingsSection title="Providers" actions={add} bare>
      <QueryBoundary
        query={q}
        title="The providers could not be loaded"
        isEmpty={(d) => !d.items?.length}
        empty={
          <EmptyState
            icon={family === 'broadcast' ? Antenna : Clapperboard}
            title="No provider yet"
            description={family === 'broadcast' ? 'Add one, find its channels, then turn on those you want.' : 'Without one, programmes and tracks are shown as their channels describe them.'}
          />
        }
      >
        {({ items }) => (
          <SettingsList label="Providers">
            {items?.map((p) => {
              const type = types.data?.items?.find((t) => t.id === p.type)
              const busy = (test.isPending && test.variables.id === p.id) || (discover.isPending && discover.variables.id === p.id)
              const state = states[p.health.state]
              return (
                <SettingsRow
                  key={p.id}
                  title={
                    <span className="flex flex-wrap items-center gap-2">
                      {p.name}
                      <Tooltip content={p.health.last_error || 'By its last answers'}>
                        <Badge tone={state.tone}>{state.label}</Badge>
                      </Tooltip>
                    </span>
                  }
                  description={[
                    type && type.name !== p.name && type.name,
                    p.regions?.length ? (type?.regions ?? []).filter((r) => p.regions?.includes(r.id)).map((r) => r.name).join(', ') : undefined,
                    p.health.last_success_at && (
                      <>
                        answered <RelativeTime value={p.health.last_success_at} />
                      </>
                    ),
                    p.health.state !== 'online' && p.health.last_error,
                    type?.secret === 'optional' && !p.has_secret && 'without a key',
                  ]}
                  actions={
                    manage && (
                      <>
                        {family === 'broadcast' && discoverable && p.enabled && (
                          <Button size="sm" loading={busy} onClick={() => discover.mutate(p)}>
                            Find channels
                          </Button>
                        )}
                        <DropdownMenu>
                          <DropdownMenu.Trigger asChild>
                            <IconButton label={`Actions for ${p.name}`} icon={<MoreHorizontal />} variant="ghost" size="icon-sm" />
                          </DropdownMenu.Trigger>
                          <DropdownMenu.Content>
                            <DropdownMenu.Item onSelect={() => test.mutate(p)}>Test the connection</DropdownMenu.Item>
                            <DropdownMenu.Item onSelect={() => edit(p)}>Edit</DropdownMenu.Item>
                            <DropdownMenu.Separator />
                            <DropdownMenu.Item destructive onSelect={() => void ask(p)}>
                              Remove
                            </DropdownMenu.Item>
                          </DropdownMenu.Content>
                        </DropdownMenu>
                      </>
                    )
                  }
                />
              )
            })}
          </SettingsList>
        )}
      </QueryBoundary>
      {dialog.opened && <ProviderDialog key={dialog.opened.key} {...dialog.opened.value} types={dialog.opened.value.provider ? (types.data?.items ?? []) : offered} onClose={dialog.opened.close} />}
    </SettingsSection>
  )
}
