import type { Navigation } from '@aurimasniekis/ts-x-ui/navigation'
import { BellRing, ChartColumn, Clapperboard, History, House, Radio, Settings, Tv } from 'lucide-react'

/**
 * The pages of the sidebar, the phone's tab bar, the command palette and the
 * "g" shortcuts. Entries whose permission or module (feature) is missing are
 * hidden; the server checks again.
 */
export const navigation: Navigation = [
  { id: 'home', label: 'Home', to: '/', icon: House, shortcut: 'g h' },
  { id: 'guide', label: 'Guide', to: '/guide', icon: Tv, shortcut: 'g g', permission: 'history:read', keywords: ['television', 'epg', 'schedule', 'timeline', 'agenda'] },
  { id: 'radio', label: 'Radio', to: '/radio', icon: Radio, shortcut: 'g r', permission: 'history:read', keywords: ['now playing', 'tracks', 'artists', 'programmes'] },
  { id: 'discover', label: 'Discover', to: '/discover', icon: Clapperboard, shortcut: 'g d', permission: 'history:read', keywords: ['films', 'movies', 'series', 'people'] },
  { id: 'history', label: 'History', to: '/history', icon: History, shortcut: 'g y', permission: 'history:read', secondary: true, keywords: ['played', 'changes', 'coverage', 'export'] },
  { id: 'statistics', label: 'Statistics', to: '/statistics', icon: ChartColumn, shortcut: 'g t', permission: 'history:read', secondary: true, keywords: ['top', 'charts', 'rotation'] },
  { id: 'watchlists', label: 'Watchlists', to: '/watchlists', icon: BellRing, shortcut: 'g w', permission: 'watchlists:read', secondary: true, keywords: ['reminders', 'alerts'] },
  { id: 'settings', label: 'Settings', to: '/settings', icon: Settings, shortcut: 'g s' },
]
