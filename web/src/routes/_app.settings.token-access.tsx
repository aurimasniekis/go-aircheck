import * as React from 'react'
import { Button, Dialog, EmptyState, Field, NativeSelect, NumberInput } from '@aurimasniekis/ts-x-ui'
import { QueryBoundary, useAppMutation, useClient } from '@aurimasniekis/ts-x-ui/api'
import { MultiSelect } from '@aurimasniekis/ts-x-ui/inputs'
import { SettingsList, SettingsPage, SettingsRow, SettingsSection } from '@aurimasniekis/ts-x-ui/settings'
import { tokensQuery } from '@aurimasniekis/ts-x-ui/tokens'
import { useQuery } from '@tanstack/react-query'
import { createFileRoute } from '@tanstack/react-router'
import { ShieldHalf } from 'lucide-react'
import { api, type Schemas } from '@/api'
import { channelsQuery, tokenLimitsQuery } from '@/shared/queries'

type Limit = Schemas['ChannelsLimit']
export const Route = createFileRoute('/_app/settings/token-access')({ component: TokenAccess })

function TokenAccess() {
  const limits = useQuery(tokenLimitsQuery)
  const tokens = useQuery(tokensQuery(useClient()))
  const channels = useQuery(channelsQuery({}))
  const [editing, setEditing] = React.useState<Partial<Limit>>()
  const tokenName = (id: string) => tokens.data?.find((t) => t.id === id)?.name ?? id
  const channelName = (id: string) => channels.data?.items?.find((c) => c.id === id)?.name ?? id
  const save = useAppMutation({
    mutationFn: (l: Limit) => api.put('/token-limits/{token_id}', { path: { token_id: l.token_id }, body: { channels: l.channels, history_days: l.history_days } }),
    success: (_: unknown, l: Limit) => (l.channels?.length || l.history_days ? `The access of ${tokenName(l.token_id)} is limited.` : `${tokenName(l.token_id)} may read everything its permissions allow.`),
    invalidate: [['token-limits']],
    onSuccess: () => setEditing(undefined),
  })
  const add = (
    <Button size="sm" variant="primary" disabled={!tokens.data?.length} onClick={() => setEditing({})}>
      Limit a token
    </Button>
  )
  return (
    <SettingsPage title="Token access" description="A token, and so an assistant that uses it, may read every channel unless it is limited here. Its permissions are chosen when it is made.">
      <SettingsSection title="Limits" actions={add} bare>
        <QueryBoundary query={limits} title="The limits could not be loaded" isEmpty={(d) => !d.items?.length} empty={<EmptyState icon={ShieldHalf} title="No token is limited" description="Limit one to some channels, or to the last days." />}>
          {({ items }) => (
            <SettingsList label="Limits">
              {items?.map((l) => (
                <SettingsRow
                  key={l.token_id}
                  title={tokenName(l.token_id)}
                  description={[l.channels?.length ? l.channels.map(channelName).join(', ') : 'Every channel', l.history_days ? `the last ${l.history_days} days` : 'all of the history']}
                  actions={
                    <>
                      <Button size="sm" onClick={() => setEditing(l)}>
                        Edit<span className="sr-only"> the limit of {tokenName(l.token_id)}</span>
                      </Button>
                      <Button size="sm" variant="ghost" onClick={() => save.mutate({ token_id: l.token_id, channels: [], history_days: 0 })}>
                        Lift<span className="sr-only"> the limit of {tokenName(l.token_id)}</span>
                      </Button>
                    </>
                  }
                />
              ))}
            </SettingsList>
          )}
        </QueryBoundary>
      </SettingsSection>
      {editing && (
        <Dialog open onOpenChange={(open) => !open && setEditing(undefined)}>
          <Dialog.Content
            title={editing.token_id ? `Limit ${tokenName(editing.token_id)}` : 'Limit a token'}
            footer={
              <>
                <Button variant="ghost" onClick={() => setEditing(undefined)}>
                  Cancel
                </Button>
                <Button variant="primary" loading={save.isPending} onClick={() => save.mutate({ token_id: editing.token_id ?? tokens.data?.[0]?.id ?? '', channels: editing.channels ?? [], history_days: editing.history_days ?? 0 })}>
                  Save
                </Button>
              </>
            }
          >
            <div className="flex flex-col gap-(--space-form)">
              <Field label="Token">
                {(p) => (
                  <NativeSelect {...p} value={editing.token_id ?? tokens.data?.[0]?.id} onChange={(e) => setEditing({ ...editing, token_id: e.target.value })}>
                    {tokens.data?.map((t) => (
                      <option key={t.id} value={t.id}>
                        {t.name}
                      </option>
                    ))}
                  </NativeSelect>
                )}
              </Field>
              <Field label="Channels" hint="None chosen: every channel.">
                {(p) => <MultiSelect {...p} placeholder="Every channel" options={(channels.data?.items ?? []).map((c) => ({ value: c.id, label: c.name }))} value={editing.channels ?? []} onValueChange={(v) => setEditing({ ...editing, channels: v })} />}
              </Field>
              <Field label="History" hint="Empty: all of it.">
                {(p) => <NumberInput {...p} integer min={0} unit="days" value={editing.history_days || undefined} onValueChange={(v) => setEditing({ ...editing, history_days: v ?? 0 })} />}
              </Field>
            </div>
          </Dialog.Content>
        </Dialog>
      )}
    </SettingsPage>
  )
}
