import { test, expect } from '@playwright/test'

test('Google cancellation leaves no session, then sign-up and return login preserve one identity', async ({
  page,
}) => {
  await page.setViewportSize({ width: 390, height: 844 })
  await page.goto('/register')
  await page.getByRole('button', { name: 'Sign up with Google · Demo' }).click()
  await expect(page.getByRole('heading', { name: 'Google sign-up demo' })).toBeVisible()
  await expect(page.locator('input')).toHaveCount(0)
  await page.getByRole('button', { name: 'Cancel sign-in' }).click()
  await expect(page.getByText(/Sign-in canceled/)).toBeVisible()
  expect((await page.request.get('/api/account')).status()).toBe(401)
  await page.getByRole('button', { name: 'Sign in with Google · Demo' }).click()
  await page.getByRole('button', { name: 'Continue as a test buyer' }).click()
  await expect(page).toHaveURL(/\/orders$/)
  await expect(page.locator('header').getByRole('link', { name: 'Orders', exact: true })).toBeVisible()
  const profile = await (await page.request.get('/api/account')).json()
  expect(profile).toMatchObject({ google: true, verified: true, role: 'customer' })
  expect(profile.user.email).toMatch(/@example\.test$/)
  await page.getByRole('button', { name: 'Sign out' }).click()
  await expect(page).toHaveURL('http://localhost:18195/')
  await page.goto('/signin')
  await page.getByRole('button', { name: 'Sign in with Google · Demo' }).click()
  await page.getByRole('button', { name: 'Continue as a test buyer' }).click()
  await expect(page).toHaveURL(/\/orders$/)
  expect((await (await page.request.get('/api/account')).json()).user.id).toBe(profile.user.id)
})

test('new Google buyer returns to checkout, retries Stripe and recovers a single paid receipt', async ({
  page,
  browser,
}) => {
  const external: string[] = []
  page.on('request', (req) => {
    if (new URL(req.url()).origin !== 'http://localhost:18195') external.push(new URL(req.url()).origin)
  })
  await page.goto('/game/neon-divide')
  await page.getByRole('button', { name: 'Add to cart · Level Cache offer for €17.33' }).click()
  await page.getByRole('link', { name: 'Cart, 1 item' }).click()
  await page.getByRole('link', { name: 'Continue to checkout' }).click()
  await page.getByRole('link', { name: 'Create an account' }).click()
  await page.getByRole('button', { name: 'Sign up with Google · Demo' }).click()
  await page.getByRole('button', { name: 'Continue as a test buyer' }).click()
  await expect(page).toHaveURL(/\/checkout$/)
  const orders = async () => (await (await page.request.get('/api/orders')).json()).items
  for (const [choice, status] of [
    ['Simulate payment failure', 'failed'],
    ['Expire and release stock', 'expired'],
  ]) {
    await page.getByRole('button', { name: 'Continue to Stripe demo' }).click()
    await page.getByRole('button', { name: choice }).click()
    await expect(page.getByRole('heading', { name: '€17.33 · ' + status })).toBeVisible()
    expect(await orders()).toHaveLength(0)
    await page.getByRole('link', { name: 'Return to checkout' }).click()
  }
  await page.getByRole('button', { name: 'Continue to Stripe demo' }).click()
  await expect(page.getByRole('heading', { name: 'Stripe Checkout demo' })).toBeVisible()
  const payment = page.url()
  const outsider = await browser.newContext()
  expect((await outsider.request.get(payment)).status()).toBe(404)
  await outsider.close()
  await page.getByRole('link', { name: 'Leave payment pending' }).click()
  await expect(page.getByRole('heading', { name: '€17.33 · pending' })).toBeVisible()
  expect(await orders()).toHaveLength(0)
  await page.getByRole('link', { name: 'Resume Stripe test checkout' }).click()
  await page.getByRole('button', { name: 'Simulate payment of €17.33' }).click()
  await expect(page.getByRole('heading', { name: '€17.33 · paid' })).toBeVisible()
  await expect(page.getByRole('link', { name: 'Cart, 0 items' })).toBeVisible()
  await page.getByRole('link', { name: 'Open receipt' }).click()
  await expect(page.locator('code')).toHaveText(/^DEMO-/)
  const receipt = page.url()
  await page.goto(payment)
  await page.getByRole('link', { name: 'Open receipt' }).click()
  await expect(page).toHaveURL(receipt)
  expect(await orders()).toHaveLength(1)
  expect(external).toEqual([])
})
