import { createHmac } from 'node:crypto'
import type { Page } from '@playwright/test'
import { ADMIN, csrf, expect, signIn, test } from './fixtures'

// It changes the password, so it has a server of its own.
test.use({ serverName: 'session' })

/** The 6 digits an authenticator app shows now, from the base32 key of an enrollment. */
function totp(key: string) {
  const bits = [...key.replace(/\s/g, '')].map((c) => 'ABCDEFGHIJKLMNOPQRSTUVWXYZ234567'.indexOf(c).toString(2).padStart(5, '0')).join('')
  const counter = Buffer.alloc(8)
  counter.writeBigUInt64BE(BigInt(Math.floor(Date.now() / 30_000)))
  const mac = createHmac('sha1', Buffer.from(bits.match(/.{8}/g)!.map((b) => parseInt(b, 2)))).update(counter).digest()
  return String((mac.readUInt32BE(mac[19]! & 15) & 0x7fffffff) % 1_000_000).padStart(6, '0')
}

const ended = (page: Page) => page.getByRole('dialog', { name: 'Your session has ended' })
/** Marks the tab when the dialog appears, also if it is gone before anyone looks. */
const watchForEnd = () => {
  new MutationObserver(() => {
    if ([...document.querySelectorAll('[role="dialog"]')].some((d) => d.textContent?.includes('Your session has ended'))) sessionStorage.setItem('session-ended', 'yes')
  }).observe(document, { childList: true, subtree: true })
}
const sawEnd = (page: Page) => page.evaluate(() => sessionStorage.getItem('session-ended'))
const streams = (page: Page) => {
  const seen = { count: 0 }
  page.on('response', (r) => new URL(r.url()).pathname === '/api/v1/changes' && r.ok() && seen.count++)
  return seen
}

// A new password, confirming again and turning two-factor sign-in on each
// replace the session, and the server closes the live updates of the old one.
test('another tab goes on when the session is replaced', async ({ page }) => {
  await page.context().addInitScript(watchForEnd)
  await signIn(page)
  const other = await page.context().newPage()
  const errors: string[] = []
  other.on('pageerror', (e) => errors.push(e.message))
  const live = streams(other)
  await other.goto('/settings/users')
  await expect(other.getByRole('row', { name: /admin/ })).toBeVisible()
  await expect.poll(() => live.count).toBeGreaterThan(0)

  let password = ADMIN.password
  /** The other tab hears of a new account without a reload, and nobody is told the session ended. */
  const recovers = async (username: string, before: number) => {
    await expect.poll(() => live.count, { timeout: 20_000 }).toBeGreaterThan(before)
    const made = await page.context().request.post('/api/v1/users', { headers: await csrf(page), data: { username, password: 'another-password', roles: ['viewer'] } })
    expect(made.status(), await made.text()).toBe(201)
    // The rows are behind an open dialog, hidden from the accessibility tree.
    await expect(other.getByRole('row', { name: new RegExp(username), includeHidden: true })).toBeVisible()
    for (const tab of [other, page]) {
      await expect(ended(tab)).toHaveCount(0)
      expect(await sawEnd(tab), 'the session was said to have ended').toBeNull()
    }
  }
  const dialog = other.getByRole('dialog', { name: /user/i })
  const openNewUser = () => other.getByRole('button', { name: 'New user' }).click()

  // A half-filled form stays as it is.
  await openNewUser()
  await dialog.getByLabel('Username').fill('half-filled')

  let before = live.count
  await page.goto('/settings/security')
  await page.getByLabel('Current password').fill(password)
  password = 'e2e-second-password'
  await page.getByRole('textbox', { name: 'New password', exact: true }).fill(password)
  await page.getByRole('textbox', { name: 'Repeat the new password' }).fill(password)
  await page.getByRole('button', { name: 'Change password' }).click()
  await expect(page.getByRole('textbox', { name: 'New password', exact: true })).toHaveValue('')
  await recovers('after-password', before)
  await expect(dialog.getByLabel('Username')).toHaveValue('half-filled')
  await other.keyboard.press('Escape')
  await expect(dialog).toHaveCount(0)

  before = live.count
  const again = await page.context().request.post('/api/v1/auth/reauth', { headers: await csrf(page), data: { password } })
  expect(again.ok(), await again.text()).toBe(true)
  await recovers('after-confirming', before)

  before = live.count
  await page.getByRole('button', { name: 'Set up' }).click()
  const key = await page.getByLabel('Setup key').innerText()
  await page.getByLabel('Code from the app').fill(totp(key))
  await page.getByRole('button', { name: 'Turn on' }).click()
  await page.getByRole('checkbox', { name: 'I have saved these codes' }).check()
  await page.getByRole('button', { name: 'Done' }).click()
  await recovers('after-two-factor', before)

  // And it may still change something, though its CSRF token is an old one.
  await openNewUser()
  await dialog.getByLabel('Username').fill('from-the-other-tab')
  await dialog.getByLabel('Password', { exact: true }).fill('another-password')
  await dialog.getByRole('radio', { name: /Viewer/ }).click()
  await dialog.getByRole('button', { name: /^(Create|Add)/ }).click()
  await expect(other.getByRole('row', { name: /from-the-other-tab/ })).toBeVisible()
  expect(await sawEnd(other)).toBeNull()
  expect(errors).toEqual([])
})
