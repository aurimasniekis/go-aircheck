import { SectionForm, SettingsFields, SettingsNumberField, SettingsPage, SettingsSection, SettingsSelectField, useSettings } from '@aurimasniekis/ts-x-ui/settings'
import { createFileRoute } from '@tanstack/react-router'
import type { Schemas } from '@/api'

export const Route = createFileRoute('/_app/settings/collection')({ component: Collection })

function Collection() {
  const settings = useSettings<Schemas['GuideValues']>('collection')
  return (
    <SettingsPage title="Schedules" description="How the schedules of television channels are fetched. Radio stations are asked all the time.">
      <SectionForm settings={settings} noun="The settings of schedules">
        <SettingsSection title="Days" description="A provider may offer fewer days, such as only today without a key.">
          <SettingsFields columns={2}>
            <SettingsNumberField name="future_days" label="Days ahead" integer unit="days" />
            <SettingsNumberField name="past_days" label="Days back" integer unit="days" hint="Fetched once, when a channel is turned on" />
          </SettingsFields>
        </SettingsSection>
        <SettingsSection title="Refresh" description="Near days change more often. More requests use up the limit of a provider sooner.">
          <SettingsFields columns={3}>
            <SettingsNumberField name="today_minutes" label="Today, every" integer unit="minutes" />
            <SettingsNumberField name="tomorrow_minutes" label="Tomorrow, every" integer unit="minutes" />
            <SettingsNumberField name="later_hours" label="Later days, every" integer unit="hours" />
          </SettingsFields>
        </SettingsSection>
        <SettingsSection title="Announcements" description="Published to webhooks and Pulse, by the schedule: a channel may start late.">
          <SettingsFields columns={2}>
            <SettingsSelectField
              name="announce"
              label="Say when programmes start and end"
              options={[
                { value: 'off', label: 'Never' },
                { value: 'favorites', label: 'On favourite channels' },
                { value: 'all', label: 'On every channel' },
              ]}
            />
            <SettingsNumberField name="soon_minutes" label="Say that one starts soon" integer unit="minutes before" />
          </SettingsFields>
        </SettingsSection>
      </SectionForm>
    </SettingsPage>
  )
}
