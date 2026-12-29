import * as React from 'react'
import { Button, Collapsible, Dialog, NativeSelect, Field, Notice, Text } from '@aurimasniekis/ts-x-ui'
import { useAppMutation } from '@aurimasniekis/ts-x-ui/api'
import { serverSubmit, useAppForm } from '@aurimasniekis/ts-x-ui/forms'
import { keepSecret, secretFields, type SecretValue } from '@aurimasniekis/ts-x-ui/inputs'
import { UnsavedChangesGuard } from '@aurimasniekis/ts-x-ui/navigation'
import { useStore } from '@tanstack/react-form'
import { api, type Schemas } from '@/api'
import { Conflict, isConflict } from './opened'
import type { Provider, ProviderType } from './queries'

interface Values {
  name: string
  slug: string
  endpoint: string
  secret: SecretValue
  regions: string[]
  interval_seconds: number | undefined
  enabled: boolean
}

/** ProviderDialog adds a provider of one of the types, or changes one. */
export function ProviderDialog({ types, provider: p, etag, onClose, onSaved }: { types: readonly ProviderType[]; provider?: Provider; etag?: string; onClose: () => void; onSaved?: (p: Provider) => void }) {
  const [typeID, setTypeID] = React.useState(p?.type ?? types[0]?.id ?? '')
  const type = types.find((t) => t.id === typeID)
  const save = useAppMutation({
    mutationFn: (body: Schemas['SourcesInput']) => (p ? api.put('/providers/{id}', { path: { id: p.id }, body, ifMatch: etag }) : api.post('/providers', { body })),
    success: (saved: Provider) => (p ? `${saved.name} was saved.` : `${saved.name} was added.`),
    invalidate: [['providers'], ['channels'], ['metadata']],
    silentErrors: true,
  })
  const form = useAppForm({
    defaultValues: { name: p?.name ?? '', slug: p?.slug ?? '', endpoint: p?.endpoint ?? '', secret: keepSecret, regions: p?.regions ?? [], interval_seconds: p?.interval_seconds || undefined, enabled: p?.enabled ?? true } as Values,
    ...serverSubmit(async ({ secret, interval_seconds, ...v }: Values) => {
      const saved = await save.mutateAsync({ ...v, ...secretFields('secret', secret), type: typeID, description: p?.description ?? '', interval_seconds: interval_seconds ?? 0 })
      onSaved?.(saved)
      onClose()
    }, ['name', 'slug', 'endpoint', 'secret', 'regions', 'interval_seconds']),
  })
  const dirty = useStore(form.store, (s) => !s.isDefaultValue && !s.isSubmitting && !s.isSubmitted)
  if (!type) return null
  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <Dialog.Content
        title={p ? `Edit ${p.name}` : 'Add a provider'}
        footer={
          <form.AppForm>
            <Button variant="ghost" onClick={onClose}>
              Cancel
            </Button>
            <form.SubmitButton form="provider-form">{p ? 'Save' : 'Add'}</form.SubmitButton>
          </form.AppForm>
        }
      >
        <UnsavedChangesGuard when={dirty} />
        <form.AppForm>
          <form.FormRoot id="provider-form">
            {isConflict(save.error) ? <Conflict what="provider" /> : <form.FormErrors />}
            {!p && (
              <Field label="Service">
                {(props) => (
                  <NativeSelect {...props} value={typeID} onChange={(e) => {
                    setTypeID(e.target.value)
                    // Only what was chosen: ts-x-ui 0.6.0 throws when it sends a form that was given a value for a field it never showed.
                    if (form.state.values.regions.length) form.setFieldValue('regions', [])
                  }}>
                    {types.map((t) => (
                      <option key={t.id} value={t.id}>
                        {t.name}
                      </option>
                    ))}
                  </NativeSelect>
                )}
              </Field>
            )}
            <Text tone="secondary">{type.description}</Text>
            {type.secret !== 'none' && (
              <form.AppField name="secret">{(f) => <f.SecretField label={type.secret === 'required' ? 'API key' : 'API key (optional)'} stored={!!p?.has_secret} hint={type.secret_help} autoComplete="off" />}</form.AppField>
            )}
            {!!type.regions?.length && (
              <form.AppField name="regions">
                {(f) => <f.MultiSelectField label="Regions" hint="Whose channels to look for. None chosen: every region, which is a lot of channels." placeholder="Every region" options={(type.regions ?? []).map((r) => ({ value: r.id, label: r.name, description: r.timezone }))} />}
              </form.AppField>
            )}
            <form.AppField name="enabled">{(f) => <f.SwitchField label="Enabled" hint="One that is off is not asked. What it collected stays." />}</form.AppField>
            <Collapsible title="More">
              <div className="flex flex-col gap-(--space-form) pt-2">
                <form.AppField name="name">{(f) => <f.TextField label="Name" placeholder={type.name} maxLength={100} />}</form.AppField>
                <form.AppField name="slug">{(f) => <f.TextField label="Short name" placeholder={type.id.replaceAll('_', '-')} hint="For addresses, the API and Terraform" maxLength={60} />}</form.AppField>
                <form.AppField name="endpoint">{(f) => <f.TextField label="Address" placeholder={type.default_endpoint} hint="Only when it is somewhere else than usual" inputMode="url" />}</form.AppField>
                {type.family === 'broadcast' && type.default_interval_seconds > 0 && (
                  <form.AppField name="interval_seconds">{(f) => <f.NumberField label="Ask every" unit="seconds" integer placeholder={String(type.default_interval_seconds)} hint="Asking more often than usual can get you blocked" />}</form.AppField>
                )}
              </div>
            </Collapsible>
            {type.attribution && <Notice>{type.attribution}</Notice>}
          </form.FormRoot>
        </form.AppForm>
      </Dialog.Content>
    </Dialog>
  )
}
