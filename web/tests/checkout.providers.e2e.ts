import { test, expect } from '@playwright/test'

test.beforeEach(async ({ request, baseURL }) => {
  const config = await request.get('/api/config')
  expect(config.status()).toBe(200)
  expect(await config.json()).toMatchObject({
    google: true,
    stripe: true,
    providerDemo: true,
    hostedDemo: baseURL!.startsWith('https:'),
  })
})

test('Google cancellation leaves no session, then sign-up and return login preserve one identity', async ({
  page,
  baseURL,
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
  await expect(page).toHaveURL(new URL('/', baseURL!).href)
  await page.goto('/signin')
  await page.getByRole('button', { name: 'Sign in with Google · Demo' }).click()
  await page.getByRole('button', { name: 'Continue as a test buyer' }).click()
  await expect(page).toHaveURL(/\/orders$/)
  expect((await (await page.request.get('/api/account')).json()).user.id).toBe(profile.user.id)
})

test('new Google buyer returns to checkout, retries Stripe and recovers a single paid receipt', async ({
  page,
  browser,
  baseURL,
}) => {
  const external: string[] = []
  page.on('request', (req) => {
    if (new URL(req.url()).origin !== new URL(baseURL!).origin) external.push(new URL(req.url()).origin)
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
  const orderID = new URL(receipt).pathname.split('/').pop()!
  await page.goto('/support?topic=dispute&order=' + orderID)
  await page.getByLabel('How can we help?').fill('Review this test delivery, please.')
  await page.getByRole('button', { name: 'Submit request' }).click()
  await expect(page.getByText('Order ' + orderID, { exact: true })).toBeVisible()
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
  expect(external).toEqual([])
})

test('mobile watch and creator directory keep missing evidence visible', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 })
  await page.goto('/register')
  await page.getByRole('button', { name: 'Sign up with Google · Demo' }).click()
  await page.getByRole('button', { name: 'Continue as a test buyer' }).click()
  await expect(page).toHaveURL(/\/orders$/)
  await page.goto('/game/iron-reverie')
  await page.getByText('Price history & alerts', { exact: false }).first().click()
  await page.getByRole('checkbox', { name: /purchase request/ }).check()
  await page.getByLabel('Target total in EUR', { exact: false }).fill('50,00')
  await page.getByRole('button', { name: 'Save to wishlist' }).click()
  await expect(page.getByRole('button', { name: 'Update watch' })).toBeVisible()
  await page.getByRole('link', { name: 'View wishlist and alerts' }).click()
  await expect(page.getByText(/No reviewed stock/)).toBeVisible()
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)
  await page.goto('/creators')
  await expect(page.getByText('No reviewed collections yet')).toBeVisible()
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)
})

test('country evidence, local catalog answers and private ticket reply', async ({ page }) => {
  await page.goto('/register')
  await page.getByRole('button', { name: 'Sign up with Google · Demo' }).click()
  await page.getByRole('button', { name: 'Continue as a test buyer' }).click()
  await expect(page).toHaveURL(/\/orders$/)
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

test('provider status separates simulation from configured providers and exposes no secret forms', async ({
  page,
  baseURL,
}) => {
  await page.setViewportSize({ width: 390, height: 844 })
  await page.goto('/setup')
  await expect(page.getByText('Simulation · Google setup pending')).toBeVisible()
  await expect(page.getByText('Simulation · Stripe setup pending')).toBeVisible()
  await expect(
    page.getByText(new URL('/api/auth/google/callback', baseURL).href, { exact: true }),
  ).toBeVisible()
  await expect(page.getByText(new URL('/api/stripe/webhook', baseURL).href, { exact: true })).toBeVisible()
  await expect(page.locator('.provider-setup input')).toHaveCount(0)
  await page.getByText('8 Stripe events to select').click()
  await expect(page.locator('.provider-setup li')).toHaveCount(8)
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)
})
