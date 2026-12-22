import { expect, test } from '@playwright/test'

// Use only synthetic public feature flags. No OAuth code or credential
// is generated or transmitted by this presentation check.
test('configured lab explains the real account handoff and never offers a preview login', async ({
  page,
}) => {
  await page.route('**/api/config', (route) =>
    route.fulfill({
      json: {
        hostedLab: true,
        google: true,
        googleMode: 'oauth',
        stripe: true,
        stripeMode: 'test',
        merchant: 'platform',
      },
    }),
  )
  await page.goto('/register')
  await expect(page.getByRole('button', { name: 'Sign up with Google', exact: true })).toBeVisible()
  await expect(page.getByText(/Google will share your verified email/)).toBeVisible()
  await expect(page.locator('input[type=password]')).toHaveCount(0)
  await expect(page.getByRole('button', { name: /demo/i })).toHaveCount(0)
  await page.getByRole('link', { name: 'Provider status' }).click()
  await expect(page.getByText('OAuth configured')).toBeVisible()
  await expect(page.getByText('Test mode configured')).toBeVisible()
})

test('Stripe return polls for the confirmed receipt instead of trusting the review parameter', async ({
  page,
  context,
}) => {
  expect((await context.request.post('/api/auth/demo', { data: {} })).ok()).toBe(true)
  await page.route('**/api/config', (route) =>
    route.fulfill({
      json: {
        hostedLab: true,
        google: true,
        googleMode: 'oauth',
        stripe: true,
        stripeMode: 'test',
        merchant: 'platform',
      },
    }),
  )
  let reads = 0
  await page.route('**/api/payments', (route) => {
    const paid = ++reads > 1
    return route.fulfill({
      json: {
        items: [
          {
            id: 'review-id',
            amount: 1733,
            created: 1700000000,
            status: paid ? 'paid' : 'pending',
            cart: 'different',
            offers: [],
            orderId: paid ? 'receipt-id' : undefined,
          },
        ],
      },
    })
  })
  await page.goto('/payments?review=review-id')
  await expect(page.getByText('€17.33 · pending')).toBeVisible()
  await expect(page.getByRole('link', { name: 'Open receipt' })).toHaveCount(0)
  await expect(page.getByText('€17.33 · paid')).toBeVisible({ timeout: 10000 })
  await expect(page.getByRole('link', { name: 'Open receipt' })).toHaveAttribute('href', '/orders/receipt-id')
})
