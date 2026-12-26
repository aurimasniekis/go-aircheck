import * as React from 'react'
import { Switch } from '@aurimasniekis/ts-x-ui'

/** Toggle is a switch with its name beside it, for toolbars. */
export function Toggle({ label, checked, onChange }: { label: string; checked: boolean | undefined; onChange: (on: true | undefined) => void }) {
  const id = React.useId()
  return (
    <span className="inline-flex shrink-0 items-center gap-2">
      <Switch id={id} checked={!!checked} onCheckedChange={(v) => onChange(v || undefined)} />
      <label htmlFor={id} className="text-meta text-secondary">
        {label}
      </label>
    </span>
  )
}
