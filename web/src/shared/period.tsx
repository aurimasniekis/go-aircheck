import { Segmented } from '@aurimasniekis/ts-x-ui'
import { DateRangeInput } from '@aurimasniekis/ts-x-ui/inputs'
import { asOneOf } from '@aurimasniekis/ts-x-ui/router'
import { asDay } from './search'
import { addDays, dayOf, startOf } from './time'

const periods = [
  { value: 'day', label: 'Today', days: 1 },
  { value: 'week', label: '7 days', days: 7 },
  { value: 'month', label: '30 days', days: 30 },
  { value: 'year', label: '1 year', days: 365 },
  { value: 'all', label: 'All', days: 0 },
  { value: 'own', label: 'Dates', days: 0 },
] as const
type Period = (typeof periods)[number]['value']

/** The period in the address: a name, or the two days of `own`. */
export interface PeriodSearch {
  period?: Period
  from?: string
  to?: string
}
export const periodParams = { period: asOneOf(periods.map((p) => p.value)), from: asDay, to: asDay }

/** rangeOf is a period as the API takes it. Both days are included. */
export function rangeOf(s: PeriodSearch, zone: string, fallback: Period = 'week', now = Date.now()): { from?: string; to?: string } {
  const period = s.period ?? fallback
  if (period === 'all') return {}
  if (period === 'own') return { from: s.from && startOf(s.from, zone).toISOString(), to: s.to && startOf(addDays(s.to, 1), zone).toISOString() }
  const days = periods.find((p) => p.value === period)!.days
  return { from: startOf(addDays(dayOf(now, zone), 1 - days), zone).toISOString() }
}

export function PeriodPicker({ value, onChange, fallback = 'week', without = [] }: { value: PeriodSearch; onChange: (p: PeriodSearch) => void; fallback?: Period; without?: readonly Period[] }) {
  const period = value.period ?? fallback
  return (
    <div className="flex max-w-full flex-wrap items-center gap-2">
      <div className="no-scrollbar max-w-full overflow-x-auto">
        <Segmented label="Period" value={period} onValueChange={(p) => onChange({ period: p === fallback ? undefined : p, from: undefined, to: undefined })} options={periods.filter((p) => !without.includes(p.value))} />
      </div>
      {period === 'own' && <DateRangeInput aria-label="Dates" value={{ from: value.from, to: value.to }} clearable onValueChange={(r) => onChange({ period: 'own', from: r.from, to: r.to })} />}
    </div>
  )
}
