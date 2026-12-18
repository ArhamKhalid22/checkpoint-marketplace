import { expect, test } from '@playwright/test'
import { randomUUID } from 'node:crypto'

test('search, compare, decline, purchase, and reopen the same key', async ({ page }, testInfo) => {
  await page.goto('/')
  await expect(page.getByRole('heading', { name: 'Trending now' })).toBeVisible()
  await expect(page.getByRole('heading', { name: 'Deals worth playing' })).toBeVisible()

  const search = page.getByRole('combobox', { name: 'Search games' })
  await search.fill('neon dvie')
  await expect(page.getByRole('option', { name: /Neon Divide/ })).toBeVisible()
  await search.press('ArrowDown')
  await search.press('Enter')
  await expect(page).toHaveURL(/\/game\/neon-divide$/)
  await expect(page.getByText('The lowest list price has a higher fee.', { exact: false })).toBeVisible()
  await expect(page.getByLabel('Higher-rated option')).toContainText('Pixel Vault costs €18.99 all-in, €1.66 more than Level Cache.')
  await expect(page.getByLabel('Higher-rated option')).toContainText('99% positive ratings versus 98%')
  await page.getByRole('button', { name: /Show other offers/ }).click()
  await expect(page.getByText('Region mismatch')).toHaveCount(2)
  await page.screenshot({ path: testInfo.outputPath('checkout-offers.png'), fullPage: true })

  await page.getByRole('button', { name: 'Add Level Cache offer for €17.33 to cart' }).click()
  await page.getByRole('link', { name: 'Cart, 1 item' }).click()
  await page.getByRole('link', { name: 'Continue to checkout' }).click()
  await expect(page).toHaveURL(/\/signin\?next=/)
  await page.getByRole('button', { name: 'Continue with a demo account' }).click()
  await expect(page.getByRole('heading', { name: 'Checkout', exact: true })).toBeVisible()

  await page.getByLabel('Payment scenario').selectOption('decline')
  await page.getByRole('button', { name: 'Run declined payment' }).click()
  await expect(page.getByRole('alert')).toContainText('your cart is ready', { ignoreCase: true })
  await page.getByLabel('Payment scenario').selectOption('approve')
  await page.getByRole('button', { name: 'Pay €17.33 in demo' }).click()
  await expect(page.getByRole('heading', { name: 'Payment complete' })).toBeVisible()
  const key = page.locator('code')
  await expect(key).toHaveText(/^DEMO-/)
  const delivered = await key.innerText()
  await page.getByText('Activation guides', { exact: true }).click()
  await expect(page.getByRole('link', { name: 'Steam activation guide' })).toBeVisible()
  await page.getByRole('link', { name: 'Back to order history' }).click()
  await page.getByRole('link', { name: /Neon Divide.*1 key/ }).click()
  await expect(page.locator('code')).toHaveText(delivered)
  await expect(page.getByRole('link', { name: 'Cart, 0 items' })).toBeVisible()
})

test('register, end the session, and sign in again', async ({ page }) => {
  const email = `reviewer-${randomUUID()}@example.test`
  const passphrase = 'reviewer-test-password'
  await page.goto('/register')
  await page.getByLabel('Email').fill(email)
  await page.getByLabel('Password').fill(passphrase)
  await page.getByRole('button', { name: 'Create account' }).click()
  await expect(page.getByRole('heading', { name: 'Order history' })).toBeVisible()
  await expect(page.getByText(email)).toBeVisible()
  await page.getByRole('button', { name: 'Sign out' }).click()
  await expect(page).toHaveURL(/\/$/)
  await page.goto('/orders')
  await expect(page).toHaveURL(/\/signin\?next=/)
  await page.getByLabel('Email').fill(email)
  await page.getByLabel('Password').fill(passphrase)
  await page.getByRole('button', { name: 'Sign in', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'Order history' })).toBeVisible()
  await expect(page.getByText(email)).toBeVisible()
})

test('catalog price follows its activation region into offers and checkout', async ({ context, page }) => {
  expect((await context.request.post('/api/auth/demo', { data: {} })).ok()).toBe(true)
  for (const region of ['UK', 'all']) {
    await page.goto(`/store?region=${region}`)
    await page.getByRole('link', { name: /Neon Divide From €16\.99/ }).click()
    await expect(page).toHaveURL(/\/game\/neon-divide\?region=UK$/)
    await expect(page.getByText('Lowest total for United Kingdom')).toBeVisible()
    await expect(page.locator('.intro-price strong')).toHaveText('€16.99')
  }

  await expect(page.getByText('Your cart is set to Europe.', { exact: false })).toBeVisible()
  await page.getByRole('button', { name: 'Switch to United Kingdom and add Loot Station offer for €16.99 to cart' }).click()
  await page.getByRole('link', { name: 'Cart, 1 item' }).click()
  await expect(page.getByText('Activating in United Kingdom')).toBeVisible()
  await page.getByRole('link', { name: 'Continue to checkout' }).click()
  await page.getByRole('button', { name: 'Pay €16.99 in demo' }).click()
  await expect(page.getByRole('heading', { name: 'Payment complete' })).toBeVisible()
  await expect(page.getByText('Steam · United Kingdom · Loot Station')).toBeVisible()
})
