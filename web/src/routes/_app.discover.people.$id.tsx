import { QueryBoundary } from '@aurimasniekis/ts-x-ui/api'
import { DetailLayout, Page } from '@aurimasniekis/ts-x-ui/layouts'
import { useQuery } from '@tanstack/react-query'
import { createFileRoute } from '@tanstack/react-router'
import { UserRound } from 'lucide-react'
import { Artwork, PosterCard } from '@/shared/media'
import { personQuery } from '@/shared/queries'
import { dayClock, useZone } from '@/shared/time'

export const Route = createFileRoute('/_app/discover/people/$id')({ component: PersonPage })

function PersonPage() {
  const zone = useZone()
  const q = useQuery(personQuery(Number(Route.useParams().id)))
  return (
    <QueryBoundary query={q} title="The person could not be loaded">
      {(p) => (
        <DetailLayout
          header={<Page.Header title={p.name} description={p.titles === 1 ? 'One title that was on' : `${p.titles} titles that were on`} breadcrumbs={[{ label: 'People', to: '/discover/people' }, { label: p.name }]} back={{ to: '/discover/people', label: 'People' }} />}
          aside={<Artwork url={p.image_url} alt={p.image_url && p.name} className="aspect-2/3 w-full max-w-48 rounded-lg" fallback={<UserRound className="size-10" strokeWidth={1.5} />} />}
        >
          <div className="flex flex-col gap-(--space-form)">
          <div className="grid grid-cols-2 gap-x-4 gap-y-6 sm:grid-cols-4">
            {p.parts?.map((part) => (
              <PosterCard key={`${part.media.id} ${part.role} ${part.character}`} media={part.media}>
                <span className="truncate text-meta text-secondary">{part.character || part.role}</span>
                {part.next_at && <span className="text-meta text-accent-fg">{dayClock(part.next_at, zone)}</span>}
              </PosterCard>
            ))}
          </div>
          </div>
        </DetailLayout>
      )}
    </QueryBoundary>
  )
}
