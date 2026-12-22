import { test, expect } from '@playwright/test'
import { randomUUID, createHmac } from 'node:crypto'

function currentCode(key: string) {
  const bits = Array.from(key, (c) =>
    'ABCDEFGHIJKLMNOPQRSTUVWXYZ234567'.indexOf(c).toString(2).padStart(5, '0'),
  ).join('')
  const bytes = Buffer.from((bits.match(/.{8}/g) ?? []).map((b) => parseInt(b, 2)))
  const input = Buffer.alloc(8)
  input.writeBigUInt64BE(BigInt(Math.floor(Date.now() / 30000)))
  const h = createHmac('sha1', bytes).update(input).digest()
  return ((h.readUInt32BE(h[19] & 15) & 0x7fffffff) % 1000000).toString().padStart(6, '0')
}

test('set up authenticator, recover once, and revoke all sessions', async ({ page }) => {
  const email = randomUUID() + '@example.test'
  const password = 'security-test-passphrase'
  await page.goto('/register')
  await page.getByLabel('Email').fill(email)
  await page.getByLabel('Password').fill(password)
  await page.getByRole('button', { name: 'Create account' }).click()
  await page.getByRole('link', { name: 'Account security' }).click()
  await page.getByLabel('Current password').fill(password)
  await page.getByRole('button', { name: 'Set up authenticator' }).click()
  const key = await page.locator('.work-card code').innerText()
  await page.getByLabel('Authenticator code').fill(currentCode(key))
  await page.getByRole('button', { name: 'Confirm code' }).click()
  await expect(page.locator('.backup code')).toHaveCount(8)
  const backup = await page.locator('.backup code').first().innerText()
  await page.getByRole('button', { name: 'I saved my codes' }).click()
  await page.getByRole('button', { name: 'Sign out of all devices' }).click()
  await page.getByLabel('Email').fill(email)
  await page.getByLabel('Password').fill(password)
  await page.getByRole('button', { name: 'Sign in', exact: true }).click()
  await page.getByLabel('Authenticator or recovery code').fill(backup)
  await page.getByRole('button', { name: 'Sign in', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'Order history' })).toBeVisible()
})
test('country evidence, local catalog answers and private ticket reply', async ({ page, context }) => {
  await context.request.post('/api/auth/demo', { data: {} })
  await page.goto('/game/neon-divide')
  await page.locator('.compatibility summary').click()
  await page.getByLabel('Gaming platform').selectOption('Steam')
  await page.getByLabel('Your country').selectOption('LT')
  await page.getByLabel('Gaming account country').selectOption('GB')
  await page.getByRole('button', { name: 'Check compatibility' }).click()
  await expect(page.locator('.compatibility [role=status]')).toContainText('missing')
  await page.getByRole('button', { name: 'Ask us · Open shopping assistant' }).click()
  await page.getByLabel('Message assistant').fill('Neon Divide')
  await page.getByLabel('Send question').click()
  await expect(page.locator('.chat-message.assistant').last()).toContainText('€17.33')
  await page.getByRole('link', { name: 'Open a ticket' }).click()
  await page.getByLabel('How can we help?').fill('Please clarify the account region.')
  await page.getByRole('button', { name: 'Submit request' }).click()
  await expect(page.locator('.thread-message')).toContainText('account region')
  await page.getByLabel('Reply').fill('Including my platform here.')
  await page.getByRole('button', { name: 'Save reply' }).click()
  await expect(page.locator('.thread-message')).toHaveCount(2)
  await page.reload()
  await expect(page.locator('.thread-message')).toHaveCount(2)
})

test('signing out clears an account page open in another tab', async ({ context, page }) => {
  await context.request.post('/api/auth/demo', { data: {} })
  await page.goto('/account')
  await expect(page.getByText('This device')).toBeVisible()
  const second = await context.newPage()
  await second.goto('/orders')
  await second.getByRole('button', { name: 'Sign out', exact: true }).click()
  await expect(page).toHaveURL(/\/signin\?next=/)
  await expect(page.getByText('This device')).toHaveCount(0)
})
