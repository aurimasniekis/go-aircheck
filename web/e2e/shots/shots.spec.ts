import { mkdirSync } from 'node:fs'
import path from 'node:path'
import type { Page } from '@playwright/test'
import { csrf, demoTest as test, expect, signIn } from '../fixtures'
import { DEMO_ADMIN } from '../server'

// The real interface with the made-up stations, films and music of cmd/demo.
const out = path.resolve('../docs/public/screenshots')
mkdirSync(out, { recursive: true })

const desktop = { width: 1440, height: 900 }
const phone = { width: 390, height: 844 }

async function shoot(page: Page, name: string, address: string, theme: string, ready?: (page: Page) => Promise<unknown>) {
  await page.goto(address)
  await expect(page.getByRole('heading', { level: 1 })).toBeVisible()
  await ready?.(page)
  await expect(page.locator('[aria-busy="true"]')).toHaveCount(0)
  await expect(page.getByText(/could not be|Something went wrong/)).toHaveCount(0)
  // Pictures below the fold load late and are not waited for.
  await page.waitForFunction(() => [...document.images].every((i) => i.complete || i.getBoundingClientRect().top > innerHeight))
  await page.evaluate(() => document.fonts.ready)
  await page.mouse.move(0, 0)
  await page.screenshot({ path: path.join(out, `${name}-${theme}.png`) })
}

test('pictures', async ({ page, browser, server }, info) => {
  const theme = info.project.name
  await page.setViewportSize(desktop)
  await signIn(page, DEMO_ADMIN)
  const api = page.context().request
  const get = async (p: string) => {
    const r = await api.get(`/api/v1${p}`)
    expect(r.ok(), p).toBeTruthy()
    return r
  }
  // Once an hour the made-up station has the news, which is a poor picture.
  const now = (await (await get('/now-playing')).json()) as { items: { current?: { track: { kind: string } } }[] }
  expect(now.items[0]?.current?.track.kind, 'the station has the news: try again in 4 minutes').toBe('music')
  const general = await get('/settings/general')
  const saved = await api.put('/api/v1/settings/general', {
    data: { instance_name: 'Aircheck', timezone: 'Europe/Vilnius' },
    headers: { ...(await csrf(page)), 'If-Match': general.headers()['etag']! },
  })
  expect(saved.ok(), await saved.text()).toBeTruthy()
  const first = async (p: string) => {
    const { items } = (await (await get(p)).json()) as { items: { id: string | number }[] }
    expect(items[0], p).toBeTruthy()
    return items[0]!.id
  }

  const film = `/discover/${await first('/media?kind=movie&sort=rating&limit=1')}`
  const track = `/radio/tracks/${await first('/tracks?sort=plays&limit=1')}`
  for (const [name, address] of [
    ['home', '/'],
    ['guide', '/guide'],
    ['timeline', '/guide/timeline'],
    ['changes', '/history/changes'],
    ['discover', '/discover'],
    ['film', film],
    ['radio', '/radio'],
    ['track', track],
    ['history', '/history'],
    ['coverage', '/history/coverage'],
    ['statistics', '/statistics'],
    ['statistics-television', '/statistics/television'],
    ['watchlist', `/watchlists/${await first('/watchlists')}`],
    ['channels', '/settings/channels'],
    ['matching', '/settings/metadata-matching'],
  ] as const)
    await shoot(page, name, address, theme)

  const small = await browser.newContext({ baseURL: server.url, viewport: phone, deviceScaleFactor: 2, isMobile: true, hasTouch: true, colorScheme: theme as 'light' | 'dark', storageState: await page.context().storageState(), timezoneId: 'Europe/Vilnius', locale: 'en-GB', reducedMotion: 'reduce' })
  const p = await small.newPage()
  for (const [name, address] of [['phone-home', '/'], ['phone-guide', '/guide'], ['phone-film', film]] as const) await shoot(p, name, address, theme)
  await small.close()
})
