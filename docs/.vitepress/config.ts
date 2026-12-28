import { defineConfig } from 'vitepress'

const repository = 'https://github.com/aurimasniekis/go-aircheck'

export default defineConfig({
  title: 'AirCheck',
  description: 'Self-hosted: follows what radio stations play and what television channels schedule, with metadata, history, statistics and watchlists.',
  // Records of how it was built and of one installation's move, for the repository only.
  srcExclude: ['implementation-plan.md', 'production-*.md', 'migration-validation.md'],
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
      { text: 'Guide', link: '/introduction', activeMatch: '^/(?!reference/|tour|installation|changelog)' },
      { text: 'Tour', link: '/tour' },
      { text: 'Install', link: '/installation' },
      { text: 'Reference', link: '/reference/api', activeMatch: '^/reference/' },
      { text: '0.1.5', items: [{ text: 'Changelog', link: '/changelog' }, { text: 'Releases', link: `${repository}/releases` }, { text: 'Known limits', link: '/known-limits' }] },
    ],
    sidebar: [
      {
        text: 'Start',
        collapsed: false,
        items: [
          { text: 'What is AirCheck?', link: '/introduction' },
          { text: 'Quick start', link: '/getting-started' },
          { text: 'Tour in pictures', link: '/tour' },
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
          { text: 'Terraform', link: '/terralink' },
        ],
      },
      {
        text: 'Operate it',
        collapsed: true,
        items: [
          { text: 'Installation', link: '/installation' },
          { text: 'Configuration', link: '/configuration' },
          { text: 'Storage', link: '/storage' },
          { text: 'Backup and restore', link: '/backup-restore' },
          { text: 'Security', link: '/security' },
          { text: 'Troubleshooting', link: '/troubleshooting' },
          { text: 'Import from go-pwr-tracker', link: '/migration-plan' },
          { text: 'What differs from it', link: '/existing-pwr-tracker' },
        ],
      },
      {
        text: 'Reference',
        collapsed: true,
        items: [
          { text: 'HTTP API', link: '/reference/api' },
          { text: 'Environment variables', link: '/reference/environment' },
          { text: 'Events', link: '/event-schemas' },
          { text: 'Integration contracts', link: '/integration-contracts' },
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
        ],
      },
      {
        text: 'Project',
        collapsed: true,
        items: [
          { text: 'Known limits', link: '/known-limits' },
          { text: 'Data and licences', link: '/data-licensing' },
          { text: 'Changelog', link: '/changelog' },
        ],
      },
    ],
    outline: [2, 3],
    socialLinks: [{ icon: 'github', link: repository }],
    footer: { message: 'Apache License 2.0. The data belongs to its sources.', copyright: '© 2026 Aurimas Niekis' },
    editLink: { pattern: `${repository}/edit/main/docs/:path` },
  },
})
