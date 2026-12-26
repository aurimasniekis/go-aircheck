import { useCan } from '@aurimasniekis/ts-x-ui/permissions'
import { AboutPage, SettingsList, SettingsRow, SettingsSection } from '@aurimasniekis/ts-x-ui/settings'
import { useQuery } from '@tanstack/react-query'
import { createFileRoute } from '@tanstack/react-router'
import { providerTypesQuery } from '@/shared/queries'

export const Route = createFileRoute('/_app/settings/about')({ component: () => <AboutPage after={<Sources />} /> })

/** Sources names whose data this is. TMDB, TheTVDB and TV24 ask for it. */
function Sources() {
  const q = useQuery({ ...providerTypesQuery, enabled: useCan('providers:read') })
  const types = q.data?.items ?? []
  return (
    <SettingsSection title="Sources" description="The data comes from these services, and belongs to them." bare>
      <SettingsList label="Sources">
        {types.map((t) => (
          <SettingsRow
            key={t.id}
            title={t.name}
            description={t.attribution}
            actions={
              <a href={t.website} target="_blank" rel="noreferrer" className="text-meta text-accent-fg hover:underline">
                {new URL(t.website).hostname}
              </a>
            }
          />
        ))}
      </SettingsList>
    </SettingsSection>
  )
}
