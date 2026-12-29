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
// On a phone the cover is about as far from the time as from the title: a
// little farther, because an iPhone draws the time wider.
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
      expect(Math.round(row.gap!), 'room between the time and the cover').toBeGreaterThanOrEqual(14)
      expect(Math.round(row.gap!), 'room between the time and the cover').toBeLessThanOrEqual(16)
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

test('with data: a link to IMDb, where the number is known', async ({ page }, info) => {
  type Title = { id: number; external_ids: { namespace: string; value: string }[] | null }
  const json = async <T>(path: string) => (await (await page.context().request.get(`/api/v1${path}`)).json()) as T
  const day = new Date(Date.now() + 3_600_000).toISOString()
  const link = page.getByRole('link', { name: 'IMDb' })
  const goes = async (number: string) => {
    await expect(link).toHaveCount(1)
    await expect(link).toHaveAttribute('href', `https://www.imdb.com/title/${number}`)
    await expect(link).toHaveAttribute('target', '_blank')
    await expect(link).toHaveAttribute('rel', 'noreferrer')
    expect((await link.boundingBox())!.height, 'tall enough to touch').toBeGreaterThanOrEqual(24)
  }
  const themes = async (name: string) => {
    for (const colorScheme of ['light', 'dark'] as const) {
      await page.emulateMedia({ colorScheme })
      await goodPage(page)
      await picture(page, `demo-${info.project.name}-imdb-${name}-${colorScheme}`)
    }
  }
  for (const kind of ['movie', 'series']) {
    const { items } = await json<{ items: { id: number }[] }>(`/media?kind=${kind}&when=any&limit=100`)
    const titles = await Promise.all(items.map((m) => json<Title>(`/media/${m.id}`)))
    for (const known of [true, false]) {
      let title: Title | undefined, airing: number | undefined
      for (const t of titles.filter((t) => !!t.external_ids?.some((x) => x.namespace === 'imdb') === known)) {
        airing = (await json<{ items: { id: number }[] | null }>(`/airings?media_id=${t.id}&limit=1&from=${encodeURIComponent(day)}`)).items?.[0]?.id
        title = t
        if (airing) break
      }
      expect(airing, `a ${kind} to come, ${known ? 'with' : 'without'} a number`).toBeTruthy()
      const number = title!.external_ids?.find((x) => x.namespace === 'imdb')?.value
      const name = `${kind}-${known ? 'number' : 'none'}`

      await page.goto(`/discover/${title!.id}`)
      await expect(page.getByRole('heading', { level: 1 })).toBeVisible()
      if (known) {
        await goes(number!)
        await expect(link).toHaveAccessibleName(/^.+ on IMDb \(opens in a new tab\)$/)
        // Near the top: a phone shows it without scrolling.
        await expect(link).toBeInViewport({ ratio: 1 })
        if (info.project.name === 'phone') {
          const top = (await link.boundingBox())!.y
          for (const name of ['Fetch again', 'Correct']) {
            const button = (await page.getByRole('button', { name, exact: true }).boundingBox())!
            expect(top - (button.y + button.height), `room under "${name}"`).toBeGreaterThanOrEqual(12)
          }
        }
      } else await expect(link).toHaveCount(0)
      await themes(`title-${name}`)

      const answered = page.waitForResponse((r) => r.url().endsWith(`/api/v1/media/${title!.id}`))
      await page.goto(`/guide/airing/${airing}`)
      await answered
      if (known) await goes(number!)
      else await expect(link).toHaveCount(0)
      await page.getByText('Which film or series').scrollIntoViewIfNeeded()
      await themes(`airing-${name}`)
    }
  }
})

// The number is asked for apart from the programme.
test('with data: the programme page does not wait or move for the IMDb number', async ({ page }) => {  const day = new Date(Date.now() + 3_600_000).toISOString()
  const list = (await (await page.context().request.get(`/api/v1/airings?category=movie&limit=100&from=${encodeURIComponent(day)}`)).json()) as { items: { id: number; media?: { id: number } }[] }
  let found: { airing: number; media: number } | undefined
  for (const a of list.items) {
    if (!a.media) continue
    const m = (await (await page.context().request.get(`/api/v1/media/${a.media.id}`)).json()) as { external_ids: { namespace: string }[] | null }
    if (!m.external_ids?.some((x) => x.namespace === 'imdb')) continue
    found = { airing: a.id, media: a.media.id }
    break
  }
  expect(found, 'a film to come with a number').toBeTruthy()
  const link = page.getByRole('link', { name: 'IMDb' })
  const below = page.getByText('Which film or series')

  let release = () => {}
  const held = new Promise<void>((resolve) => (release = resolve))
  const address = `**/api/v1/media/${found!.media}`
  await page.route(address, async (route) => {
    await held
    await route.continue()
  })
  await page.goto(`/guide/airing/${found!.airing}`)
  await expect(below).toBeVisible()
  await expect(link).toHaveCount(0)
  const before = (await below.boundingBox())!.y
  release()
  await expect(link).toBeVisible()
  expect((await below.boundingBox())!.y, 'nothing moved').toBe(before)

  // Without a rating the number is all its line has. The poster is taller, so still nothing moves.
  await page.unroute(address)
  await page.route(`**/api/v1/airings/${found!.airing}`, async (route) => {
    const response = await route.fetch()
    const json = (await response.json()) as { media: { rating?: unknown } }
    delete json.media.rating
    await route.fulfill({ response, json })
  })
  const held2 = new Promise<void>((resolve) => (release = resolve))
  await page.route(address, async (route) => {
    await held2
    await route.continue()
  })
  await page.reload()
  await expect(below).toBeVisible()
  await expect(link).toHaveCount(0)
  const unrated = (await below.boundingBox())!.y
  release()
  await expect(link).toBeVisible()
  expect((await below.boundingBox())!.y, 'nothing moved without a rating').toBe(unrated)

  await page.unroute(address)
  await page.route(address, (route) => route.fulfill({ status: 404, contentType: 'application/problem+json', body: '{"title":"Not Found","status":404}' }))
  const refused = page.waitForResponse((r) => r.url().endsWith(`/api/v1/media/${found!.media}`))
  await page.reload()
  await refused
  await expect(below).toBeVisible()
  await expect(link).toHaveCount(0)
  await expect(page.getByText(/could not be|Something went wrong/)).toHaveCount(0)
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

test('a table that could not be reloaded keeps its rows and says so once', async ({ page }, info) => {
  await page.clock.install()
  await page.goto('/radio/tracks')
  const table = page.getByRole('main')
  await expect(table.getByRole('link').first()).toBeVisible()
  const tracks = /\/api\/v1\/tracks(\?|$)/
  await page.route(tracks, (route) => route.fulfill({ status: 409, contentType: 'application/problem+json', body: '{"title":"Conflict","status":409}' }))
  // Some minutes later the connection comes back, and the page loads it again.
  await page.clock.fastForward('10:00')
  await page.evaluate(() => ['offline', 'online'].forEach((type) => window.dispatchEvent(new Event(type))))
  await expect(page.getByText('The tracks could not be loaded')).toHaveCount(1)
  await expect(page.getByText('These rows may be out of date.')).toBeVisible()
  await expect(table.getByRole('link').first()).toBeVisible()
  await goodPage(page)
  await picture(page, `table-reload-failed-${info.project.name}`)
  await page.unroute(tracks)
  await page.getByRole('button', { name: 'Try again' }).click()
  await expect(page.getByText('These rows may be out of date.')).toHaveCount(0)
})

test.describe('the guide timeline', () => {
  const grid = (page: Page) => page.getByRole('region', { name: 'Programme guide' })
  const place = (page: Page) => grid(page).evaluate((e) => ({ left: e.scrollLeft, top: e.scrollTop }))
  const settle = (page: Page) => page.evaluate(() => new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(done))))
  /** Whether a time of the day is shown first: at the left edge, at most half an hour after it. */
  const shows = async (page: Page, hour: number, project: string) => {
    const width = project === 'phone' ? 180 : 240
    const before = hour * width - (await place(page)).left
    return before > 0 && before <= width / 2
  }
  const morning = () => new Date(`${new Date().toISOString().slice(0, 10)}T10:05:00Z`)
  const open = async (page: Page) => {
    await page.goto('/guide/timeline')
    await expect(grid(page).getByRole('link').first()).toBeVisible()
  }
  /** Moves the grid as a reader does, and lets the page notice it. */
  const read = async (page: Page, to: { left: number; top: number }) => {
    await grid(page).evaluate((e, p) => e.scrollTo(p.left, p.top), to)
    await settle(page)
  }

  test('another day opens in the evening', async ({ page }, info) => {
    await page.clock.setFixedTime(morning())
    await open(page)
    await expect.poll(() => shows(page, 10, info.project.name)).toBe(true)
    for (const [button, hour] of [['Day after', 19], ['Day after', 19], ['Day before', 19], ['Day before', 10], ['Day before', 19]] as const) {
      const before = page.url()
      await page.getByRole('button', { name: button }).click()
      await expect(page).not.toHaveURL(before)
      await expect(page.locator('[aria-busy="true"]')).toHaveCount(0)
      await settle(page)
      expect(await shows(page, hour, info.project.name), `${button}, ${page.url()}`).toBe(true)
      // Somebody reads elsewhere before the next step.
      await read(page, { left: 500, top: 0 })
    }
  })

  const left = async (page: Page) => (await place(page)).left
  /** A time today, in the zone of the browser, which is UTC. */
  const today = (time: string) => new Date(`${new Date().toISOString().slice(0, 10)}T${time}Z`)

  test('an untouched grid follows the half hour and midnight', async ({ page }, info) => {
    await page.clock.install({ time: today('23:10:00') })
    await open(page)
    const first = await left(page)
    await page.clock.fastForward('30:00')
    // Near the end of a day the grid stops at its edge, so it may not move.
    await expect.poll(() => left(page)).toBeGreaterThanOrEqual(first)
    await page.clock.fastForward('30:00')
    await expect.poll(() => left(page)).toBe(0)
    await page.clock.fastForward('01:30:00')
    await expect.poll(() => shows(page, 1.5, info.project.name)).toBe(true)
    await page.clock.fastForward('30:00')
    await expect.poll(() => shows(page, 2, info.project.name)).toBe(true)
  })

  test('the clock does not move a grid the reader has moved', async ({ page }) => {
    await page.clock.install({ time: today('23:10:00') })
    await open(page)
    await read(page, { left: 500, top: 0 })
    const line = grid(page).locator('[data-now]')
    const x = () => line.evaluate((e) => (e as HTMLElement).offsetLeft)
    const before = await x()
    await page.clock.fastForward('30:00')
    // The page knows the new time.
    await expect.poll(x).toBeGreaterThan(before)
    await page.clock.runFor(100)
    expect(await left(page)).toBe(500)
    // Midnight: the line is back at the start of the new day.
    await page.clock.fastForward('30:00')
    await expect.poll(x).toBeLessThan(before)
    await expect(page.locator('[aria-busy="true"]')).toHaveCount(0)
    await page.clock.runFor(100)
    expect(await left(page)).toBe(500)
  })

  test('another day left open over midnight stays where it is', async ({ page }, info) => {
    await page.clock.install({ time: today('23:10:00') })
    await open(page)
    await page.getByRole('button', { name: 'Day after' }).click()
    await expect(page).toHaveURL(/day=/)
    await expect(page.locator('[aria-busy="true"]')).toHaveCount(0)
    await expect.poll(() => shows(page, 19, info.project.name)).toBe(true)
    await page.clock.fastForward('01:00:00')
    // The day is now today: the page knows it.
    await expect(grid(page).locator('[data-now]')).toHaveCount(1)
    await page.clock.runFor(100)
    expect(await shows(page, 19, info.project.name)).toBe(true)
  })

  test('a channel without a schedule says so, with its state, in a row as high as the others', async ({ page }) => {
    await page.route('**/api/v1/guide/grid?*', async (route) => {
      const response = await route.fetch()
      const body = (await response.json()) as { rows: { status: string; airings: unknown[] }[] }
      Object.assign(body.rows[0]!, { status: 'stale', airings: [] })
      await route.fulfill({ response, json: body })
    })
    await page.goto('/guide/timeline')
    const rows = grid(page).getByRole('listitem')
    await expect(rows.first().getByText('No schedule for this day')).toBeInViewport()
    await expect(rows.first().getByText('Out of date')).toBeInViewport()
    for (const row of [0, 1]) expect((await rows.nth(row).boundingBox())!.height).toBe(64)
  })

  test('a channel says nothing about a day until its schedule is there', async ({ page }) => {
    await open(page)
    let answer = () => {}
    const held = new Promise<void>((done) => (answer = done))
    await page.route('**/api/v1/guide/grid?*', async (route) => {
      await held
      await route.continue()
    })
    await page.getByRole('button', { name: 'Day after' }).click()
    await expect(page.locator('[aria-busy="true"]')).toHaveCount(1)
    await settle(page)
    await expect(grid(page).getByText('No schedule for this day')).toHaveCount(0)
    answer()
    await expect(page.locator('[aria-busy="true"]')).toHaveCount(0)
  })

  test('a short overlap is drawn as none, a long one takes a lane', async ({ page }, info) => {
    await page.clock.install({ time: today('10:29:00') })
    const yesterday = new Date(today('00:00:00').getTime() - 3_600_000).toISOString()
    const programmes = [
      [
        ['Late', yesterday, today('00:31:00').toISOString()],
        ['Night', today('00:30:00').toISOString(), today('01:30:00').toISOString()],
        ['First', today('09:50:00').toISOString(), today('10:31:00').toISOString()],
        ['Second', today('10:30:00').toISOString(), today('11:00:00').toISOString()],
      ],
      [
        ['Long', today('09:50:00').toISOString(), today('10:50:00').toISOString()],
        ['Within', today('10:30:00').toISOString(), today('11:00:00').toISOString()],
      ],
      [
        ['Outer', today('10:00:00').toISOString(), today('11:02:00').toISOString()],
        ['Brief', today('10:20:00').toISOString(), today('10:30:00').toISOString()],
        ['After', today('11:00:00').toISOString(), today('12:00:00').toISOString()],
      ],
    ]
    await page.route('**/api/v1/guide/grid?*', async (route) => {
      const response = await route.fetch()
      const body = (await response.json()) as { rows: { airings: object[] }[] }
      const like = body.rows.flatMap((r) => r.airings)[0]!
      programmes.forEach((list, row) => (body.rows[row]!.airings = list.map(([title, start_at, end_at], i) => ({ ...like, id: 900_000 + row * 10 + i, title, start_at, end_at }))))
      await route.fulfill({ response, json: body })
    })
    await open(page)
    const rows = grid(page).getByRole('listitem')
    const link = (name: string) => grid(page).getByRole('link', { name: new RegExp(`^${name},`) })
    const box = async (name: string) => (await link(name).boundingBox())!
    const beside = async (a: string, b: string) => {
      const [first, second] = [await box(a), await box(b)]
      expect(second.y).toBe(first.y)
      expect(first.x + first.width).toBeLessThanOrEqual(second.x + 1)
    }

    await expect(link('First')).toHaveAccessibleName(/^First, 09:50 – 10:31/)
    await expect(link('First')).toContainText('09:50 – 10:31')
    await expect(link('Second')).toHaveAccessibleName(/^Second, 10:30 – 11:00/)
    await beside('First', 'Second')
    await expect(rows.nth(0).getByRole('button', { name: /more in/ })).toHaveCount(0)
    // A short one inside does not keep the long one from ending where the next starts.
    await expect(link('After')).toBeVisible()
    await beside('Outer', 'After')
    await picture(page, `timeline-overlap-${info.project.name}`)

    // The tint goes to the next programme with the clock.
    await expect(link('First')).toHaveClass(/bg-linear-to-r/)
    await expect(link('Second')).not.toHaveClass(/bg-linear-to-r/)
    await page.clock.fastForward('03:00')
    await expect(link('Second')).toHaveClass(/bg-linear-to-r/)
    await expect(link('First')).not.toHaveClass(/bg-linear-to-r/)

    // One lane fits on a phone, two with a mouse.
    if (info.project.name === 'phone') await expect(rows.nth(1).getByRole('button', { name: /\+1 more in/ })).toBeVisible()
    else expect((await box('Within')).y).toBeGreaterThan((await box('Long')).y)

    // One that began yesterday keeps its days.
    await read(page, { left: 0, top: 0 })
    const dated = /^Late, \w{3} \d+ \w{3} 23:00 – \w{3} \d+ \w{3} 00:31/
    await expect(link('Late')).toHaveAccessibleName(dated)
    await beside('Late', 'Night')
  })

  test('back to today returns to the place, and the clock leaves it there', async ({ page }) => {
    await page.clock.install({ time: today('10:10:00') })
    await open(page)
    const moved = { left: 1000, top: 40 }
    await read(page, moved)
    // A click of the page's own, which scrolls nothing first.
    await grid(page).evaluate((e) => {
      const box = e.getBoundingClientRect()
      const link = [...e.querySelectorAll('a')].find((a) => a.getBoundingClientRect().right > box.left + box.width / 2 && a.getBoundingClientRect().top > box.top + 40)!
      link.click()
    })
    await expect(page).toHaveURL(/\/guide\/airing\/\d+/)
    await page.goBack()
    await expect(grid(page).getByRole('link').first()).toBeVisible()
    await expect.poll(() => place(page)).toEqual(moved)
    await page.clock.fastForward('30:00')
    await page.clock.runFor(100)
    expect(await place(page)).toEqual(moved)
  })

  test('turning a phone and back leaves a moved grid where it was', async ({ page }, info) => {
    test.skip(info.project.name !== 'phone', 'only a phone is turned')
    await page.clock.install({ time: today('23:10:00') })
    await open(page)
    const upright = page.viewportSize()!
    const turnAndBack = async () => {
      // Lying, an hour is wider, so the same time is at another position.
      await page.setViewportSize({ width: upright.height + 200, height: upright.width })
      await expect.poll(() => left(page)).toBeGreaterThan(600)
      await page.setViewportSize(upright)
      await expect.poll(() => left(page)).toBeGreaterThanOrEqual(499)
      await expect.poll(() => left(page)).toBeLessThanOrEqual(501)
    }
    await read(page, { left: 500, top: 0 })
    await turnAndBack()
    // Also the position that the page itself keeps over midnight.
    await page.clock.fastForward('01:00:00')
    await expect(page.locator('[aria-busy="true"]')).toHaveCount(0)
    await page.clock.runFor(100)
    await expect.poll(() => left(page)).toBeGreaterThanOrEqual(499)
    // For 150 ms a scroll of the grid's own still counts as the reader's.
    await settle(page)
    await page.clock.runFor(200)
    await turnAndBack()
  })

  test('a phone turned late in the day goes on following the clock', async ({ page }, info) => {
    test.skip(info.project.name !== 'phone', 'only a phone is turned')
    await page.clock.install({ time: today('22:00:00') })
    await open(page)
    const upright = page.viewportSize()!
    await expect.poll(() => shows(page, 22, 'phone')).toBe(true)
    // Lying, the view is wide and the day ends before the present time gets to its place.
    await page.setViewportSize({ width: upright.height + 200, height: upright.width })
    await expect.poll(() => grid(page).evaluate((e) => e.scrollWidth - e.clientWidth - e.scrollLeft)).toBeLessThanOrEqual(1)
    await settle(page)
    await page.clock.runFor(200)
    await page.setViewportSize(upright)
    await expect.poll(() => shows(page, 22, 'phone')).toBe(true)
    // Midnight, where the page has its own say about the position, and then the new day.
    await page.clock.fastForward('02:00:00')
    await expect.poll(() => left(page)).toBe(0)
    await expect(page.locator('[aria-busy="true"]')).toHaveCount(0)
    await page.clock.fastForward('01:30:00')
    await expect.poll(() => shows(page, 1.5, 'phone')).toBe(true)
  })

  test('back returns to where the reader was', async ({ page }) => {
    await open(page)
    await page.getByRole('button', { name: 'Day after' }).click()
    await expect(page).toHaveURL(/day=/)
    await expect(page.locator('[aria-busy="true"]')).toHaveCount(0)
    await settle(page)
    const read_ = { left: 1000, top: 40 }
    await read(page, read_)
    expect(await place(page)).toEqual(read_)
    // A click of the page's own, which scrolls nothing first.
    await grid(page).evaluate((e) => {
      const box = e.getBoundingClientRect()
      const link = [...e.querySelectorAll('a')].find((a) => a.getBoundingClientRect().right > box.left + box.width / 2 && a.getBoundingClientRect().top > box.top + 40)!
      link.click()
    })
    await expect(page).toHaveURL(/\/guide\/airing\/\d+/)
    await page.goBack()
    await expect(grid(page).getByRole('link').first()).toBeVisible()
    await expect.poll(() => place(page)).toEqual(read_)
  })
})
