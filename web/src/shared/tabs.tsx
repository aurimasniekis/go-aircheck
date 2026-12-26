import { tabClass, tabListClass } from '@aurimasniekis/ts-x-ui'
import { NavLink } from '@aurimasniekis/ts-x-ui/navigation'

/** LinkTabs are the pages of one section; each has an address of its own. */
export function LinkTabs({ label, tabs }: { label: string; tabs: readonly { to: string; label: string; exact?: boolean }[] }) {
  return (
    <nav aria-label={label} className={tabListClass}>
      {tabs.map((t) => (
        <NavLink key={t.to} to={t.to} exact={t.exact} className={tabClass}>
          {t.label}
        </NavLink>
      ))}
    </nav>
  )
}

const guide = [
  { to: '/guide', label: 'Now and next', exact: true },
  { to: '/guide/timeline', label: 'Timeline' },
  { to: '/guide/agenda', label: 'Agenda' },
]
export const GuideTabs = () => <LinkTabs label="Guide" tabs={guide} />

const radio = [
  { to: '/radio', label: 'On air', exact: true },
  { to: '/radio/tracks', label: 'Tracks' },
  { to: '/radio/artists', label: 'Artists' },
  { to: '/radio/programs', label: 'Programmes' },
]
export const RadioTabs = () => <LinkTabs label="Radio" tabs={radio} />

const history = [
  { to: '/history', label: 'Played', exact: true },
  { to: '/history/broadcasts', label: 'Scheduled' },
  { to: '/history/changes', label: 'Schedule changes' },
  { to: '/history/coverage', label: 'Coverage' },
]
export const HistoryTabs = () => <LinkTabs label="History" tabs={history} />

const statistics = [
  { to: '/statistics', label: 'Radio', exact: true },
  { to: '/statistics/television', label: 'Television' },
]
export const StatisticsTabs = () => <LinkTabs label="Statistics" tabs={statistics} />

const discover = [
  { to: '/discover', label: 'Films and series', exact: true },
  { to: '/discover/people', label: 'People' },
]
export const DiscoverTabs = () => <LinkTabs label="Discover" tabs={discover} />
