import type { Page } from '@playwright/test'
import { demoTest as test, expect, goodPage, picture, signIn } from './fixtures'
import { DEMO_ADMIN } from './server'

// The pages of the product, with the made-up data of cmd/demo.
const get = async (page: Page, path: string) => (await (await page.context().request.get(`/api/v1${path}`)).json()) as { items: { id: string | number }[] }

test.beforeEach(({ page }) => signIn(page, DEMO_ADMIN))

const pages: Record<string, string[]> = {
  home: ['/'],
  guide: ['/guide', '/guide/timeline', '/guide/agenda'],
  radio: ['/radio', '/radio/tracks', '/radio/artists', '/radio/programs'],
  history: ['/history', '/history/broadcasts', '/history/changes', '/history/coverage'],
  statistics: ['/statistics', '/statistics/television'],
  discover: ['/discover', '/discover/people', '/watchlists'],
  settings: ['/settings/providers', '/settings/channels', '/settings/collection', '/settings/metadata-providers', '/settings/metadata-matching', '/settings/token-access', '/settings/about'],
}
for (const [name, paths] of Object.entries(pages))
  test(`with data: ${name}`, async ({ page }, info) => {
    for (const path of paths) {
      await page.goto(path)
      await expect(page.getByRole('heading').first()).toBeVisible()
      await goodPage(page)
      await expect.soft(page.getByText(/could not be|Something went wrong/), path).toHaveCount(0)
      await picture(page, `demo-${info.project.name}${path === '/' ? '-home' : path.replaceAll('/', '-')}`)
    }
  })

// The server sends shares as percent already, not as fractions.
test('with data: the share of repeats', async ({ page }) => {
  await page.goto('/statistics')
  const card = page.getByText('of all plays', { exact: true }).locator('xpath=../..')
  await expect(card).toHaveText(/^Repeats(100|\d{1,2})%of all plays$/)
})

test('with data: one of each', async ({ page }, info) => {
  const first = async (path: string) => {
    const id = (await get(page, path)).items[0]?.id
    expect(id, path).toBeTruthy()
    return id
  }
  const day = new Date(Date.now() + 3_600_000).toISOString()
  for (const [name, path] of [
    ['track', `/radio/tracks/${await first('/tracks?sort=plays&limit=1')}`],
    ['artist', `/radio/artists/${await first('/artists?sort=plays&limit=1')}`],
    ['program', `/radio/programs/${await first('/radio-programs')}`],
    ['media', `/discover/${await first('/media?kind=movie&limit=1')}`],
    ['series', `/discover/${await first('/media?kind=series&limit=1')}`],
    ['person', `/discover/people/${await first('/people?q=mia')}`],
    ['airing', `/guide/airing/${await first(`/airings?category=movie&limit=1&from=${encodeURIComponent(day)}`)}`],
    ['watchlist', `/watchlists/${await first('/watchlists')}`],
  ]) {
    await page.goto(path!)
    await expect(page.getByRole('heading', { level: 1 })).toBeVisible()
    await goodPage(page)
    await expect.soft(page.getByText(/could not be|Something went wrong/), path).toHaveCount(0)
    await picture(page, `demo-${info.project.name}-one-${name}`)
  }
})
