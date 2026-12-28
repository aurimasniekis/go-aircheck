import { Notice } from '@aurimasniekis/ts-x-ui'
import { ApiError, useAppMutation } from '@aurimasniekis/ts-x-ui/api'
import * as React from 'react'

/** Whether a save was refused because the record has a newer version by now. */
export const isConflict = (error: unknown) => error instanceof ApiError && error.status === 412

export function Conflict({ what }: { what: string }) {
  return <Notice tone="danger">Someone else changed this {what} after you opened it. Close the dialog and open it again to see their version.</Notice>
}

/**
 * useOpened holds what a dialog was opened for. It is taken once and stays until
 * the dialog closes, whatever is fetched meanwhile: give the dialog a record
 * together with its version, so that saving names the version its values are of.
 *
 * Render the dialog from `opened`, with its `key` and `close`.
 */
export function useOpened<T>() {
  const [state, setState] = React.useState<{ value: T; key: number }>()
  // The last wish to open something. Only its answer counts.
  const wish = React.useRef(0)
  React.useEffect(() => () => void wish.current++, [])
  const loader = useAppMutation({
    mutationFn: async ({ own, run }: { own: number; run: () => Promise<T> }) => {
      try {
        return { own, value: await run() }
      } catch (e) {
        // Nobody waits for it any more, so there is nothing to say.
        if (own !== wish.current) return undefined
        throw e
      }
    },
    onSuccess: (answer) => {
      // What is open stays, with what was typed into it.
      if (answer && answer.own === wish.current) setState((now) => now ?? { value: answer.value, key: answer.own })
    },
  })
  const open = React.useCallback((value: T) => setState({ value, key: ++wish.current }), [])
  return {
    opened: state && {
      ...state,
      /** Closes this dialog only, so a save that is answered late closes no other one. */
      close: () => setState((now) => (now?.key === state.key ? undefined : now)),
    },
    open,
    /** Opens with what `run` answers, unless something else was asked for meanwhile. */
    load: (run: () => Promise<T>) => loader.mutate({ own: ++wish.current, run }),
    /** Forgets a load that still runs: for whatever else the reader turns to. */
    drop: () => void wish.current++,
    change: (value: T) => setState((now) => now && { ...now, value }),
  }
}
