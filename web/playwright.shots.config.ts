import { defineConfig } from '@playwright/test'

// The pictures of the README and the documentation: `make shots`. Not part of
// `make e2e`.
export default defineConfig({
  testDir: 'e2e/shots',
  outputDir: 'test-results/shots',
  workers: 2,
  timeout: 150_000,
  reporter: 'line',
  use: { timezoneId: 'Europe/Vilnius', locale: 'en-GB', contextOptions: { reducedMotion: 'reduce' }, actionTimeout: 10_000 },
  projects: [
    { name: 'light', use: { colorScheme: 'light' } },
    { name: 'dark', use: { colorScheme: 'dark' } },
  ],
})
