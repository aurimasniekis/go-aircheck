import type { RealtimeProviderProps } from '@aurimasniekis/ts-x-ui/realtime'

/**
 * Which queries a change makes stale, by the kind of thing that changed. Add a
 * line for every kind the server announces (Kinds of its module).
 */
export const affected: RealtimeProviderProps['affected'] = {
  user: [['users']],
  settings: [['settings'], ['features']],
  webhook: [['webhooks'], ['webhook-deliveries']],
  provider: [['providers']],
  channel: [['channels'], ['schedule'], ['playback', 'now']],
  collection: [['channels'], ['playback', 'now']],
  token_limit: [['token-limits']],
  playback: [['playback', 'now'], ['playback', 'list']],
  track: [['playback', 'now'], ['playback', 'list']],
  artist: [['playback', 'artists']],
  schedule: [['schedule']],
  program: [['schedule', 'now']],
  media: [['media']],
  metadata: [['metadata'], ['media', 'one']],
  watchlist: [['watchlists']],
}
