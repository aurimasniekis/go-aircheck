import type * as React from 'react'
import { Button, Dialog, EmptyState, Field, holdIncomplete, NativeSelect, NumberInput } from '@aurimasniekis/ts-x-ui'
import { QueryBoundary, useAppMutation, useClient } from '@aurimasniekis/ts-x-ui/api'
import { MultiSelect } from '@aurimasniekis/ts-x-ui/inputs'
import { SettingsList, SettingsPage, SettingsRow, SettingsSection } from '@aurimasniekis/ts-x-ui/settings'
import { tokensQuery } from '@aurimasniekis/ts-x-ui/tokens'
import { useQuery } from '@tanstack/react-query'
import { createFileRoute } from '@tanstack/react-router'
import { ShieldHalf } from 'lucide-react'
import { api, type Schemas } from '@/api'
import { useOpened } from '@/shared/opened'
import { channelsQuery, tokenLimitsQuery } from '@/shared/queries'

type Limit = Schemas['ChannelsLimit']
/** What the dialog holds. `adding` offers a choice of token; an edit is bound to its own. */
type Draft = Limit & { adding?: boolean; tried?: boolean }
export const Route = createFileRoute('/_app/settings/token-access')({ component: TokenAccess })

function TokenAccess() {
  const limits = useQuery(tokenLimitsQuery)
  const tokens = useQuery(tokensQuery(useClient()))
  const channels = useQuery(channelsQuery({}))
  // A copy of the limit, or of the token a new one starts with: the lists behind the dialog may change.
  const dialog = useOpened<Draft>()
  const editing = dialog.opened?.value
  const setEditing = dialog.change
  const tokenName = (id: string) => tokens.data?.find((t) => t.id === id)?.name ?? id
  // The list holds the reader's own tokens only, so a revoked token and somebody else's look the same.
  const notOwn = (id: string) => !!tokens.data && !tokens.data.some((t) => t.id === id)
  // Unknown until both lists are there: without the limits every token would look free.
  const free = limits.data && tokens.data?.filter((t) => !limits.data.items?.some((l) => l.token_id === t.id))
  const channelName = (id: string) => channels.data?.items?.find((c) => c.id === id)?.name ?? id
  const save = useAppMutation({
    mutationFn: (l: Limit) => api.put('/token-limits/{token_id}', { path: { token_id: l.token_id }, body: { channels: l.channels, history_days: l.history_days } }),
    success: (_: unknown, l: Limit) => (l.channels?.length || l.history_days ? `The access of ${tokenName(l.token_id)} is limited.` : `${tokenName(l.token_id)} may read everything its permissions allow.`),
    invalidate: [['token-limits']],
  })
  const add = (
    <Button size="sm" variant="primary" disabled={!free?.length} onClick={() => dialog.open({ adding: true, token_id: free![0]!.id, channels: [], history_days: 0 })}>
      Limit a token
    </Button>
  )
  // The chosen token stays in the choice when it is limited or revoked meanwhile, so that
  // the dialog never shows another one than it would save.
  const taken = !!editing?.adding && !!free && !free.some((t) => t.id === editing.token_id) && !save.isPending
  const choices = [...(free ?? []), ...(taken ? [{ id: editing.token_id, name: tokenName(editing.token_id) }] : [])]
  const nothing = !!editing?.adding && !editing.channels?.length && !editing.history_days
  const submit = (e: React.FormEvent<HTMLFormElement>) => {
    e.preventDefault()
    if (!editing || taken || holdIncomplete(e.currentTarget)) return
    if (nothing) {
      const form = e.currentTarget
      // As the library's forms do: the wrong field takes the focus, after its message is drawn.
      requestAnimationFrame(() => form.querySelector<HTMLElement>('[aria-invalid="true"]')?.focus())
      return setEditing({ ...editing, tried: true })
    }
    save.mutate({ token_id: editing.token_id, channels: editing.channels ?? [], history_days: editing.history_days ?? 0 }, { onSuccess: dialog.opened!.close })
  }
  return (
    <SettingsPage title="Token access" description="A token, and so an assistant that uses it, may read every channel unless it is limited here. Its permissions are chosen when it is made.">
      <SettingsSection title="Limits" description={tokens.data?.length && free && !free.length ? 'All your tokens are limited. Edit a limit below, or make a new token under API tokens.' : undefined} actions={add} bare>
        <QueryBoundary query={limits} title="The limits could not be loaded" isEmpty={(d) => !d.items?.length} empty={<EmptyState icon={ShieldHalf} title="No token is limited" description="Limit one to some channels, or to the last days." />}>
          {({ items }) => (
            <SettingsList label="Limits">
              {items?.map((l) => (
                <SettingsRow
                  key={l.token_id}
                  title={notOwn(l.token_id) ? <span className="min-w-0 break-all">{l.token_id}</span> : tokenName(l.token_id)}
                  description={[l.channels?.length ? l.channels.map(channelName).join(', ') : 'Every channel', l.history_days ? `the last ${l.history_days} days` : 'all of the history', notOwn(l.token_id) && 'not one of your tokens: revoked, or somebody else’s']}
                  actions={
                    <>
                      <Button size="sm" onClick={() => dialog.open(l)}>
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
        <Dialog key={dialog.opened!.key} open onOpenChange={(open) => !open && dialog.opened!.close()}>
          <Dialog.Content
            title={editing.adding ? 'Limit a token' : `Limit ${tokenName(editing.token_id)}`}
            footer={
              <>
                <Button variant="ghost" onClick={dialog.opened!.close}>
                  Cancel
                </Button>
                <Button variant="primary" type="submit" form="token-limit-form" loading={save.isPending} disabled={taken}>
                  Save
                </Button>
              </>
            }
          >
            <form id="token-limit-form" noValidate className="flex flex-col gap-(--space-form)" onSubmit={submit}>
              {editing.adding ? (
                <Field label="Token" error={taken ? 'This token was limited or revoked meanwhile. Choose another, or close this and look at the list.' : undefined}>
                  {(p) => (
                    <NativeSelect {...p} value={editing.token_id} onChange={(e) => setEditing({ ...editing, token_id: e.target.value })}>
                      {choices.map((t) => (
                        <option key={t.id} value={t.id}>
                          {t.name}
                        </option>
                      ))}
                    </NativeSelect>
                  )}
                </Field>
              ) : (
                <Field label="Token" hint={notOwn(editing.token_id) ? 'Not one of your tokens: revoked, or somebody else’s.' : undefined}>
                  {(p) => (
                    <output {...p} className="text-[13px] break-all">
                      {tokenName(editing.token_id)}
                    </output>
                  )}
                </Field>
              )}
              <Field label="Channels" hint="None chosen: every channel." error={editing.tried && nothing ? 'Choose a channel here, or enter a number of days below. Without either there is no limit.' : undefined}>
                {(p) => <MultiSelect {...p} placeholder="Every channel" options={(channels.data?.items ?? []).map((c) => ({ value: c.id, label: c.name }))} value={editing.channels ?? []} onValueChange={(v) => setEditing({ ...editing, channels: v })} />}
              </Field>
              <Field label="History" hint="Empty: all of it.">
                {(p) => <NumberInput {...p} integer min={0} unit="days" value={editing.history_days || undefined} onValueChange={(v) => setEditing({ ...editing, history_days: v ?? 0 })} />}
              </Field>
            </form>
          </Dialog.Content>
        </Dialog>
      )}
    </SettingsPage>
  )
}
