import { expect, test, type Page } from '@playwright/test'
import { randomUUID } from 'node:crypto'

const pay = 'Pay €17.33 in demo'

async function openCheckout(page: Page, seller = 'Level Cache', total = '€17.33') {
  await page.goto('/game/neon-divide')
  await page.getByRole('button', { name: `Add to cart · ${seller} offer for ${total}` }).click()
  await page.getByRole('link', { name: 'Cart, 1 item' }).click()
  await page.getByRole('link', { name: 'Continue to checkout' }).click()
  await expect(page.getByRole('button', { name: `Pay ${total} in demo` })).toBeVisible()
}

test('two tabs submitting the same cart get a single receipt and key', async ({ context, page }) => {
  expect((await context.request.post('/api/auth/demo', { data: {} })).ok()).toBe(true)
  await openCheckout(page)
  const second = await context.newPage()
  await second.goto('/checkout')
  await expect(second.getByRole('button', { name: pay })).toBeVisible()

  let arriving = 0
  let release!: () => void
  const bothSubmitted = new Promise<void>(resolve => { release = resolve })
  const commitPath = '**/api/checkout/commit'
  for (const tab of [page, second]) {
    await tab.route(commitPath, async route => {
      arriving += 1
      if (arriving === 2) release()
      // Hold both normal requests so both tabs attempt payment before a storage event can clear the cart.
      await bothSubmitted
      await route.continue()
    }, { times: 1 })
  }
  const [firstResult, secondResult] = await Promise.all([
    page.waitForResponse(r => r.url().endsWith('/api/checkout/commit')),
    second.waitForResponse(r => r.url().endsWith('/api/checkout/commit')),
    page.getByRole('button', { name: pay }).click(),
    second.getByRole('button', { name: pay }).click(),
  ])
  expect([firstResult.status(), secondResult.status()].sort()).toEqual([200, 201])
  const receipt = await firstResult.json()
  expect(await secondResult.json()).toEqual(receipt)
  for (const tab of [page, second]) {
    await expect(tab).toHaveURL(new RegExp(`/orders/${receipt.id}$`))
    await expect(tab.locator('code')).toHaveText(receipt.items[0].key)
    await expect(tab.getByRole('link', { name: 'Cart, 0 items' })).toBeVisible()
  }
  const orders = await (await context.request.get('/api/orders')).json()
  expect(orders.items.map((order: { id: string }) => order.id)).toEqual([receipt.id])
})

test('recover the last key after a dropped response and reauthentication', async ({ context, page }) => {
  const account = { email: `recovery-${randomUUID()}@example.test`, password: 'recovery-test-passphrase' }
  expect((await context.request.post('/api/auth/register', { data: account })).ok()).toBe(true)
  await openCheckout(page, 'Loot Station', '€20.19')

  let receipt: { id: string; items: { key: string }[] } | undefined
  await page.route('**/api/checkout/commit', async route => {
    const response = await route.fetch()
    if (response.status() === 201) receipt = await response.json()
    await route.abort()
  }, { times: 1 })
  await page.getByRole('button', { name: 'Pay €20.19 in demo' }).click()
  await expect(page.getByRole('button', { name: 'Recover payment' })).toBeVisible()
  expect(receipt).toBeDefined()
  const product = await (await context.request.get('/api/products/neon-divide')).json()
  expect(product.offers.find((offer: { id: string }) => offer.id === 'neon-divide-last-key')?.stock).toBe(0)

  expect((await context.request.post('/api/auth/logout', { data: {} })).status()).toBe(204)
  await page.getByRole('button', { name: 'Recover payment' }).click()
  await expect(page).toHaveURL(/\/signin\?next=%2Fcheckout/)
  await page.getByLabel('Email').fill(account.email)
  await page.getByLabel('Password').fill(account.password)
  await page.getByRole('button', { name: 'Sign in', exact: true }).click()
  await expect(page.getByRole('button', { name: 'Recover payment' })).toBeVisible()
  await page.getByRole('button', { name: 'Recover payment' }).click()
  await expect(page).toHaveURL(new RegExp(`/orders/${receipt!.id}$`))
  await expect(page.locator('code')).toHaveText(receipt!.items[0].key)
  await expect(page.getByRole('link', { name: 'Cart, 0 items' })).toBeVisible()
  const orders = await (await context.request.get('/api/orders')).json()
  expect(orders.items.map((order: { id: string }) => order.id)).toEqual([receipt!.id])
})

test('legacy carts migrate once and open tabs reflect edits before checkout', async ({ context, page }) => {
  await page.goto('/cart')
  await page.evaluate(() => localStorage.setItem('checkpoint-cart', JSON.stringify(['neon-divide-cache'])))
  await page.reload()
  const second = await context.newPage()
  await second.goto('/cart')
  const remove = page.getByRole('button', { name: 'Remove Neon Divide from cart' })
  await expect(remove).toBeVisible()
  await expect(second.getByRole('button', { name: 'Remove Neon Divide from cart' })).toBeVisible()
  await remove.click()
  await expect(second.getByRole('heading', { name: 'Your cart is empty' })).toBeVisible()
})
