import * as React from 'react'
import { Button, Card, Dialog, Field, HStack, IconButton, Input, NativeSelect, Notice, NumberInput, Segmented, SwitchRow, Text, holdIncomplete } from '@aurimasniekis/ts-x-ui'
import { ApiError, errorMessage, useAppMutation } from '@aurimasniekis/ts-x-ui/api'
import { MultiSelect, TagsInput } from '@aurimasniekis/ts-x-ui/inputs'
import { UnsavedChangesGuard } from '@aurimasniekis/ts-x-ui/navigation'
import { useCan } from '@aurimasniekis/ts-x-ui/permissions'
import { BellRing, Plus, Trash2 } from 'lucide-react'
import { api, queryClient, type Schemas } from '@/api'
import { AiringRow, ChannelFilter, Rows, TrackName } from './broadcast'
import { Conflict, isConflict, useOpened } from './opened'
import type { Watchlist, WatchCondition, WatchRule } from './queries'
import { dayClock, useZone } from './time'
import { Toggle } from './toggle'
import { categoryOptions, fields, opNames, weekdayOptions, type Field as RuleField, type Op } from './watchlist'

const leads = [
  { value: '0', label: 'When it starts' },
  { value: '10', label: '10 minutes before' },
  { value: '30', label: '30 minutes before' },
  { value: '60', label: 'An hour before' },
  { value: '1440', label: 'A day before' },
]

/** WatchlistDialog makes or changes a watchlist, and tries its rule on what is known. */
export function WatchlistDialog({ watchlist: w, start, etag, onClose, onSaved }: { watchlist?: Watchlist; start?: { name: string; rule: WatchRule }; etag?: string; onClose: () => void; onSaved?: (w: Watchlist) => void }) {
  const [name, setName] = React.useState(w?.name ?? start?.name ?? '')
  const [enabled, setEnabled] = React.useState(w?.enabled ?? true)
  const [rule, setRule] = React.useState<WatchRule>(w?.rule ?? start?.rule ?? { target: 'television', match: 'all', conditions: [{ field: 'title', op: 'contains', values: [] }], channels: [], lead_minutes: [30] })
  const [touched, setTouched] = React.useState(false)
  const form = React.useRef<HTMLFormElement>(null)
  const nameInput = React.useRef<HTMLInputElement>(null)
  const sentFrom = React.useRef<Element | null>(null)
  const change = (patch: Partial<WatchRule>) => {
    setTouched(true)
    setRule((r) => ({ ...r, ...patch }))
  }
  const conditions = rule.conditions ?? []
  const setCondition = (i: number, c: WatchCondition) => change({ conditions: conditions.map((old, n) => (n === i ? c : old)) })
  const offered = (Object.keys(fields) as RuleField[]).filter((f) => fields[f].targets.includes(rule.target))
  const save = useAppMutation({
    mutationFn: (body: Schemas['WatchInput']) => (w ? api.put('/watchlists/{id}', { path: { id: w.id }, body, ifMatch: etag }) : api.post('/watchlists', { body })),
    success: (saved: Watchlist) => `${saved.name} was saved.`,
    invalidate: [['watchlists']],
    silentErrors: true,
    // Opening it again must find their version, also without live updates.
    onError: (e) => {
      if (isConflict(e)) void queryClient.invalidateQueries({ queryKey: ['watchlists'] })
      // As the library's forms do: the refused field takes the focus, unless the reader went on. After its message is drawn.
      // The send button loses the focus to the body while it is busy.
      const at = document.activeElement
      if (e instanceof ApiError && e.fieldErrors().name && (at === sentFrom.current || at === document.body)) requestAnimationFrame(() => nameInput.current?.focus())
    },
    onSuccess: (saved: Watchlist) => {
      onSaved?.(saved)
      onClose()
    },
  })
  const attempt = useAppMutation({ mutationFn: (r: WatchRule) => api.post('/watchlists/try', { body: { rule: r } }), silentErrors: true })
  const nameError = save.error instanceof ApiError ? save.error.fieldErrors().name : undefined
  const extra = (rule.lead_minutes ?? []).filter((m) => !leads.some((l) => l.value === String(m)))
  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <Dialog.Content
        size="lg"
        title={w ? `Edit ${w.name}` : 'New watchlist'}
        description="Tells you when something is scheduled or played."
        footer={
          <>
            <Button variant="ghost" onClick={onClose}>
              Cancel
            </Button>
            <Button onClick={() => holdIncomplete(form.current!) || attempt.mutate(rule)} loading={attempt.isPending}>
              Try it
            </Button>
            <Button variant="primary" type="submit" form="watchlist-form" loading={save.isPending}>
              {w ? 'Save' : 'Create'}
            </Button>
          </>
        }
      >
        <UnsavedChangesGuard when={touched && !save.isPending && !save.isSuccess} />
        <form
          id="watchlist-form"
          ref={form}
          // So that a partly filled number says so at its field, not in the browser's bubble.
          noValidate
          className="flex flex-col gap-(--space-form)"
          onSubmit={(e) => {
            e.preventDefault()
            if (holdIncomplete(e.currentTarget) || !e.currentTarget.reportValidity()) return
            sentFrom.current = document.activeElement
            save.mutate({ name, enabled, rule, slug: w?.slug })
          }}
          // A reader who types after a send has gone on, also in the field it was sent from.
          onInput={() => (sentFrom.current = null)}
        >
          {isConflict(save.error) ? <Conflict what="watchlist" /> : save.error && !nameError && <Notice tone="danger">{errorMessage(save.error)}</Notice>}
          <Field label="Name" required error={nameError}>
            {(p) => (
              <Input
                {...p}
                ref={nameInput}
                value={name}
                maxLength={100}
                onChange={(e) => {
                  setTouched(true)
                  setName(e.target.value)
                  // What was said of the name was about the old one.
                  if (nameError) save.reset()
                }}
              />
            )}
          </Field>
          <Segmented
            label="What it looks at"
            value={rule.target}
            onValueChange={(target) => change({ target, channels: [], conditions: [target === 'radio' ? { field: 'artist', op: 'is', values: [] } : { field: 'title', op: 'contains', values: [] }] })}
            options={[
              { value: 'television', label: 'Television' },
              { value: 'radio', label: 'Radio' },
            ]}
          />
          <fieldset className="flex flex-col gap-3">
            <legend className="mb-2 text-section text-primary">Conditions</legend>
            {conditions.length > 1 && (
              <Segmented
                label="How conditions combine"
                size="sm"
                value={rule.match ?? 'all'}
                onValueChange={(match) => change({ match })}
                options={[
                  { value: 'all', label: 'All of them' },
                  { value: 'any', label: 'Any of them' },
                ]}
              />
            )}
            {conditions.map((c, i) => (
              <Condition key={i} n={i + 1} value={c} offered={offered} onChange={(v) => setCondition(i, v)} onRemove={conditions.length > 1 ? () => change({ conditions: conditions.filter((_, n) => n !== i) }) : undefined} />
            ))}
            <div>
              <Button size="sm" onClick={() => change({ conditions: [...conditions, { field: offered[0]!, op: fields[offered[0]!].ops[0], values: [] }] })}>
                <Plus aria-hidden="true" /> Add a condition
              </Button>
            </div>
          </fieldset>
          <Field label="Channels" hint="None chosen: all of them.">
            <ChannelFilter key={rule.target} type={rule.target} value={rule.channels ?? []} onChange={(channels) => change({ channels })} />
          </Field>
          {rule.target === 'television' && (
            <Field label="Remind" hint="A reminder moves with the programme when its time changes.">
              {(p) => (
                <MultiSelect
                  {...p}
                  placeholder="No reminder"
                  options={[...leads, ...extra.map((m) => ({ value: String(m), label: `${m} minutes before` }))]}
                  value={(rule.lead_minutes ?? []).map(String)}
                  onValueChange={(v) => change({ lead_minutes: v.map(Number).sort((a, b) => a - b) })}
                />
              )}
            </Field>
          )}
          <Field label="Stay quiet for" hint="After a match, about the same programme or track. Empty: tell every time.">
            {(p) => <NumberInput {...p} integer min={0} unit="minutes" value={rule.cooldown_minutes || undefined} onValueChange={(v) => change({ cooldown_minutes: v ?? 0 })} className="max-w-48" />}
          </Field>
          <SwitchRow label="Enabled" description="One that is off matches nothing." checked={enabled} onCheckedChange={(v) => (setTouched(true), setEnabled(v))} />
          {attempt.error && <Notice tone="danger">{errorMessage(attempt.error)}</Notice>}
          {attempt.data && <Trial trial={attempt.data} target={rule.target} />}
        </form>
      </Dialog.Content>
    </Dialog>
  )
}

/** WatchButton makes a watchlist for what a page shows. */
export function WatchButton({ name, target, condition }: { name: string; target: WatchRule['target']; condition: WatchCondition }) {
  const manage = useCan('watchlists:manage')
  const dialog = useOpened<true>()
  if (!manage) return null
  return (
    <>
      <Button onClick={() => dialog.open(true)}>
        <BellRing aria-hidden="true" /> Watch for it
      </Button>
      {dialog.opened && <WatchlistDialog key={dialog.opened.key} start={{ name: name.slice(0, 100), rule: { target, match: 'all', conditions: [condition], channels: [], lead_minutes: target === 'television' ? [30] : [] } }} onClose={dialog.opened.close} />}
    </>
  )
}

function Condition({ n, value: c, offered, onChange, onRemove }: { n: number; value: WatchCondition; offered: readonly RuleField[]; onChange: (c: WatchCondition) => void; onRemove?: () => void }) {
  const info = fields[c.field]
  const values = c.values ?? []
  const name = `Condition ${n}`
  return (
    <Card className="flex flex-col gap-3 p-3">
      <HStack gap={2} wrap>
        <NativeSelect aria-label={`${name}: what`} value={c.field} className="w-44" onChange={(e) => onChange({ field: e.target.value as RuleField, op: fields[e.target.value as RuleField].ops[0], values: [] })}>
          {offered.map((f) => (
            <option key={f} value={f}>
              {fields[f].label}
            </option>
          ))}
        </NativeSelect>
        {info.ops.length > 1 && (
          <NativeSelect aria-label={`${name}: how`} value={c.op ?? 'is'} className="w-32" onChange={(e) => onChange({ ...c, op: e.target.value as Op })}>
            {info.ops.map((o) => (
              <option key={o} value={o}>
                {opNames[o]}
              </option>
            ))}
          </NativeSelect>
        )}
        <Toggle label="Not" checked={c.not} onChange={(not) => onChange({ ...c, not })} />
        {onRemove && <IconButton label={`Remove condition ${n}`} icon={<Trash2 />} variant="ghost" size="icon-sm" onClick={onRemove} className="ml-auto" />}
      </HStack>
      {info.input === 'texts' && <TagsInput aria-label={`${name}: values`} placeholder={info.hint ?? 'Any of these; Enter adds one'} value={values} separators=";" onValueChange={(v) => onChange({ ...c, values: v })} />}
      {info.input === 'number' && <NumberInput aria-label={`${name}: value`} className="max-w-32" step={c.field === 'rating' ? 0.1 : 1} value={values[0] ? Number(values[0]) : undefined} onValueChange={(v) => onChange({ ...c, values: v === undefined ? [] : [String(v)] })} />}
      {(info.input === 'category' || info.input === 'weekday') && <MultiSelect aria-label={`${name}: values`} placeholder="Any of these" options={info.input === 'category' ? categoryOptions : weekdayOptions} value={values} onValueChange={(v) => onChange({ ...c, values: v })} />}
    </Card>
  )
}

function Trial({ trial: t, target }: { trial: Schemas['WatchTrial']; target: WatchRule['target'] }) {
  const zone = useZone()
  return (
    <section aria-label="Result of the trial" className="flex flex-col gap-2" aria-live="polite">
      <Notice tone={t.matched ? 'success' : 'neutral'}>
        {t.matched} of {t.considered} {target === 'television' ? 'upcoming broadcasts' : 'recent plays'} fit.
        {t.pending_metadata > 0 && ` ${t.pending_metadata} are decided once their metadata is there.`}
        {t.insufficient_information > 0 && ` ${t.insufficient_information} have too little information to tell.`}
      </Notice>
      {!!t.airings?.length && (
        <Rows label="Broadcasts that fit">
          {t.airings.map((a) => (
            <AiringRow key={a.id} airing={a} day />
          ))}
        </Rows>
      )}
      {!!t.playbacks?.length && (
        <Rows label="Plays that fit">
          {t.playbacks.map((p) => (
            <div key={p.id} className="flex items-center gap-3 px-4 py-2">
              <TrackName track={p.track} />
              <Text size="meta" tone="muted" as="span" className="ml-auto shrink-0">
                {dayClock(p.started_at, zone)}
              </Text>
            </div>
          ))}
        </Rows>
      )}
    </section>
  )
}
