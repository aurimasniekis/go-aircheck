import * as React from 'react'
import { useDebounced, useEvent } from '@aurimasniekis/ts-x-ui/hooks'

/** useSearchText is the text of a search field; the address follows when typing pauses. */
export function useSearchText(value: string | undefined, ask: (q: string | undefined) => void) {
  const [text, setText] = React.useState(value ?? '')
  const typed = useDebounced(text, 250)
  const send = useEvent(ask)
  const first = React.useRef(true)
  React.useEffect(() => {
    if (first.current) first.current = false
    else send(typed.trim() || undefined)
  }, [typed, send])
  return [text, setText] as const
}
