import { createSettingsRegistry } from '@aurimasniekis/ts-x-ui/settings'
import { Activity, Antenna, Blocks, CalendarClock, CalendarSync, Clapperboard, HardDrive, Info, KeyRound, ListVideo, Palette, Radio, ScanSearch, ScrollText, ShieldCheck, ShieldHalf, SlidersHorizontal, Timer, UserRound, Users, UsersRound, Webhook } from 'lucide-react'

/**
 * The settings pages. Remove the ones the application does not need together
 * with their route in src/routes, and add your own the same way. The command
 * palette (⌘K) finds every page, and the `sections` by their titles.
 */
export const settings = createSettingsRegistry({
  groups: [
    { id: 'account', label: 'Your account' },
    { id: 'collecting', label: 'Collecting' },
    { id: 'application', label: 'Application' },
    { id: 'integrations', label: 'Integrations' },
    { id: 'system', label: 'System' },
  ],
  pages: [
    { id: 'account', group: 'account', to: '/settings/account', label: 'Account', icon: UserRound, description: 'Who you are and what you may do', sections: ['Profile', 'What you may do'] },
    { id: 'security', group: 'account', to: '/settings/security', label: 'Security', icon: ShieldCheck, description: 'Password, two-factor sign-in and sessions', keywords: ['password', '2fa', 'totp', 'sessions'], sections: ['Password', 'Two-factor authentication', 'Sessions'] },
    { id: 'tokens', group: 'account', to: '/settings/tokens', label: 'API tokens', icon: KeyRound, description: 'Access for scripts and assistants' },
    { id: 'appearance', group: 'account', to: '/settings/appearance', label: 'Appearance', icon: Palette, description: 'Dark or light, and how dense', keywords: ['theme', 'dark', 'light'], sections: ['Mode', 'Density', 'Accent', 'Theme'] },
    { id: 'providers', group: 'collecting', to: '/settings/providers', label: 'Broadcast providers', icon: Antenna, description: 'Where radio and television come from', permission: 'providers:read', keywords: ['tv24', 'power hit radio', 'source'], sections: ['Providers'] },
    { id: 'channels', group: 'collecting', to: '/settings/channels', label: 'Channels', icon: ListVideo, description: 'What is collected', permission: 'channels:read', keywords: ['station', 'favourite', 'tag'] },
    { id: 'collection', group: 'collecting', to: '/settings/collection', label: 'Schedules', icon: CalendarSync, description: 'How far ahead, and how often', permission: 'settings:read', keywords: ['refresh', 'announce'], sections: ['Days', 'Refresh', 'Announcements'] },
    { id: 'metadata-providers', group: 'collecting', to: '/settings/metadata-providers', label: 'Metadata providers', icon: Clapperboard, description: 'Who knows films, series and music', permission: 'providers:read', keywords: ['tmdb', 'tvdb', 'musicbrainz', 'cover art', 'language'], sections: ['Providers', 'Who is asked', 'Languages', 'Matching'] },
    { id: 'metadata-matching', group: 'collecting', to: '/settings/metadata-matching', label: 'Matching', icon: ScanSearch, description: 'What was recognised, and corrections', permission: 'history:read', keywords: ['ambiguous', 'correct', 'queue'], sections: ['Progress', 'Programmes'] },
    { id: 'general', group: 'application', to: '/settings/general', label: 'General', icon: SlidersHorizontal, description: 'Name and time zone', permission: 'settings:read', sections: ['Installation'] },
    { id: 'users', group: 'application', to: '/settings/users', label: 'Users', icon: Users, description: 'Who can sign in', permission: 'users:manage' },
    { id: 'roles', group: 'application', to: '/settings/roles', label: 'Roles', icon: UsersRound, description: 'What each role may do', permission: 'users:manage', sections: ['Roles', 'Effective permissions'] },
    { id: 'audit', group: 'application', to: '/settings/audit', label: 'Audit log', icon: ScrollText, description: 'Who did what', permission: 'audit:read' },
    { id: 'webhooks', group: 'integrations', to: '/settings/webhooks', label: 'Webhooks', icon: Webhook, description: 'Tell other systems what happens', permission: 'webhooks:read', feature: 'webhooks', sections: ['Webhooks', 'Latest deliveries', 'Addresses', 'Receiving deliveries'] },
    { id: 'mcp', group: 'integrations', to: '/settings/mcp', label: 'MCP', icon: Blocks, description: 'Tools for assistants', permission: 'mcp:read', feature: 'mcp', keywords: ['ai', 'assistant'], sections: ['Connect', 'Tools', 'Activity'] },
    { id: 'token-access', group: 'integrations', to: '/settings/token-access', label: 'Token access', icon: ShieldHalf, description: 'Channels and history a token may read', permission: 'tokens:limit', keywords: ['mcp', 'assistant', 'scope', 'limit'], sections: ['Limits'] },
    { id: 'pulse', group: 'integrations', to: '/settings/pulse', label: 'Pulse', icon: Radio, description: 'Publish to the event bus', permission: 'settings:read', feature: 'pulse', sections: ['Connection', 'Settings', 'Security'] },
    { id: 'terraform', group: 'integrations', to: '/settings/terraform', label: 'Terraform', icon: Blocks, description: 'Manage this server as code', permission: 'terralink:manage', feature: 'terralink', keywords: ['terralink'], sections: ['Connect', 'Resources'] },
    { id: 'storage', group: 'system', to: '/settings/storage', label: 'Storage', icon: HardDrive, description: 'What takes up space', permission: 'storage:read', sections: ['Usage', 'Clean up storage'] },
    { id: 'retention', group: 'system', to: '/settings/retention', label: 'Retention', icon: Timer, description: 'How long history is kept', permission: 'settings:read', sections: ['Keep history for'] },
    { id: 'jobs', group: 'system', to: '/settings/jobs', label: 'Background jobs', icon: CalendarClock, description: 'What the server does on its own', permission: 'jobs:read' },
    { id: 'health', group: 'system', to: '/settings/health', label: 'Health', icon: Activity, description: 'Whether everything works', permission: 'system:read', sections: ['Overview', 'Checks'] },
    { id: 'about', group: 'system', to: '/settings/about', label: 'About', icon: Info, description: 'Version and licences', keywords: ['licence', 'attribution', 'tmdb'], sections: ['Version', 'Sources'] },
  ],
})
