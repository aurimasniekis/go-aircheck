import type { Page } from '@playwright/test'
import { csrf, demoTest as test, expect, goodPage, picture, signIn } from './fixtures'
import { DEMO_ADMIN } from './server'

// What people do with the product. The tests share one server, so each keeps
// to things that no other one changes.
test.beforeEach(({ page }) => signIn(page, DEMO_ADMIN))

/** A picture of the page as it is, and one as wide as a phone. */
const pictures = async (page: Page, name: string) => {
  const size = page.viewportSize()!
  await goodPage(page)
  await picture(page, `flow-${name}`)
  await page.setViewportSize({ width: 390, height: 844 })
  await goodPage(page)
  await picture(page, `flow-${name}-390`)
  await page.setViewportSize(size)
}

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

test('a refused watchlist name takes the focus and keeps its message until it changes', async ({ page }) => {
  await page.route(/\/api\/v1\/watchlists$/, (route) =>
    route.request().method() === 'POST'
      ? route.fulfill({ status: 422, contentType: 'application/problem+json', body: JSON.stringify({ title: 'Unprocessable Entity', status: 422, errors: [{ field: 'body.name', message: 'This name is not accepted' }] }) })
      : route.fallback(),
  )
  await page.goto('/watchlists')
  await page.getByRole('button', { name: 'New watchlist' }).click()
  const dialog = page.getByRole('dialog', { name: 'New watchlist' })
  const name = dialog.getByRole('textbox', { name: /^Name/ })
  await name.fill('Refused')
  await dialog.getByRole('button', { name: 'Create' }).click()
  await expect(name).toBeFocused()
  await expect(dialog.getByText('This name is not accepted')).toHaveCount(1)
  await name.blur()
  await expect(dialog.getByText('This name is not accepted')).toBeVisible()
  await name.fill('Refused no more')
  await expect(dialog.getByText('This name is not accepted')).toHaveCount(0)
})

test('a refused watchlist name takes the focus only from a reader who has not gone on', async ({ page }) => {
  let answer: (() => void) | undefined
  await page.route(/\/api\/v1\/watchlists$/, async (route) => {
    if (route.request().method() !== 'POST') return route.fallback()
    await new Promise<void>((release) => (answer = release))
    await route.fulfill({ status: 422, contentType: 'application/problem+json', body: JSON.stringify({ title: 'Unprocessable Entity', status: 422, errors: [{ field: 'body.name', message: 'This name is not accepted' }] }) })
  })
  await page.goto('/watchlists')
  await page.getByRole('button', { name: 'New watchlist' }).click()
  const dialog = page.getByRole('dialog', { name: 'New watchlist' })
  const name = dialog.getByRole('textbox', { name: /^Name/ })
  const quiet = dialog.getByRole('textbox', { name: 'Stay quiet for' })
  const message = dialog.getByText('This name is not accepted')
  const refuse = async () => {
    await expect.poll(() => !!answer).toBe(true)
    answer!()
    answer = undefined
    await expect(message).toBeVisible()
    // The focus would move in the frame after the message is drawn.
    await page.evaluate(() => new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(done))))
  }

  // On to Cancel, then to another field, while the answer is awaited.
  for (const next of [dialog.getByRole('button', { name: 'Cancel' }), quiet]) {
    await name.fill(`Refused ${await next.evaluate((e) => e.tagName)}`)
    await dialog.getByRole('button', { name: 'Create' }).click()
    await next.focus()
    await refuse()
    await expect(next).toBeFocused()
  }

  // Sent with Enter from another field, which the reader has not left.
  await name.fill('Refused again')
  await quiet.press('Enter')
  await refuse()
  await expect(name).toBeFocused()

  // The same, but the reader types on there.
  await name.fill('Refused once more')
  await quiet.press('Enter')
  await quiet.pressSequentially('15')
  await refuse()
  await expect(quiet).toBeFocused()
  await expect(quiet).toHaveValue('15')
})

test('what was entered for one service is not sent for the next one', async ({ page }) => {
  const sent: Record<string, unknown>[] = []
  await page.route(/\/api\/v1\/providers$/, (route) => {
    if (route.request().method() !== 'POST') return route.fallback()
    sent.push(route.request().postDataJSON() as Record<string, unknown>)
    return route.fulfill({ status: 409, contentType: 'application/problem+json', body: JSON.stringify({ title: 'Conflict', status: 409, detail: 'Not this time' }) })
  })
  await page.goto('/settings/providers')
  await page.getByRole('button', { name: 'Add a provider' }).click()
  const dialog = page.getByRole('dialog', { name: 'Add a provider' })
  const service = dialog.getByRole('combobox', { name: 'Service' })
  const add = dialog.getByRole('button', { name: 'Add', exact: true })
  const key = dialog.getByLabel('API key (optional)', { exact: true })
  const every = dialog.getByRole('textbox', { name: 'Ask every' })

  await service.selectOption('power_hit_radio')
  await dialog.getByRole('button', { name: 'More' }).click()
  await every.fill('600')
  await service.selectOption('tv24')
  await add.click()
  await expect.poll(() => sent.length).toBe(1)
  expect(sent[0]).toMatchObject({ type: 'tv24', interval_seconds: 0 })

  await key.fill('a-key-of-tv24')
  await service.selectOption('power_hit_radio')
  await expect(every).toHaveValue('')
  await add.click()
  await expect.poll(() => sent.length).toBe(2)
  expect(sent[1]).toMatchObject({ type: 'power_hit_radio', interval_seconds: 0 })
  expect(sent[1]).not.toHaveProperty('secret')
  await service.selectOption('tv24')
  await expect(key).toHaveValue('')
})

test('More stays open while a number under it is only partly typed', async ({ page }) => {
  const sent: string[] = []
  page.on('request', (r) => r.method() === 'POST' && r.url().endsWith('/api/v1/providers') && sent.push(r.url()))
  await page.goto('/settings/providers')
  await page.getByRole('button', { name: 'Add a provider' }).click()
  const dialog = page.getByRole('dialog', { name: 'Add a provider' })
  await dialog.getByRole('combobox', { name: 'Service' }).selectOption('power_hit_radio')
  const more = dialog.getByRole('button', { name: 'More' })
  const every = dialog.getByRole('textbox', { name: 'Ask every' })
  await more.click()
  // A whole number first, then a sign alone in its place.
  await every.fill('600')
  await every.fill('-')
  await more.click()
  await expect(every).toHaveValue('-')
  await expect(every).toBeFocused()
  await expect(dialog.getByText('Complete the number, or clear it')).toBeVisible()
  await goodPage(page)
  await picture(page, 'flow-provider-incomplete')
  await dialog.getByRole('button', { name: 'Add', exact: true }).click()
  expect(sent).toEqual([])
  await every.fill('900')
  await more.click()
  await expect(every).toHaveCount(0)
})

test('a refused field under More is shown and takes the focus', async ({ page }) => {
  await page.route(/\/api\/v1\/providers$/, (route) =>
    route.request().method() === 'POST'
      ? route.fulfill({ status: 422, contentType: 'application/problem+json', body: JSON.stringify({ title: 'Unprocessable Entity', status: 422, errors: [{ field: 'body.slug', message: 'This short name is taken' }] }) })
      : route.fallback(),
  )
  await page.goto('/settings/providers')
  await page.getByRole('button', { name: 'Add a provider' }).click()
  const dialog = page.getByRole('dialog', { name: 'Add a provider' })
  const more = dialog.getByRole('button', { name: 'More' })
  const slug = dialog.getByRole('textbox', { name: 'Short name' })
  await expect(slug).toHaveCount(0)
  // A second time after the reader closed it again.
  for (let send = 0; send < 2; send++) {
    await dialog.getByRole('button', { name: 'Add', exact: true }).click()
    await expect(slug).toBeFocused()
    await expect(dialog.getByText('This short name is taken')).toBeInViewport()
    await more.click()
    await expect(slug).toHaveCount(0)
  }
})

test('a refusal of a field that the service does not show is said above the form', async ({ page }) => {
  const { items: types } = (await (await page.request.get('/api/v1/provider-types')).json()) as { items: { id: string; name: string; family: string; default_interval_seconds: number; regions?: unknown[] }[] }
  const first = types.filter((t) => t.family === 'broadcast')[0]!
  const other = types.find((t) => t.family === 'broadcast' && !!t.regions?.length !== !!first.regions?.length)!
  const hidden = first.regions?.length ? other : first
  await page.route(/\/api\/v1\/providers$/, (route) =>
    route.request().method() === 'POST'
      ? route.fulfill({ status: 422, contentType: 'application/problem+json', body: JSON.stringify({ title: 'Unprocessable Entity', status: 422, errors: [{ field: 'body.regions', message: 'This region is not known' }] }) })
      : route.fallback(),
  )
  await page.goto('/settings/providers')
  await page.getByRole('button', { name: 'Add a provider' }).click()
  const dialog = page.getByRole('dialog', { name: 'Add a provider' })
  const service = dialog.getByRole('combobox', { name: 'Service' })
  const add = dialog.getByRole('button', { name: 'Add', exact: true })

  // A change of the service changes where it is said.
  const shown = first.regions?.length ? first : other
  await service.selectOption(shown.id)
  await add.click()
  await expect(dialog.getByText('This region is not known')).toBeVisible()
  await expect(dialog.getByText('regions: This region is not known')).toHaveCount(0)
  await service.selectOption(hidden.id)
  await add.click()
  await expect(dialog.getByText('regions: This region is not known')).toBeVisible()
})

test('a partly filled number keeps a watchlist from being tried or made', async ({ page }) => {
  const sent: string[] = []
  page.on('request', (r) => r.method() !== 'GET' && r.url().includes('/api/v1/watchlists') && sent.push(r.url()))
  await page.goto('/watchlists')
  await page.getByRole('button', { name: 'New watchlist' }).click()
  const dialog = page.getByRole('dialog', { name: 'New watchlist' })
  await dialog.getByRole('textbox', { name: /^Name/ }).fill('Half a number')
  const quiet = dialog.getByRole('textbox', { name: 'Stay quiet for' })
  const message = dialog.getByText('Complete the number, or clear it')

  // A sign alone is no number yet. Nothing is said before something is sent.
  await quiet.fill('-')
  await expect(message).toHaveCount(0)
  for (const send of ['Create', 'Try it']) {
    await dialog.getByRole('button', { name: send }).click()
    await expect(message).toBeVisible()
    await expect(quiet).toBeFocused()
    await quiet.blur()
  }
  await expect(message).toBeInViewport()
  await pictures(page, 'watchlist-incomplete')
  await quiet.press('Enter')
  expect(sent).toEqual([])

  await quiet.fill('')
  await expect(message).toHaveCount(0)

  // The value of a condition has no label above it to carry the message.
  await dialog.getByRole('combobox', { name: 'Condition 1: what' }).selectOption('rating')
  await dialog.getByRole('textbox', { name: 'Condition 1: value' }).fill('.')
  await dialog.getByRole('button', { name: 'Try it' }).click()
  await expect(message).toBeVisible()
  await expect(dialog.getByRole('textbox', { name: 'Condition 1: value' })).toBeFocused()
  expect(sent).toEqual([])
  await dialog.getByRole('textbox', { name: 'Condition 1: value' }).fill('7.5')
  await expect(message).toHaveCount(0)
  await dialog.getByRole('button', { name: 'Try it' }).click()
  await expect(dialog.getByRole('region', { name: 'Result of the trial' })).toBeVisible()
  expect(sent).toHaveLength(1)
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

test.describe('token limits', () => {
  type Limit = { token_id: string; channels: string[] | null; history_days: number }
  const limits = async (page: Page) => ((await (await page.request.get('/api/v1/token-limits')).json()) as { items: Limit[] }).items
  const own = async (page: Page) => (await (await page.request.get('/api/v1/auth/tokens')).json()) as { id: string; name: string }[]
  const put = async (page: Page, id: string, history_days: number) => expect(await page.request.put(`/api/v1/token-limits/${id}`, { headers: await csrf(page), data: { channels: [], history_days } })).toBeOK()
  const byId = (list: Limit[]) => [...list].sort((a, b) => a.token_id.localeCompare(b.token_id))
  const add = (page: Page) => page.getByRole('button', { name: 'Limit a token' })
  const row = (page: Page, text: string) => page.getByRole('list', { name: 'Limits' }).getByRole('listitem').filter({ hasText: text })

  // Each test leaves the limits as it found them.
  let before: Limit[]
  test.beforeEach(async ({ page }) => {
    before = await limits(page)
  })
  test.afterEach(async ({ page }) => {
    const ids = before.map((l) => l.token_id)
    for (const l of await limits(page)) if (!ids.includes(l.token_id)) await put(page, l.token_id, 0)
  })

  test('adding offers only tokens without a limit, and adds no empty one', async ({ page }) => {
    const tokens = await own(page)
    const free = tokens.filter((t) => !before.some((l) => l.token_id === t.id))
    expect(free.length).toBeLessThan(tokens.length)
    await page.goto('/settings/token-access')
    await add(page).click()
    const dialog = page.getByRole('dialog', { name: 'Limit a token' })
    const choice = dialog.getByRole('combobox', { name: 'Token' })
    await expect(choice.getByRole('option')).toHaveText(free.map((t) => t.name))

    await dialog.getByRole('button', { name: 'Save' }).click()
    await expect(dialog.getByText('Without either there is no limit.')).toBeVisible()
    await expect(dialog.locator('[aria-invalid="true"]')).toBeFocused()
    expect(await limits(page)).toEqual(before)
    await pictures(page, 'token-limit-empty')

    const chosen = free[1]!
    await choice.selectOption(chosen.id)
    await dialog.getByRole('textbox', { name: 'History' }).fill('7')
    await dialog.getByRole('button', { name: 'Save' }).click()
    await expect(dialog).toHaveCount(0)
    expect(byId(await limits(page))).toEqual(byId([...before, { token_id: chosen.id, channels: null, history_days: 7 }]))

    // With every token limited there is nothing to add, and the page says so.
    for (const t of free) await put(page, t.id, 3)
    await expect(page.getByText('All your tokens are limited.')).toBeVisible()
    await expect(add(page)).toBeDisabled()
    await pictures(page, 'token-limits-all')
  })

  test('a partly filled number of days is not saved, and Enter saves a whole one', async ({ page }) => {
    const [free] = (await own(page)).filter((t) => !before.some((l) => l.token_id === t.id))
    await page.goto('/settings/token-access')
    await add(page).click()
    const dialog = page.getByRole('dialog', { name: 'Limit a token' })
    await dialog.getByRole('combobox', { name: 'Token' }).selectOption(free!.id)
    const days = dialog.getByRole('textbox', { name: 'History' })
    const message = dialog.getByText('Complete the number, or clear it')

    await days.fill('-')
    await dialog.getByRole('button', { name: 'Save' }).click()
    await expect(message).toBeVisible()
    await expect(days).toBeFocused()
    await pictures(page, 'token-limit-incomplete')
    await days.press('Enter')
    await expect(message).toBeVisible()
    expect(await limits(page)).toEqual(before)

    // Emptied, it is an add with neither a channel nor days.
    await days.fill('')
    await expect(message).toHaveCount(0)
    await days.press('Enter')
    await expect(dialog.getByText('Without either there is no limit.')).toBeVisible()
    expect(await limits(page)).toEqual(before)

    await days.fill('7')
    await days.press('Enter')
    await expect(dialog).toHaveCount(0)
    expect(byId(await limits(page))).toEqual(byId([...before, { token_id: free!.id, channels: null, history_days: 7 }]))
  })

  test('a token that is limited while the dialog is open is left as it is', async ({ page }) => {
    await page.goto('/settings/token-access')
    await add(page).click()
    const dialog = page.getByRole('dialog', { name: 'Limit a token' })
    const id = await dialog.getByRole('combobox', { name: 'Token' }).inputValue()
    await dialog.getByRole('textbox', { name: 'History' }).fill('7')
    await put(page, id, 90)
    await expect(dialog.getByText('This token was limited or revoked meanwhile.')).toBeVisible()
    // Enter saves in this dialog, but not a token that is taken.
    await dialog.getByRole('textbox', { name: 'History' }).press('Enter')
    await expect(dialog.getByRole('button', { name: 'Save' })).toBeDisabled()
    await expect(dialog.getByRole('combobox', { name: 'Token' })).toHaveValue(id)
  })

  test('the limit of a revoked token is shown and changed, and no other one', async ({ page }) => {
    const made = await page.request.post('/api/v1/auth/tokens', { headers: await csrf(page), data: { name: 'Soon gone', permissions: [], expires_in: 3600 } })
    const { id } = (await made.json()) as { id: string }
    await put(page, id, 5)
    expect(await page.request.delete(`/api/v1/auth/tokens/${id}`, { headers: await csrf(page) })).toBeOK()
    const others = (await limits(page)).filter((l) => l.token_id !== id)

    await page.goto('/settings/token-access')
    await expect(row(page, id)).toContainText('not one of your tokens: revoked, or somebody else’s')
    await expect(row(page, 'Kitchen radio')).not.toContainText('not one of your tokens')
    await pictures(page, 'token-limits-revoked')
    await row(page, id).getByRole('button', { name: /^Edit/ }).click()
    const dialog = page.getByRole('dialog', { name: `Limit ${id}` })
    await expect(dialog.getByRole('status', { name: 'Token' })).toHaveText(id)
    await expect(dialog.getByRole('combobox', { name: 'Token' })).toHaveCount(0)
    await dialog.getByRole('textbox', { name: 'History' }).fill('9')
    await pictures(page, 'token-limit-revoked-edit')
    await dialog.getByRole('button', { name: 'Save' }).click()
    await expect(dialog).toHaveCount(0)
    expect(byId(await limits(page))).toEqual(byId([...others, { token_id: id, channels: null, history_days: 9 }]))
  })

  for (const [when, answer] of [
    ['have not loaded', undefined],
    ['could not be loaded', { status: 409, contentType: 'application/problem+json', body: '{"title":"Conflict","status":409}' }],
  ] as const) {
    test(`no token is offered while the limits ${when}`, async ({ page }) => {
      await page.route(/\/api\/v1\/token-limits$/, (route) => (answer ? route.fulfill(answer) : undefined))
      const tokens = page.waitForResponse(/\/api\/v1\/auth\/tokens$/)
      await page.goto('/settings/token-access')
      await (await tokens).finished()
      if (answer) await expect(page.getByText('The limits could not be loaded')).toBeVisible()
      await expect(add(page)).toBeDisabled()
      await expect(page.getByText('All your tokens are limited.')).toHaveCount(0)
      await page.unrouteAll({ behavior: 'ignoreErrors' })
    })
  }
})
