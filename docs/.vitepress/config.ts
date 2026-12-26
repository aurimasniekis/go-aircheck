import { defineConfig } from 'vitepress'

const repository = 'https://github.com/aurimasniekis/go-aircheck'

export default defineConfig({
  title: 'Aircheck',
  description: 'Tracks what radio stations play and what television channels schedule.',
  // GitHub Pages serves a project below /<repository>/. The workflow says where.
  base: `${process.env.DOCS_BASE ?? ''}/`,
  cleanUrls: true,
  lastUpdated: true,
  ignoreDeadLinks: 'localhostLinks',
  head: [['link', { rel: 'icon', type: 'image/svg+xml', href: `${process.env.DOCS_BASE ?? ''}/logo.svg` }]],
  themeConfig: {
    logo: '/logo.svg',
    search: { provider: 'local' },
    nav: [
      { text: 'Guide', link: '/getting-started', activeMatch: '^/(?!reference/)' },
      { text: 'Reference', link: '/reference/environment', activeMatch: '^/reference/' },
    ],
    sidebar: [
      {
        text: 'Start',
        collapsed: false,
        items: [
          { text: 'Getting started', link: '/getting-started' },
          { text: 'Installation', link: '/installation' },
          { text: 'Configuration', link: '/configuration' },
          { text: 'Environment variables', link: '/reference/environment' },
          { text: 'Troubleshooting', link: '/troubleshooting' },
        ],
      },
      {
        text: 'Use it',
        collapsed: false,
        items: [
          { text: 'Channels', link: '/channels' },
          { text: 'Radio tracking', link: '/radio-tracking' },
          { text: 'Television guide', link: '/television-guide' },
          { text: 'Films and series', link: '/media-catalog' },
          { text: 'History', link: '/history' },
          { text: 'Statistics', link: '/statistics' },
          { text: 'Watchlists', link: '/watchlists' },
        ],
      },
      {
        text: 'Broadcast providers',
        collapsed: true,
        items: [
          { text: 'Overview', link: '/broadcast-providers' },
          { text: 'Power Hit Radio', link: '/power-hit-radio' },
          { text: 'TV24', link: '/tv24-mcp' },
          { text: 'Collection', link: '/collection' },
        ],
      },
      {
        text: 'Metadata',
        collapsed: true,
        items: [
          { text: 'Overview', link: '/metadata-providers' },
          { text: 'TMDB', link: '/tmdb' },
          { text: 'TheTVDB', link: '/tvdb' },
          { text: 'MusicBrainz', link: '/musicbrainz' },
          { text: 'Cover Art Archive', link: '/cover-art-archive' },
          { text: 'Matching', link: '/metadata-matching' },
          { text: 'Languages', link: '/metadata-localization' },
          { text: 'Music', link: '/music-metadata' },
        ],
      },
      {
        text: 'Connect it',
        collapsed: true,
        items: [
          { text: 'Overview', link: '/integrations' },
          { text: 'MCP', link: '/mcp' },
          { text: 'Pulse', link: '/pulse' },
          { text: 'Events', link: '/event-schemas' },
          { text: 'Terraform', link: '/terralink' },
        ],
      },
      {
        text: 'Operate it',
        collapsed: true,
        items: [
          { text: 'Storage', link: '/storage' },
          { text: 'Backup and restore', link: '/backup-restore' },
          { text: 'Security', link: '/security' },
          { text: 'Data and licences', link: '/data-licensing' },
        ],
      },
      {
        text: 'Move from the tracker',
        collapsed: true,
        items: [
          { text: 'The former tracker', link: '/existing-pwr-tracker' },
          { text: 'Its data', link: '/production-data-analysis' },
          { text: 'Migration', link: '/migration-plan' },
          { text: 'Validation', link: '/migration-validation' },
          { text: 'Cutover', link: '/production-cutover' },
        ],
      },
      {
        text: 'Build on it',
        collapsed: true,
        items: [
          { text: 'Development', link: '/development' },
          { text: 'Architecture', link: '/architecture' },
          { text: 'Broadcast model', link: '/broadcast-model' },
          { text: 'Event model', link: '/event-model' },
          { text: 'Provider development', link: '/provider-development' },
          { text: 'Backend modules', link: '/backend-modules' },
          { text: 'Frontend modules', link: '/frontend-modules' },
          { text: 'Customization', link: '/customization' },
          { text: 'Integration contracts', link: '/integration-contracts' },
        ],
      },
      {
        text: 'Project',
        collapsed: true,
        items: [
          { text: 'State of the work', link: '/implementation-plan' },
          { text: 'Changelog', link: '/changelog' },
        ],
      },
    ],
    outline: [2, 3],
    socialLinks: [{ icon: 'github', link: repository }],
    editLink: { pattern: `${repository}/edit/main/docs/:path` },
  },
})
