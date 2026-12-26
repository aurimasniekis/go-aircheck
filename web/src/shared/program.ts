import type { Schemas } from '@/api'

const names = ['', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat', 'Sun']

/** programTimes is when a programme is on, such as "Mon, Tue 07:00–10:00". */
export function programTimes(p: Pick<Schemas['RadioProgram'], 'weekdays' | 'starts' | 'ends'>): string {
  const days = p.weekdays?.length === 7 ? 'Every day' : (p.weekdays ?? []).map((d) => names[d]).join(', ')
  return [days, p.starts && `${p.starts}–${p.ends ?? ''}`].filter(Boolean).join(' ') || '–'
}
