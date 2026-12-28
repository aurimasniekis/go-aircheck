import { Button, Dialog } from '@aurimasniekis/ts-x-ui'
import { useAppMutation } from '@aurimasniekis/ts-x-ui/api'
import { serverSubmit, useAppForm } from '@aurimasniekis/ts-x-ui/forms'
import { UnsavedChangesGuard } from '@aurimasniekis/ts-x-ui/navigation'
import { useStore } from '@tanstack/react-form'
import { api, type Schemas } from '@/api'
import { Conflict, isConflict } from './opened'
import type { Channel } from './queries'

const names = ['name', 'slug', 'tags', 'timezone', 'logo_url', 'enabled', 'favorite', 'enrich', 'publish'] as const
type Values = Pick<Channel, 'name' | 'slug' | 'timezone' | 'logo_url' | 'enabled' | 'favorite' | 'enrich' | 'publish'> & { tags: string[] }

/** ChannelDialog changes how a channel is shown and collected. */
export function ChannelDialog({ channel: c, etag, onClose }: { channel: Channel; etag?: string; onClose: () => void }) {
  const save = useAppMutation({
    mutationFn: (v: Values) => {
      const body: Schemas['ChannelsInput'] = { ...v, timezone: v.timezone ?? '', category: c.category, country: c.country, description: c.description, language: c.language, position: c.position, website: c.website }
      return api.put('/channels/{id}', { path: { id: c.id }, body, ifMatch: etag })
    },
    success: (saved: Channel) => `${saved.name} was saved.`,
    invalidate: [['channels'], ['schedule'], ['playback']],
    silentErrors: true,
  })
  const form = useAppForm({
    defaultValues: { name: c.name, slug: c.slug, tags: c.tags ?? [], timezone: c.timezone, logo_url: c.logo_url, enabled: c.enabled, favorite: c.favorite, enrich: c.enrich, publish: c.publish } as Values,
    ...serverSubmit(async (v: Values) => {
      await save.mutateAsync(v)
      onClose()
    }, names),
  })
  const dirty = useStore(form.store, (s) => !s.isDefaultValue && !s.isSubmitting && !s.isSubmitted)
  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <Dialog.Content
        title={`Edit ${c.name}`}
        description={`${c.provider_name} calls it ${c.original_name}.`}
        footer={
          <form.AppForm>
            <Button variant="ghost" onClick={onClose}>
              Cancel
            </Button>
            <form.SubmitButton form="channel-form">Save</form.SubmitButton>
          </form.AppForm>
        }
      >
        <UnsavedChangesGuard when={dirty} />
        <form.AppForm>
          <form.FormRoot id="channel-form">
            {isConflict(save.error) ? <Conflict what="channel" /> : <form.FormErrors />}
            <form.AppField name="enabled">{(f) => <f.SwitchField label="Collect it" hint="Turned off, its history stays." />}</form.AppField>
            <form.AppField name="favorite">{(f) => <f.SwitchField label="Favourite" hint="Shown first, and announced when programmes start." />}</form.AppField>
            <form.AppField name="name">{(f) => <f.TextField label="Name" placeholder={c.original_name} maxLength={100} />}</form.AppField>
            <form.AppField name="slug">{(f) => <f.TextField label="Short name" hint="For addresses and the API. The old one keeps working." maxLength={60} />}</form.AppField>
            <form.AppField name="tags">{(f) => <f.TagsField label="Tags" hint="To filter by, such as news or kids" />}</form.AppField>
            <form.AppField name="timezone">{(f) => <f.TimezoneField label="Time zone" hint="Of the channel: watchlists use it for times of day." />}</form.AppField>
            <form.AppField name="enrich">{(f) => <f.SwitchField label="Look up metadata" hint="Posters, ratings and people of what it broadcasts." />}</form.AppField>
            <form.AppField name="publish">{(f) => <f.SwitchField label="Publish events" hint="To webhooks and Pulse." />}</form.AppField>
          </form.FormRoot>
        </form.AppForm>
      </Dialog.Content>
    </Dialog>
  )
}
