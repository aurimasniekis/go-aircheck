import { Button, IconButton } from '@aurimasniekis/ts-x-ui'
import { DateInput } from '@aurimasniekis/ts-x-ui/inputs'
import { ChevronLeft, ChevronRight } from 'lucide-react'
import { addDays, dayLabel, dayOf } from './time'

/** DayPicker walks through days; no day in the address is today. */
export function DayPicker({ day, zone, onChange }: { day: string; zone: string; onChange: (day: string | undefined) => void }) {
  const today = dayOf(Date.now(), zone)
  const go = (d: string) => onChange(d === today ? undefined : d)
  return (
    <div className="flex items-center gap-1">
      <IconButton label="Day before" icon={<ChevronLeft />} variant="ghost" onClick={() => go(addDays(day, -1))} />
      <span className="min-w-24 text-center text-item text-primary" aria-live="polite">
        {dayLabel(day, zone)}
      </span>
      <IconButton label="Day after" icon={<ChevronRight />} variant="ghost" onClick={() => go(addDays(day, 1))} />
      <DateInput aria-label="Day" value={day} onValueChange={(d) => d && go(d)} className="w-38 max-sm:hidden" />
      {day !== today && (
        <Button variant="ghost" onClick={() => go(today)}>
          Today
        </Button>
      )}
    </div>
  )
}
