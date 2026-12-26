import * as React from 'react'
import { Badge, Button, Dialog, EmptyState, Field, HStack, RadioGroup, SearchInput, Segmented, Text } from '@aurimasniekis/ts-x-ui'
import { QueryBoundary, useAppMutation } from '@aurimasniekis/ts-x-ui/api'
import { useDebounced } from '@aurimasniekis/ts-x-ui/hooks'
import { useQuery } from '@tanstack/react-query'
import { Check, X } from 'lucide-react'
import { api, type Schemas } from '@/api'
import { kindName, MatchBadge, matchStates, Poster, sourceName } from './media'
import { matchQuery, type Candidate } from './queries'

type Decision = Schemas['MediaDecision']
type Scope = NonNullable<Decision['scope']>

/** Evidence says in words why a candidate got its score. */
export function Evidence({ evidence, conflicts }: { evidence: Candidate['evidence']; conflicts?: Candidate['conflicts'] }) {
  return (
    <ul className="flex flex-col gap-0.5 text-meta text-secondary">
      {evidence?.map((e) => (
        <li key={e.signal} className="flex items-start gap-1.5">
          {e.weight >= 0 ? <Check aria-label="For it" className="mt-0.5 size-3 shrink-0 text-success-fg" /> : <X aria-label="Against it" className="mt-0.5 size-3 shrink-0 text-danger-fg" />}
          {e.detail}
        </li>
      ))}
      {conflicts?.map((c) => (
        <li key={c} className="flex items-start gap-1.5 text-warning-fg">
          <X aria-label="Conflict" className="mt-0.5 size-3 shrink-0" />
          {c}
        </li>
      ))}
    </ul>
  )
}

/** MatchDialog shows why a programme was matched, and lets a person decide otherwise. */
export function MatchDialog({ listing, airing, onClose }: { listing: number; airing?: number; onClose: () => void }) {
  const q = useQuery(matchQuery(listing))
  const [scope, setScope] = React.useState<Scope>('listing')
  const [kind, setKind] = React.useState<'movie' | 'series'>()
  const [text, setText] = React.useState('')
  const typed = useDebounced(text.trim(), 400)
  const wanted = kind ?? (q.data?.category === 'series' ? 'series' : 'movie')
  const found = useQuery({ queryKey: ['metadata', 'search', wanted, typed], queryFn: ({ signal }) => api.get('/metadata/search', { query: { q: typed, kind: wanted }, signal }), enabled: typed.length > 1 })
  const decide = useAppMutation({
    mutationFn: (body: Decision) => api.post('/matches/{id}/decision', { path: { id: listing }, body }),
    success: 'Your decision was saved. It is kept when the schedule is fetched again.',
    invalidate: [['metadata'], ['schedule'], ['media']],
    onSuccess: onClose,
  })
  const set = (c: Candidate) => decide.mutate({ action: 'set', provider: c.provider as Decision['provider'], kind: c.kind, external_id: c.external_id, scope, airing_id: scope === 'airing' || scope === 'channel' ? airing : undefined })
  const scopes: { value: Scope; label: string; description: string }[] = [
    ...(airing ? [{ value: 'airing' as const, label: 'This broadcast', description: 'Only this one.' }] : []),
    ...(airing ? [{ value: 'channel' as const, label: 'This channel', description: 'Every broadcast of it on this channel.' }] : []),
    { value: 'listing', label: 'Every channel', description: 'Every broadcast of this programme.' },
    { value: 'equivalent', label: 'Same title too', description: 'Also programmes with the same title and year.' },
  ]
  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <Dialog.Content
        size="lg"
        title="Which film or series is this?"
        description={q.data ? [q.data.title, q.data.original_title !== q.data.title && q.data.original_title, q.data.year].filter(Boolean).join(' · ') : undefined}
        footer={
          <>
            <Button variant="ghost" onClick={() => decide.mutate({ action: 'reset', scope: 'listing' })} disabled={decide.isPending}>
              Look it up again
            </Button>
            <Button variant="ghost" onClick={() => decide.mutate({ action: 'ignore', scope: 'listing' })} disabled={decide.isPending}>
              Never look it up
            </Button>
            {q.data?.media && (
              <Button variant="danger" onClick={() => decide.mutate({ action: 'reject', scope: 'listing' })} disabled={decide.isPending}>
                This is wrong
              </Button>
            )}
          </>
        }
      >
        <QueryBoundary query={q} title="The match could not be loaded">
          {(m) => (
            <div className="flex flex-col gap-(--space-form)">
              <HStack gap={2} wrap>
                <MatchBadge state={m.status} />
                <Text size="meta" tone="muted">
                  {m.problem || matchStates[m.status].about}
                </Text>
              </HStack>
              {m.media && !!m.evidence?.length && (
                <div className="flex flex-col gap-1">
                  <Text size="item">
                    {m.media.title}, {Math.round(m.confidence * 100)}% sure
                  </Text>
                  <Evidence evidence={m.evidence} />
                </div>
              )}
              <RadioGroup label="What your choice is for" cards columns={2} options={scopes} value={scope} onValueChange={setScope} />
              <HStack gap={2} wrap align="end">
                <Field label="Search the metadata providers" className="min-w-52 flex-1">
                  {(p) => <SearchInput {...p} value={text} onValueChange={setText} placeholder={m.original_title || m.title} />}
                </Field>
                <Segmented label="Kind" value={wanted} onValueChange={setKind} options={[{ value: 'movie', label: 'Films' }, { value: 'series', label: 'Series' }]} />
              </HStack>
              {typed.length > 1 ? (
                <QueryBoundary query={found} title="The providers could not be asked" isEmpty={(d) => !d.items?.length} empty={<EmptyState title="No provider knows this title" description="Try the original title." />}>
                  {(d) => <Candidates items={d.items} busy={decide.isPending} onChoose={set} />}
                </QueryBoundary>
              ) : m.candidates?.length ? (
                <Candidates items={m.candidates} busy={decide.isPending} onChoose={set} />
              ) : (
                <Text size="meta" tone="muted">
                  Nothing was found automatically. Search above.
                </Text>
              )}
            </div>
          )}
        </QueryBoundary>
      </Dialog.Content>
    </Dialog>
  )
}

function Candidates({ items, busy, onChoose }: { items: Candidate[] | null; busy: boolean; onChoose: (c: Candidate) => void }) {
  return (
    <ul aria-label="Candidates" className="flex flex-col divide-y divide-subtle">
      {items?.map((c) => (
        <li key={`${c.provider} ${c.kind} ${c.external_id}`} className="flex gap-3 py-3">
          <Poster media={c} className="w-12 shrink-0 self-start" />
          <span className="flex min-w-0 flex-1 flex-col gap-1">
            <span className="flex flex-wrap items-center gap-2 text-item text-primary">
              {c.title}
              {c.rejected && <Badge>Refused before</Badge>}
            </span>
            <span className="text-meta text-muted">{[c.original_title !== c.title && c.original_title, c.year, kindName(c.kind), sourceName(c.provider), c.confidence > 0 && `${Math.round(c.confidence * 100)}%`].filter(Boolean).join(' · ')}</span>
            <Evidence evidence={c.evidence} conflicts={c.conflicts} />
          </span>
          <Button size="sm" disabled={busy} onClick={() => onChoose(c)}>
            Choose<span className="sr-only"> {c.title}</span>
          </Button>
        </li>
      ))}
    </ul>
  )
}
