import { MultiSelect } from '@aurimasniekis/ts-x-ui/inputs'
import { SectionForm, SettingsField, SettingsFields, SettingsNumberField, SettingsPage, SettingsSection, useSettings } from '@aurimasniekis/ts-x-ui/settings'
import { createFileRoute } from '@tanstack/react-router'
import type { Schemas } from '@/api'
import { ProviderList } from '@/shared/provider-list'

export const Route = createFileRoute('/_app/settings/metadata-providers')({ component: MetadataProviders })

const video = [
  { value: 'tmdb', label: 'TMDB' },
  { value: 'tvdb', label: 'TheTVDB' },
]
const music = [{ value: 'musicbrainz', label: 'MusicBrainz' }]
const kinds = [
  { name: 'movies', label: 'Films', options: video },
  { name: 'series', label: 'Series', options: video },
  { name: 'anime', label: 'Anime', options: video, hint: 'Once a series is known to be anime' },
  { name: 'people', label: 'People', options: video },
  { name: 'recordings', label: 'Tracks', options: music },
  { name: 'artists', label: 'Artists', options: music },
  { name: 'artwork', label: 'Pictures', options: [...video, { value: 'cover_art_archive', label: 'Cover Art Archive' }] },
]
const languages = [
  ['en-US', 'English'],
  ['lt-LT', 'Lithuanian'],
  ['lv-LV', 'Latvian'],
  ['et-EE', 'Estonian'],
  ['pl-PL', 'Polish'],
  ['fi-FI', 'Finnish'],
  ['sv-SE', 'Swedish'],
  ['nb-NO', 'Norwegian'],
  ['da-DK', 'Danish'],
  ['de-DE', 'German'],
  ['fr-FR', 'French'],
  ['es-ES', 'Spanish'],
  ['it-IT', 'Italian'],
  ['ru-RU', 'Russian'],
  ['uk-UA', 'Ukrainian'],
].map(([value, label]) => ({ value: value!, label: label! }))

function MetadataProviders() {
  const settings = useSettings<Schemas['MediaValues']>('metadata')
  return (
    <SettingsPage title="Metadata providers" description="Who knows films, series, people and music. Collecting goes on when they do not answer.">
      <ProviderList family="metadata" />
      <SectionForm settings={settings} noun="The metadata settings" invalidate={[['metadata'], ['media']]}>
        <SettingsSection title="Who is asked" description="The first one first; the next when it does not know the title. None: that kind is not looked up.">
          <SettingsFields columns={2}>
            {kinds.map((k) => (
              <SettingsField<string[]> key={k.name} name={k.name} label={k.label} hint={k.hint}>
                {({ value, set, props, locked }) => <MultiSelect {...props} disabled={locked} placeholder="Nobody" options={k.options} value={value ?? []} onValueChange={(v) => set(v)} />}
              </SettingsField>
            ))}
          </SettingsFields>
        </SettingsSection>
        <SettingsSection title="Languages" description="Of titles and descriptions. The next one fills in what the first does not have.">
          <SettingsField<string[]> name="languages" label="In this order">
            {({ value, set, props, locked }) => (
              <MultiSelect {...props} disabled={locked} options={[...languages, ...(value ?? []).filter((v) => !languages.some((l) => l.value === v)).map((v) => ({ value: v, label: v }))]} value={value ?? []} onValueChange={(v) => set(v)} onCreate={(v) => set([...(value ?? []), v])} createLabel={(v) => `Use ${v}`} />
            )}
          </SettingsField>
        </SettingsSection>
        <SettingsSection title="Matching" description="What is less sure waits for a person under Matching. Lower numbers match more, and more wrongly.">
          <SettingsFields columns={2}>
            <SettingsNumberField name="accept" label="Accept from" hint="0.85 is 85% sure" />
            <SettingsNumberField name="separation" label="Ahead of the next by" hint="So that two films of one name are not mixed up" />
            <SettingsNumberField name="refresh_days" label="Fetch details again after" integer unit="days" />
            <SettingsNumberField name="retry_days" label="Look again for what was not found after" integer unit="days" />
          </SettingsFields>
        </SettingsSection>
      </SectionForm>
    </SettingsPage>
  )
}
