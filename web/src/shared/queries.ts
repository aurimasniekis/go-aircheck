import type { QueryOf } from '@aurimasniekis/ts-x-ui/api'
import { queryOptions } from '@tanstack/react-query'
import { api, type Schemas } from '@/api'
import type { paths } from '@/api.gen'

// The names of the server's types, shorter.
export type Airing = Schemas['GuideAiring']
export type AiringDetail = Schemas['GuideDetail']
export type Revision = Schemas['GuideRevision']
export type ChannelRef = Schemas['ChannelsRef']
export type Channel = Schemas['ChannelsChannel']
export type Playback = Schemas['RadioPlayback']
export type Media = Schemas['Media']
export type MediaRef = Schemas['GuideMediaRef']
export type Rating = Schemas['GuideRating']
export type Provider = Schemas['SourcesProvider']
export type ProviderType = Schemas['SourcesType']
export type Watchlist = Schemas['Watchlist']
export type WatchRule = Schemas['WatchRule']
export type WatchCondition = Schemas['WatchCondition']
export type Listing = Schemas['MediaListing']
export type Candidate = Schemas['MediaCandidate']
export type State = Schemas['ChannelsState']['status']

type Q<P extends keyof paths & string> = QueryOf<paths, P>
const keep = <T>(old: T | undefined) => old
const minute = 60_000

// The first word of a key says what it is about: src/live.ts names those.
export const channelsQuery = (query: Q<'/channels'> = {}) => queryOptions({ queryKey: ['channels', 'list', query], queryFn: ({ signal }) => api.get('/channels', { query, signal }), placeholderData: keep })
export const channelQuery = (id: string) => queryOptions({ queryKey: ['channels', 'one', id], queryFn: ({ signal }) => api.getVersioned('/channels/{id}', { path: { id }, signal }) })
export const providersQuery = (family?: 'broadcast' | 'metadata') => queryOptions({ queryKey: ['providers', 'list', family], queryFn: ({ signal }) => api.get('/providers', { query: { family }, signal }) })
export const providerTypesQuery = queryOptions({ queryKey: ['provider-types'], queryFn: ({ signal }) => api.get('/provider-types', { signal }), staleTime: Infinity })

export const nowNextQuery = (query: Q<'/guide/now'>) => queryOptions({ queryKey: ['schedule', 'now', query], queryFn: ({ signal }) => api.get('/guide/now', { query, signal }), placeholderData: keep, refetchInterval: minute })
export const gridQuery = (query: Q<'/guide/grid'>) => queryOptions({ queryKey: ['schedule', 'grid', query], queryFn: ({ signal }) => api.get('/guide/grid', { query, signal }), placeholderData: keep, refetchInterval: 5 * minute })
export const airingsQuery = (query: Q<'/airings'>) => queryOptions({ queryKey: ['schedule', 'airings', query], queryFn: ({ signal }) => api.get('/airings', { query, signal }), placeholderData: keep })
export const airingQuery = (id: number) => queryOptions({ queryKey: ['schedule', 'airing', id], queryFn: ({ signal }) => api.get('/airings/{id}', { path: { id }, signal }) })
export const changesQuery = (query: Q<'/schedule-changes'>) => queryOptions({ queryKey: ['schedule', 'changes', query], queryFn: ({ signal }) => api.get('/schedule-changes', { query, signal }), placeholderData: keep })
export const coverageQuery = (query: Q<'/guide/coverage'>) => queryOptions({ queryKey: ['schedule', 'coverage', query], queryFn: ({ signal }) => api.get('/guide/coverage', { query, signal }), placeholderData: keep })
export const televisionQuery = (query: Q<'/stats/television'>) => queryOptions({ queryKey: ['schedule', 'stats', query], queryFn: ({ signal }) => api.get('/stats/television', { query, signal }), placeholderData: keep })

export const nowPlayingQuery = queryOptions({ queryKey: ['playback', 'now'], queryFn: ({ signal }) => api.get('/now-playing', { signal }), refetchInterval: minute })
export const playbacksQuery = (query: Q<'/playbacks'>) => queryOptions({ queryKey: ['playback', 'list', query], queryFn: ({ signal }) => api.get('/playbacks', { query, signal }), placeholderData: keep })
export const playbackAtQuery = (query: Q<'/playbacks/at'>) => queryOptions({ queryKey: ['playback', 'at', query], queryFn: ({ signal }) => api.get('/playbacks/at', { query, signal }) })
export const tracksQuery = (query: Q<'/tracks'>) => queryOptions({ queryKey: ['playback', 'tracks', query], queryFn: ({ signal }) => api.get('/tracks', { query, signal }), placeholderData: keep })
export const trackQuery = (id: number) => queryOptions({ queryKey: ['playback', 'track', id], queryFn: ({ signal }) => api.get('/tracks/{id}', { path: { id }, signal }) })
export const artistsQuery = (query: Q<'/artists'>) => queryOptions({ queryKey: ['playback', 'artists', query], queryFn: ({ signal }) => api.get('/artists', { query, signal }), placeholderData: keep })
export const artistQuery = (id: number) => queryOptions({ queryKey: ['playback', 'artist', id], queryFn: ({ signal }) => api.get('/artists/{id}', { path: { id }, signal }) })
export const programsQuery = queryOptions({ queryKey: ['playback', 'programs'], queryFn: ({ signal }) => api.get('/radio-programs', { signal }) })
export const programQuery = (id: number) => queryOptions({ queryKey: ['playback', 'program', id], queryFn: ({ signal }) => api.get('/radio-programs/{id}', { path: { id }, signal }) })
export const musicQuery = (kind: 'track' | 'artist', id: number) => queryOptions({ queryKey: ['playback', 'music', kind, id], queryFn: ({ signal }) => api.get('/music/{kind}/{id}', { path: { kind, id }, signal }) })

type Stats = Q<'/stats/radio/summary'>
export const summaryQuery = (query: Stats) => queryOptions({ queryKey: ['playback', 'summary', query], queryFn: ({ signal }) => api.get('/stats/radio/summary', { query, signal }), placeholderData: keep })
export const topQuery = (query: Q<'/stats/radio/top'>) => queryOptions({ queryKey: ['playback', 'top', query], queryFn: ({ signal }) => api.get('/stats/radio/top', { query, signal }), placeholderData: keep })
export const airplayQuery = (query: Q<'/stats/radio/airplay'>) => queryOptions({ queryKey: ['playback', 'airplay', query], queryFn: ({ signal }) => api.get('/stats/radio/airplay', { query, signal }), placeholderData: keep })
export const distributionQuery = (query: Stats) => queryOptions({ queryKey: ['playback', 'distribution', query], queryFn: ({ signal }) => api.get('/stats/radio/distribution', { query, signal }), placeholderData: keep })
export const rotationQuery = (query: Stats) => queryOptions({ queryKey: ['playback', 'rotation', query], queryFn: ({ signal }) => api.get('/stats/radio/rotation', { query, signal }), placeholderData: keep })

export const catalogQuery = (query: Q<'/media'>) => queryOptions({ queryKey: ['media', 'list', query], queryFn: ({ signal }) => api.get('/media', { query, signal }), placeholderData: keep })
export const mediaQuery = (id: number) => queryOptions({ queryKey: ['media', 'one', id], queryFn: ({ signal }) => api.getVersioned('/media/{id}', { path: { id }, signal }) })
export const seasonQuery = (id: number, season: number) => queryOptions({ queryKey: ['media', 'season', id, season], queryFn: ({ signal }) => api.get('/media/{id}/seasons/{season}', { path: { id, season }, signal }) })
export const genresQuery = queryOptions({ queryKey: ['media', 'genres'], queryFn: ({ signal }) => api.get('/genres', { signal }), staleTime: 10 * minute })
export const peopleQuery = (q: string) => queryOptions({ queryKey: ['media', 'people', q], queryFn: ({ signal }) => api.get('/people', { query: { q }, signal }), enabled: q.length > 1, placeholderData: keep })
export const personQuery = (id: number) => queryOptions({ queryKey: ['media', 'person', id], queryFn: ({ signal }) => api.get('/people/{id}', { path: { id }, signal }) })
export const matchesQuery = (query: Q<'/matches'>) => queryOptions({ queryKey: ['metadata', 'matches', query], queryFn: ({ signal }) => api.get('/matches', { query, signal }), placeholderData: keep })
export const matchQuery = (id: number) => queryOptions({ queryKey: ['metadata', 'match', id], queryFn: ({ signal }) => api.get('/matches/{id}', { path: { id }, signal }) })
export const queueQuery = queryOptions({ queryKey: ['metadata', 'queue'], queryFn: ({ signal }) => api.get('/metadata/queue', { signal }), refetchInterval: 15_000 })

export const watchlistsQuery = queryOptions({ queryKey: ['watchlists', 'list'], queryFn: ({ signal }) => api.get('/watchlists', { signal }) })
export const watchlistQuery = (id: string) => queryOptions({ queryKey: ['watchlists', 'one', id], queryFn: ({ signal }) => api.getVersioned('/watchlists/{id}', { path: { id }, signal }) })
export const watchMatchesQuery = (query: Q<'/watchlist-matches'>) => queryOptions({ queryKey: ['watchlists', 'matches', query], queryFn: ({ signal }) => api.get('/watchlist-matches', { query, signal }), placeholderData: keep })
export const tokenLimitsQuery = queryOptions({ queryKey: ['token-limits'], queryFn: ({ signal }) => api.get('/token-limits', { signal }) })
