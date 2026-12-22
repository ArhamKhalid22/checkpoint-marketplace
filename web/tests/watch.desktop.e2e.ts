import { test, expect } from '@playwright/test'
test('private wishlist and region-aware target inbox', async ({ page }) => {
  await page.goto('/signin?next=/wishlist')
  await page.getByRole('button', { name: 'Continue with a demo account' }).click()
  await expect(page.getByRole('heading', { name: 'Wishlist', exact: true })).toBeVisible()
  await page.goto('/game/iron-reverie')
  await page.getByText('Price history & alerts', { exact: false }).first().click()
  await page.getByLabel('Target total in EUR', { exact: false }).fill('50.00')
  await page.getByRole('button', { name: 'Save to wishlist' }).click()
  await expect(page.getByRole('button', { name: 'Update watch' })).toBeVisible()
  await page.reload()
  await page.getByRole('link', { name: /^Wishlist, 1 unread price alert/ }).click()
  await expect(page.getByText('Target reached · Iron Reverie')).toHaveCount(1)
  await page.getByRole('button', { name: 'Mark read' }).click()
  await expect(page.getByText('Read', { exact: true })).toBeVisible()
  await page.getByRole('button', { name: 'Remove', exact: true }).click()
  await expect(page.getByText('No games saved yet')).toBeVisible()
})

test('ticket timeline, protected evidence and unavailable seller escalation', async ({ page, context }) => {
  await context.request.post('/api/auth/demo', { data: {} })
  const quote = await (
    await context.request.post('/api/checkout/quote', {
      data: { offerIds: ['iron-reverie-vault'], region: 'EU' },
    })
  ).json()
  const receipt = await (
    await context.request.post('/api/checkout/commit', {
      headers: { 'Idempotency-Key': '7ce08b46-2460-4498-89cf-0ac080c5e1b5' },
      data: { token: quote.token, payment: 'approve' },
    })
  ).json()
  let releaseOrders!: () => void
  const delayed = new Promise<void>((resolve) => (releaseOrders = resolve))
  await page.route('**/api/orders', async (route) => {
    await delayed
    await route.continue()
  })
  const send = page.getByRole('button', { name: 'Submit request' })
  const message = page.getByLabel('How can we help?')
  const order = page.getByLabel('Related order')
  try {
    await page.goto('/support?topic=dispute&order=' + receipt.id)
    await message.fill('Review this test delivery, please.')
    await expect(send).toBeDisabled()
    await expect(order).toBeDisabled()
    await expect(order).toHaveAttribute('required', '')
  } finally {
    releaseOrders()
  }
  await expect(order).toHaveValue(receipt.id)
  await expect(message).toHaveValue('Review this test delivery, please.')
  await send.click()
  await page.getByText('Case timeline and evidence').click()
  const file = page.locator('input[type=file]')
  await file.setInputFiles({
    name: 'demo.png',
    mimeType: 'image/png',
    buffer: Buffer.from(
      'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=',
      'base64',
    ),
  })
  await expect(page.getByRole('link', { name: /Download image 1/ })).toBeVisible()
  await expect(page.getByText(/No approved seller channel/)).toBeVisible()
  await page.getByRole('button', { name: 'Request administrator review' }).click()
  await expect(page.getByText('Administrator review requested', { exact: true })).toBeVisible()
})
