import { useAppMutation } from '@aurimasniekis/ts-x-ui/api'
import { useConfirm } from '@aurimasniekis/ts-x-ui/notifications'
import { api } from '@/api'
import type { Watchlist } from './queries'

/** Asks, then deletes. Resolves to whether it was deleted. */
export function useDeleteWatchlist() {
  const confirm = useConfirm()
  const remove = useAppMutation({ mutationFn: (w: Watchlist) => api.delete('/watchlists/{id}', { path: { id: w.id } }), success: (_: unknown, w: Watchlist) => `${w.name} was deleted.`, invalidate: [['watchlists']] })
  return async (w: Watchlist) => {
    if (!(await confirm({ title: `Delete ${w.name}?`, description: 'Its matches and reminders go with it. The history of the channels stays.', tone: 'danger', confirmLabel: 'Delete' }))) return false
    await remove.mutateAsync(w)
    return true
  }
}
