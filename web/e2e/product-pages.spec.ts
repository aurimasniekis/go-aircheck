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

// The time column of a playback list is as wide with older days in it as with today only, on the track page too.
test('the time column is as wide with older days as with today', async ({ page }, info) => {
  const api = async (path: string) => (await (await page.context().request.get(`/api/v1${path}`)).json()) as { items: { id: number; title: string; plays: number; first_play_at: string; last_play_at: string }[] }
  // Plays on the last day and on earlier ones, so that one list holds both.
  const track = (await api('/tracks?sort=plays&limit=100')).items
    .filter((t) => t.first_play_at.slice(0, 10) < t.last_play_at.slice(0, 10))
    .sort((a, b) => a.plays - b.plays)[0]
  expect(track, 'a track played on more than one day').toBeTruthy()
  // Today in the browser is the track's last day, also right after midnight.
  await page.clock.setFixedTime(track!.last_play_at)
  const title = encodeURIComponent(track!.title)
  const open = async (path: string) => {
    await page.goto(path)
    await expect(page.locator('tbody tr').first()).toBeVisible()
    await goodPage(page)
    const cells = page.locator('tbody tr td:first-child')
    const withDay = await cells.evaluateAll((list) => list.filter((cell) => [...cell.querySelectorAll('span')].some((s) => s.checkVisibility() && /^[A-Z][a-z]{2} \d{1,2} [A-Z][a-z]{2},?$/.test((s.textContent ?? '').trim()))).length)
    const box = await page.getByRole('table').boundingBox()
    return {
      rows: await cells.count(),
      withDay,
      width: await page.getByRole('columnheader', { name: 'Started', exact: true }).evaluate((e) => e.getBoundingClientRect().width),
      right: box!.x + box!.width,
    }
  }
  const todayOnly = await open(`/history?q=${title}&period=day`)
  const mixed = await open(`/history?q=${title}`)
  const withoutTrack = await open(`/radio/tracks/${track!.id}`)
  expect(todayOnly.rows, 'rows of today').toBeGreaterThan(0)
  expect(mixed.rows, 'rows of today and earlier').toBeGreaterThan(todayOnly.rows)
  // A desktop sizes the column to its text, as before. A phone has one width.
  if (info.project.name === 'phone') {
    expect(todayOnly.withDay, 'a phone shows no day of today').toBe(0)
    expect(mixed.withDay, 'a phone shows the day of earlier rows').toBeGreaterThan(0)
    expect(withoutTrack.withDay, 'the track page shows the day of earlier rows').toBeGreaterThan(0)
    expect(Math.abs(mixed.width - todayOnly.width), 'width with older days').toBeLessThanOrEqual(1)
  }
  for (const o of [todayOnly, mixed, withoutTrack]) expect(o.right, 'the table is inside the screen').toBeLessThanOrEqual(page.viewportSize()!.width)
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

// On a phone the picker's own Reset leaves the field as it was: Clear empties it.
test('the time of a song is cleared, and another one asked', async ({ page }, info) => {
  await page.goto('/radio')
  const time = page.getByLabel('Time', { exact: true })
  const clear = page.getByRole('button', { name: 'Clear the time' })
  await expect(clear).toHaveCount(0)
  const station = page.getByLabel('Station', { exact: true })
  const offLine = async () => Math.abs((await time.boundingBox())!.y - (await station.boundingBox())!.y)
  await time.fill(new Date(Date.now() - 86_400_000).toISOString().slice(0, 16))
  await expect(page.getByText('Then', { exact: true })).toBeVisible()
  await expect(clear).toBeVisible()
  // A finger needs 44 px. A desktop keeps the two fields side by side, in line.
  if (info.project.name === 'phone') expect((await clear.boundingBox())!.height).toBeGreaterThanOrEqual(44)
  else expect(await offLine(), 'Time in line with Station').toBeLessThanOrEqual(1)
  await goodPage(page)
  await picture(page, `demo-${info.project.name}-radio-time`)
  await clear.click()
  await expect(time).toHaveValue('')
  // Not on the field: there an iPhone would likely open its picker.
  await expect(page.getByRole('group', { name: 'When you heard it' })).toBeFocused()
  await expect(page.getByText('Then', { exact: true })).toHaveCount(0)
  await expect(clear).toHaveCount(0)
  await goodPage(page)
  await page.keyboard.press('Tab')
  await expect(time).toBeFocused()
  await time.fill(new Date(Date.now() - 2 * 86_400_000).toISOString().slice(0, 16))
  await expect(page.getByText('Then', { exact: true })).toBeVisible()
})
