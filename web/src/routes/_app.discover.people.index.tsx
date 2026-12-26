import { EmptyState, SearchInput } from '@aurimasniekis/ts-x-ui'
import { QueryBoundary } from '@aurimasniekis/ts-x-ui/api'
import { ListLayout, Page } from '@aurimasniekis/ts-x-ui/layouts'
import { NavLink } from '@aurimasniekis/ts-x-ui/navigation'
import { asText, searchParams } from '@aurimasniekis/ts-x-ui/router'
import { useQuery } from '@tanstack/react-query'
import { createFileRoute } from '@tanstack/react-router'
import { UserRound } from 'lucide-react'
import { Rows } from '@/shared/broadcast'
import { Artwork } from '@/shared/media'
import { peopleQuery } from '@/shared/queries'
import { useSearchText } from '@/shared/search-text'
import { DiscoverTabs } from '@/shared/tabs'

export const Route = createFileRoute('/_app/discover/people/')({ validateSearch: searchParams({ q: asText }), component: People })

function People() {
  const search = Route.useSearch()
  const navigate = Route.useNavigate()
  const [text, setText] = useSearchText(search.q, (q) => void navigate({ search: { q }, replace: true }))
  const wanted = search.q ?? ''
  const q = useQuery(peopleQuery(wanted))
  return (
    <ListLayout header={<Page.Header title="Discover" description="Actors, directors and writers of what the channels show." tabs={<DiscoverTabs />} />} toolbar={<SearchInput aria-label="Search people" placeholder="Search people" value={text} onValueChange={setText} className="flex-1 sm:max-w-sm" />}>
      {wanted.length < 2 ? (
        <EmptyState icon={UserRound} title="Who are you looking for?" description="Type at least two letters of a name." />
      ) : (
        <QueryBoundary query={q} title="The people could not be loaded" isEmpty={(d) => !d.items?.length} empty={<EmptyState icon={UserRound} title={`Nobody called “${wanted}” is known`} description="Only people of films and series that were on are known." />}>
          {({ items }) => (
            <Rows label="People">
              {items?.map((p) => (
                <NavLink key={p.id} to={`/discover/people/${p.id}`} className="flex items-center gap-3 px-4 py-2.5 hover:bg-surface-hover">
                  <Artwork url={p.image_url} className="size-10 rounded-full" fallback={<UserRound className="size-5" />} />
                  <span className="flex-1 truncate text-item text-primary">{p.name}</span>
                  <span className="text-meta text-muted">{p.titles === 1 ? 'One title' : `${p.titles} titles`}</span>
                </NavLink>
              ))}
            </Rows>
          )}
        </QueryBoundary>
      )}
    </ListLayout>
  )
}
