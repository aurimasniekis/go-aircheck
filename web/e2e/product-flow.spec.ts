import type { Page } from '@playwright/test'
import { csrf, demoTest as test, expect, goodPage, picture, signIn } from './fixtures'
import { DEMO_ADMIN } from './server'

// What people do with the product. The tests share one server, so each keeps
// to things that no other one changes.
test.beforeEach(({ page }) => signIn(page, DEMO_ADMIN))

test('a watchlist is tried, made, changed and deleted', async ({ page }) => {
  await page.goto('/watchlists')
  await page.getByRole('button', { name: 'New watchlist' }).click()
  const dialog = page.getByRole('dialog', { name: 'New watchlist' })
  await dialog.getByRole('textbox', { name: /^Name/ }).fill('Lighthouses')
  const values = dialog.getByLabel('Condition 1: values')
  await values.fill('švyturys')
  await values.press('Enter')
  await dialog.getByRole('button', { name: 'Try it' }).click()
  await expect(dialog.getByRole('region', { name: 'Result of the trial' })).toContainText(/[1-9]\d* of \d+ upcoming broadcasts fit/)
  await goodPage(page)
  await picture(page, 'flow-watchlist-try')
  await dialog.getByRole('button', { name: 'Create' }).click()
  await page.getByRole('list', { name: 'Watchlists' }).getByRole('link', { name: /Lighthouses/ }).click()
  await expect(page.getByRole('heading', { level: 1, name: 'Lighthouses' })).toBeVisible()
  await expect(page.getByText('Šiaurės švyturys').first()).toBeVisible()
  await page.getByRole('button', { name: 'Edit' }).click()
  await page.getByRole('dialog').getByRole('textbox', { name: /^Name/ }).fill('Every lighthouse')
  await page.getByRole('dialog').getByRole('button', { name: 'Save' }).click()
  await expect(page.getByRole('heading', { level: 1, name: 'Every lighthouse' })).toBeVisible()
  await page.getByRole('button', { name: 'Delete' }).click()
  await page.getByRole('alertdialog').getByRole('button', { name: /Delete/ }).click()
  await expect(page).toHaveURL(/\/watchlists$/)
  await expect(page.getByText('Every lighthouse was deleted')).toBeVisible()
})

test('films with few votes are left out', async ({ page }) => {
  await page.goto('/discover?when=any')
  const main = page.getByRole('main')
  await expect(main.getByRole('link', { name: /Roads of Salt/ }).first()).toBeVisible()
  await page.getByRole('combobox', { name: 'Votes' }).click()
  await page.getByRole('option', { name: '1000+ votes' }).click()
  await expect(page).toHaveURL(/votes=1000/)
  await expect(main.getByRole('link', { name: /Roads of Salt/ })).toHaveCount(0)
  await expect(main.getByRole('link', { name: /Orbit Nine/ }).first()).toBeVisible()
})

test('a film is watched for from its page', async ({ page }) => {
  await page.goto('/discover')
  await page.getByRole('main').getByRole('link', { name: /Roads of Salt/ }).first().click()
  await page.getByRole('button', { name: 'Watch for it' }).click()
  const dialog = page.getByRole('dialog', { name: 'New watchlist' })
  await expect(dialog.getByRole('textbox', { name: /^Name/ })).toHaveValue('Roads of Salt')
  await dialog.getByRole('button', { name: 'Create' }).click()
  await expect(page.getByText('Roads of Salt was saved')).toBeVisible()
  await page.goto('/watchlists')
  await page.getByRole('link', { name: /Roads of Salt/ }).first().click()
  await expect(page.getByRole('heading', { level: 1, name: 'Roads of Salt' })).toBeVisible()
})

test('a wrong match is refused and chosen by hand', async ({ page }) => {
  await page.goto('/settings/metadata-matching?q=Druskos')
  await page.getByRole('button', { name: 'Druskos keliai' }).click()
  const dialog = page.getByRole('dialog', { name: 'Which film or series is this?' })
  await expect(dialog.getByText(/Roads of Salt, \d+% sure/)).toBeVisible()
  await goodPage(page)
  await picture(page, 'flow-match')
  await dialog.getByRole('button', { name: 'This is wrong' }).click()
  await expect(dialog).toBeHidden()
  await expect(page.getByRole('row', { name: /Druskos/ })).toContainText('Refused')
  await page.getByRole('button', { name: 'Druskos keliai' }).click()
  await dialog.getByLabel('Search the metadata providers').fill('Roads of Salt')
  await dialog.getByRole('button', { name: 'Choose Roads of Salt' }).click()
  await expect(page.getByRole('row', { name: /Druskos/ })).toContainText('Chosen')
})

test('channels are filtered, turned on and renamed, and the address keeps the filter', async ({ page }) => {
  await page.goto('/settings/channels')
  await page.getByPlaceholder('Search channels').fill('Laisvalaikis')
  await expect(page).toHaveURL(/q=Laisvalaikis/)
  const row = page.getByRole('row', { name: /Laisvalaikis/ })
  await row.getByRole('checkbox').check()
  await page.getByRole('button', { name: 'Collect', exact: true }).click()
  await expect(page.getByText('One channel will be collected.')).toBeVisible()
  await expect(row).toContainText('Current')
  await row.getByRole('button', { name: /[Aa]ctions/ }).click()
  await page.getByRole('menuitem', { name: 'Edit' }).click()
  await page.getByRole('dialog').getByRole('textbox', { name: /^Name/ }).fill('Laisvalaikis HD')
  await goodPage(page)
  await picture(page, 'flow-channel')
  await page.getByRole('dialog').getByRole('button', { name: 'Save' }).click()
  await expect(page.getByRole('row', { name: /Laisvalaikis HD/ })).toBeVisible()
  await page.reload()
  await expect(page.getByPlaceholder('Search channels')).toHaveValue('Laisvalaikis')
})

test('the song of a moment is found', async ({ page }) => {
  await page.goto('/radio')
  const at = new Date(Date.now() - 86_400_000).toISOString().slice(0, 16)
  await page.getByLabel('Time', { exact: true }).fill(at)
  await expect(page.getByText('Then', { exact: true })).toBeVisible()
})

test('the timeline scrolls both ways and opens a programme', async ({ page }) => {
  await page.goto('/guide/timeline')
  const grid = page.getByRole('region', { name: 'Programme guide' })
  const first = grid.getByRole('link').first()
  await expect(first).toBeVisible()
  const channel = grid.getByRole('listitem').first()
  const before = (await channel.locator('div').first().boundingBox())!.x
  await grid.evaluate((e) => e.scrollBy(-600, 0))
  await expect.poll(async () => (await channel.locator('div').first().boundingBox())!.x).toBe(before)
  await grid.getByRole('link').nth(3).click()
  await expect(page).toHaveURL(/\/guide\/airing\/\d+/)
})

test('a provider that does not work says why', async ({ page }) => {
  await page.goto('/settings/metadata-providers')
  await page.getByRole('button', { name: 'Add a provider' }).click()
  const dialog = page.getByRole('dialog', { name: 'Add a provider' })
  await dialog.getByLabel('Service').selectOption({ label: 'TheTVDB' })
  await dialog.getByRole('button', { name: 'Add', exact: true }).click()
  await expect(dialog.getByText(/does not answer without a key/)).toBeVisible()
  await expect(dialog).toBeVisible()
  await goodPage(page)
  await picture(page, 'flow-provider')
})

test('the history is exported as it is filtered', async ({ page }) => {
  await page.goto('/history?q=Mira')
  await page.getByRole('button', { name: 'Export' }).click()
  const [file] = await Promise.all([page.waitForEvent('download'), page.getByRole('menuitem', { name: 'As CSV' }).click()])
  const text = await (await import('node:fs/promises')).readFile((await file.path())!, 'utf8')
  const lines = text.trim().split('\n')
  expect(lines.length).toBeGreaterThan(10)
  expect(lines.slice(1).every((l) => l.includes('Mira Vale'))).toBe(true)
})

/** Changes a record as somebody else would, while the page has it. */
async function change(page: Page, path: string, edit: (now: Record<string, unknown>) => object) {
  const now = await page.request.get(path)
  const res = await page.request.put(path, { headers: { ...(await csrf(page)), 'If-Match': now.headers()['etag']! }, data: edit((await now.json()) as Record<string, unknown>) })
  expect(res.ok(), await res.text()).toBe(true)
}

test('a watchlist that was changed meanwhile is not saved over', async ({ page }) => {
  await page.goto('/watchlists')
  const made = await page.request.post('/api/v1/watchlists', { headers: await csrf(page), data: { name: 'Ferries', enabled: true, rule: { target: 'television', match: 'all', conditions: [{ field: 'title', op: 'contains', values: ['ferry'] }] } } })
  const path = `/api/v1/watchlists/${((await made.json()) as { id: string }).id}`
  await page.goto(path.replace('/api/v1', ''))
  await page.getByRole('button', { name: 'Edit' }).click()
  const dialog = page.getByRole('dialog', { name: 'Edit Ferries' })
  await dialog.getByRole('textbox', { name: /^Name/ }).fill('Night ferries')
  await change(page, path, (w) => ({ name: 'Harbours', enabled: true, rule: w.rule, slug: w.slug }))
  // The page behind the dialog has the newer one.
  await expect(page.locator('h1')).toHaveText('Harbours')
  await dialog.getByRole('button', { name: 'Save' }).click()
  await expect(dialog.getByRole('alert')).toContainText('Someone else changed this watchlist')
  await expect(dialog.getByRole('textbox', { name: /^Name/ })).toHaveValue('Night ferries')
  expect(await (await page.request.get(path)).json()).toMatchObject({ name: 'Harbours' })
  await picture(page, 'flow-watchlist-conflict')
  await page.request.delete(path, { headers: await csrf(page) })
})

test('a title that was corrected meanwhile is not saved over', async ({ page }) => {
  await page.goto('/discover?when=any')
  await page.getByRole('main').getByRole('link', { name: /Orbit Nine/ }).first().click()
  await expect(page).toHaveURL(/\/discover\/\d+/)
  const path = `/api/v1/media/${page.url().split('/').pop()}`
  await page.getByRole('button', { name: 'Correct' }).click()
  const dialog = page.getByRole('dialog', { name: 'Correct Orbit Nine' })
  await dialog.getByRole('textbox', { name: 'Description' }).fill('Mine')
  await change(page, path, () => ({ title: 'Orbit Ten' }))
  await expect(page.locator('h1')).toHaveText('Orbit Ten')
  await dialog.getByRole('button', { name: 'Save' }).click()
  await expect(dialog.getByRole('alert')).toContainText('Someone else changed this title')
  await expect(dialog.getByRole('textbox', { name: 'Description' })).toHaveValue('Mine')
  expect(await (await page.request.get(path)).json()).toMatchObject({ title: 'Orbit Ten', overrides: { title: 'Orbit Ten' } })
  await picture(page, 'flow-correct-conflict')
  await change(page, path, () => ({}))
})

/** Holds back the answers about single records until the test lets one through. */
async function holdBack(page: Page, records: 'channels' | 'providers') {
  const waiting = new Map<string, () => void>()
  await page.route(new RegExp(`/api/v1/${records}/[^/?]+$`), async (route) => {
    if (route.request().method() !== 'GET') return route.continue()
    await new Promise<void>((release) => waiting.set(route.request().url().split('/').pop()!, release))
    await route.continue()
  })
  return async (id: string) => {
    await expect.poll(() => waiting.has(id)).toBe(true)
    const answered = page.waitForResponse((r) => r.url().endsWith(`/${records}/${id}`))
    waiting.get(id)!()
    waiting.delete(id)
    await (await answered).finished()
    // What the page makes of an answer is not to be waited for when it makes nothing of it.
    await page.waitForTimeout(300)
  }
}

for (const records of ['channels', 'providers'] as const) {
  test(`of two ${records} asked for, only the last one opens`, async ({ page }) => {
    await page.goto(`/settings/${records}`)
    const items = ((await (await page.request.get(`/api/v1/${records}${records === 'providers' ? '?family=broadcast' : ''}`)).json()) as { items: { id: string; name: string }[] }).items
    const [a, b] = [items[0]!, items[1]!]
    const release = await holdBack(page, records)
    const edit = async (r: { name: string }) => {
      if (records === 'channels') {
        await page.getByPlaceholder('Search channels').fill(r.name)
        await page.getByRole('row').filter({ has: page.getByText(r.name, { exact: true }) }).getByRole('button', { name: /[Aa]ctions/ }).click()
      } else await page.getByRole('button', { name: `Actions for ${r.name}` }).click()
      await page.getByRole('menuitem', { name: 'Edit', exact: true }).click()
    }
    const dialog = page.getByRole('dialog')
    // The fields are of the record that the title names.
    const holds = async (r: { name: string }) => {
      if (records === 'providers') await dialog.getByRole('button', { name: 'More' }).click()
      await expect(dialog.getByRole('textbox', { name: /^Name/ })).toHaveValue(r.name)
    }

    // The late answer comes last.
    await edit(a)
    await edit(b)
    await release(b.id)
    await expect(dialog).toHaveAccessibleName(`Edit ${b.name}`)
    await release(a.id)
    await expect(dialog).toHaveAccessibleName(`Edit ${b.name}`)
    await holds(b)
    await dialog.getByRole('button', { name: 'Cancel' }).click()
    await expect(dialog).toHaveCount(0)

    // It comes first.
    await edit(b)
    await edit(a)
    await release(b.id)
    await expect(dialog).toHaveCount(0)
    await release(a.id)
    await expect(dialog).toHaveAccessibleName(`Edit ${a.name}`)
    await holds(a)
    await dialog.getByRole('button', { name: 'Cancel' }).click()
    await expect(dialog).toHaveCount(0)

    // A record that cannot be loaded is said, and nothing opens.
    await page.route(new RegExp(`/api/v1/${records}/${a.id}$`), (route) => route.fulfill({ status: 404, contentType: 'application/problem+json', body: JSON.stringify({ title: 'Not Found', status: 404, detail: 'It is no longer there.' }) }))
    await edit(a)
    await expect(page.getByText('It is no longer there.')).toBeVisible()
    await expect(dialog).toHaveCount(0)
  })
}

test('a dialog that is open is not replaced by one that was asked for before', async ({ page }) => {
  await page.goto('/settings/providers')
  const { items } = (await (await page.request.get('/api/v1/providers?family=broadcast')).json()) as { items: { id: string; name: string }[] }
  const release = await holdBack(page, 'providers')
  await page.getByRole('button', { name: `Actions for ${items[0]!.name}` }).click()
  await page.getByRole('menuitem', { name: 'Edit', exact: true }).click()
  await page.getByRole('button', { name: 'Add a provider' }).click()
  await release(items[0]!.id)
  await expect(page.getByRole('dialog')).toHaveAccessibleName('Add a provider')
})
