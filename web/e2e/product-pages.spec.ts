import type { Page } from '@playwright/test'
import { csrf, demoTest as test, expect, goodPage, picture, signIn } from './fixtures'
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
// On a phone the cover is about as far from the time as from the title.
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
    const withDay = await cells.evaluateAll((list) => list.filter((cell) => [...cell.querySelectorAll('span')].some((s) => s.checkVisibility() && /^([A-Z][a-z]{2} )?\d{1,2} [A-Z][a-z]{2,3},?$/.test((s.textContent ?? '').trim()))).length)
    const box = await page.getByRole('table').boundingBox()
    // On a phone: the room from a time to its cover and from the cover to the
    // title, and whether every day and time fits the box on one line.
    const fit = await page.locator('tbody tr').evaluateAll((list) =>
      list.map((row) => {
        const started = row.querySelector('td')!.firstElementChild as HTMLElement
        const text = (e: Element) => {
          const r = document.createRange()
          r.selectNodeContents(e)
          return r.getBoundingClientRect()
        }
        const [day, time] = [started.firstElementChild as HTMLElement, started.lastElementChild!]
        const cover = row.children[1]!.firstElementChild?.firstElementChild
        // The widest a day gets: no other month is as long as Sept.
        const shown = day.checkVisibility()
        if (shown) day.lastElementChild!.textContent = '28 Sept'
        return {
          today: !shown,
          gap: cover ? cover.getBoundingClientRect().left - text(time).right : undefined,
          titleGap: cover ? cover.nextElementSibling!.getBoundingClientRect().left - cover.getBoundingClientRect().right : undefined,
          over: Math.max(...[...(shown ? [day.lastElementChild!] : []), time].map((e) => text(e).width - started.getBoundingClientRect().width)),
          lines: shown ? text(day.lastElementChild!).height / parseFloat(getComputedStyle(day).lineHeight) : 1,
        }
      }),
    )
    // Between the words of the first two headings.
    const headings = await page.locator('thead th').evaluateAll((list) => {
      const [first, second] = list
        .filter((e) => e.checkVisibility() && e.textContent)
        .map((e) => {
          const r = document.createRange()
          r.selectNodeContents(e)
          return r.getBoundingClientRect()
        })
      return second ? second.left - first!.right : undefined
    })
    return {
      headings,
      fit,
      rows: await cells.count(),
      withDay,
      width: await page.getByRole('columnheader', { name: 'Started', exact: true }).evaluate((e) => e.getBoundingClientRect().width),
      right: box!.x + box!.width,
    }
  }
  const todayOnly = await open(`/history?q=${title}&period=day`)
  const mixed = await open(`/history?q=${title}`)
  const withoutTrack = await open(`/radio/tracks/${track!.id}`)
  if (info.project.name === 'phone') {
    for (const row of [...todayOnly.fit, ...mixed.fit, ...withoutTrack.fit]) {
      expect(row.over, 'day and time fit their box').toBeLessThanOrEqual(0)
      expect(row.lines, 'the day is on one line').toBeLessThan(1.5)
    }
    for (const row of todayOnly.fit) expect(row.today, 'a row of today').toBe(true)
    // The track page has no cover and no second column here.
    for (const row of [...todayOnly.fit, ...mixed.fit]) {
      expect(Math.round(row.gap!), 'room between the time and the cover').toBeGreaterThanOrEqual(11)
      expect(Math.round(row.gap!), 'room between the time and the cover').toBeLessThanOrEqual(13)
      expect(Math.round(row.titleGap!), 'room between the cover and the title').toBeGreaterThanOrEqual(11)
    }
    for (const o of [todayOnly, mixed]) expect(o.headings, 'room between the headings').toBeGreaterThanOrEqual(8)
    // Pictures with rows of both kinds.
    await page.goto(`/history?q=${title}`)
    await expect(page.locator('tbody tr').first()).toBeVisible()
    const older = todayOnly.rows - 1 // the last rows of today, and earlier ones below
    await page.locator('tbody tr').nth(older).evaluate((e) => e.scrollIntoView({ block: 'center' }))
    await picture(page, 'demo-phone-history-days-and-today')
    await page.goto('/radio')
    await expect(page.locator('tbody tr').first()).toBeVisible()
    await page.getByRole('heading', { name: 'Just played' }).evaluate((e) => e.scrollIntoView())
    await picture(page, 'demo-phone-just-played')
  }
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

// The browser is in New York, the installation in Vilnius.
test.describe('away from the time zone of the installation', () => {
  const zone = 'Europe/Vilnius'
  test.use({ timezoneId: 'America/New_York' })

  const setZone = async (page: Page, timezone: string) => {
    const { request } = page.context()
    const etag = (await request.get('/api/v1/settings/general')).headers()['etag']!
    const r = await request.put('/api/v1/settings/general', { headers: { ...(await csrf(page)), 'If-Match': etag }, data: { instance_name: 'Demo', timezone } })
    expect(r.ok(), await r.text()).toBe(true)
  }
  test.beforeEach(({ page }) => setZone(page, zone))
  // Other tests share the server.
  test.afterEach(({ page }) => setZone(page, ''))

  test('a time is typed and shown in the zone of the installation', async ({ page }, info) => {
    await page.goto('/radio')
    const station = await page.getByLabel('Station', { exact: true }).inputValue()
    const list = (await (await page.context().request.get(`/api/v1/playbacks?channel=${station}&limit=200`)).json()) as { items: { started_at: string; track: { title: string } }[] }
    // An hour or more back: nothing new is recorded around it.
    const song = list.items.find((p) => Date.now() - Date.parse(p.started_at) > 3_600_000)!
    const parts = (ms: number, options: Intl.DateTimeFormatOptions) =>
      Object.fromEntries(new Intl.DateTimeFormat('en-GB', { timeZone: zone, hourCycle: 'h23', ...options }).formatToParts(ms).map((p) => [p.type, p.value]))
    // The minute after it started: a field has no seconds.
    const t = parts(Date.parse(song.started_at) + 60_000, { year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit' })
    await page.getByLabel('Time', { exact: true }).fill(`${t.year}-${t.month}-${t.day}T${t.hour}:${t.minute}`)

    const then = page.getByRole('listitem').filter({ has: page.getByText('Then', { exact: true }) })
    await expect(then).toContainText(song.track.title)
    const s = parts(Date.parse(song.started_at), { weekday: 'short', day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit' })
    // A phone shows the time, and under it the day without its weekday.
    if (info.project.name === 'phone') await expect(then).toContainText(`${s.hour}:${s.minute}`, { useInnerText: true })
    else await expect(then).toContainText(`${s.weekday} ${s.day} ${s.month}, ${s.hour}:${s.minute}`, { useInnerText: true })
    // The field says which zone it reads.
    await expect(page.getByText(`(${zone})`)).toBeVisible()

    await goodPage(page)
    await picture(page, `demo-${info.project.name}-radio-time-zone`)
  })
})

test('the time of a song is cleared, and another one asked', async ({ page }, info) => {
  const phone = info.project.name === 'phone'
  await page.goto('/radio')
  const time = page.getByLabel('Time', { exact: true })
  const clear = page.getByRole('button', { name: 'Clear the time' })
  await expect(clear).toHaveCount(0)
  const station = page.getByLabel('Station', { exact: true })
  await time.fill(new Date(Date.now() - 86_400_000).toISOString().slice(0, 16))
  await expect(page.getByText('Then', { exact: true })).toBeVisible()
  await expect(clear).toBeVisible()
  // A desktop keeps the two fields side by side, in line.
  if (!phone) expect(Math.abs((await time.boundingBox())!.y - (await station.boundingBox())!.y), 'Time in line with Station').toBeLessThanOrEqual(1)
  await goodPage(page)
  await picture(page, `demo-${info.project.name}-radio-time`)
  // As after closing the picker: the field no longer has the focus. (The
  // button does not take the focus from a field that has it.)
  await time.blur()
  await (phone ? clear.tap() : clear.click())
  await expect(time).toHaveValue('')
  await expect(page.getByText('Then', { exact: true })).toHaveCount(0)
  await expect(clear).toHaveCount(0)
  // After a tap the focus stays off the field: an iPhone would likely open its
  // picker, which writes the current time. A mouse keeps it in the field.
  if (phone) await expect(time).not.toBeFocused()
  else await expect(time).toBeFocused()
  await goodPage(page)
  await time.fill(new Date(Date.now() - 2 * 86_400_000).toISOString().slice(0, 16))
  await expect(page.getByText('Then', { exact: true })).toBeVisible()
})

// Before, Then and After line up, and on a phone the time leaves the titles room.
test('the rows of a song of a moment line up', async ({ page }, info) => {
  await page.goto('/radio')
  await page.getByLabel('Time', { exact: true }).fill(new Date(Date.now() - 86_400_000).toISOString().slice(0, 16))
  const rows = page.getByRole('listitem').filter({ has: page.getByText(/^(Before|Then|After)$/) })
  await expect(rows).toHaveCount(3)
  const boxes = await rows.evaluateAll((list) =>
    list.map((row) => {
      const [, cover, title, started] = [...row.children].map((e) => e.getBoundingClientRect())
      return { cover: cover!.left, room: started!.left - title!.left, started: started!.width }
    }),
  )
  for (const b of boxes) expect(Math.abs(b.cover - boxes[0]!.cover), 'the covers start at the same place').toBeLessThanOrEqual(0.5)
  if (info.project.name === 'phone') {
    for (const b of boxes) {
      expect(b.started, 'the day is under the time, not beside it').toBeLessThanOrEqual(44)
      expect(b.room, 'room for the title').toBeGreaterThanOrEqual(140)
    }
  }
  await goodPage(page)
  await rows.nth(1).evaluate((e) => e.scrollIntoView({ block: 'center' }))
  await picture(page, `demo-${info.project.name}-radio-song-rows`)
})

test('the days of the history are cleared', async ({ page }, info) => {
  const then = new Date(Date.now() - 10 * 86_400_000)
  const day = then.toISOString().slice(0, 10)
  // As the list writes it: Sat 26 Dec
  const name = new Intl.DateTimeFormat('en-GB', { timeZone: 'UTC', weekday: 'short', day: 'numeric', month: 'short' }).format(then).replace(',', '')
  await page.goto(`/history?period=own&from=${day}&to=${day}`)
  const newest = page.getByRole('table', { name: 'Playbacks' }).locator('tbody tr').first()
  await expect(newest).toContainText(name)
  await goodPage(page)
  await picture(page, `demo-${info.project.name}-history-days`)
  await page.getByRole('button', { name: 'Clear to date' }).click()
  await page.getByRole('button', { name: 'Clear from date' }).click()
  await expect(page).not.toHaveURL(/[?&](from|to)=/)
  await expect(newest).not.toContainText(name)
  await goodPage(page)
})
