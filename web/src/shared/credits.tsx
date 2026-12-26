import { useCan } from '@aurimasniekis/ts-x-ui/permissions'
import { useQuery } from '@tanstack/react-query'
import { providersQuery, providerTypesQuery } from './queries'

/** Credits names the services a page has its data from, as they ask for. */
export function Credits({ of }: { of: 'program_schedule' | 'movies' }) {
  const may = useCan('providers:read')
  const providers = useQuery({ ...providersQuery(), enabled: may })
  const types = useQuery({ ...providerTypesQuery, enabled: may })
  const used = types.data?.items?.filter((t) => t.capabilities?.includes(of) && providers.data?.items?.some((p) => p.type === t.id)) ?? []
  if (!used.length) return null
  return (
    <p className="flex flex-wrap gap-x-4 text-meta text-muted">
      {used.map((t) => (
        <a key={t.id} href={t.website} target="_blank" rel="noreferrer" className="leading-6 underline">
          {t.attribution}
        </a>
      ))}
    </p>
  )
}
