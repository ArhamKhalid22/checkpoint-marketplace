import { test, expect } from '@playwright/test'
test('mobile watch and creator directory keep missing evidence visible', async ({ page, context }) => {
  await context.request.post('/api/auth/demo', { data: {} })
  await page.goto('/game/iron-reverie')
  await page.getByText('Price history & alerts', { exact: false }).first().click()
  await page.getByRole('checkbox', { name: /purchase request/ }).check()
  await page.getByLabel('Target total in EUR', { exact: false }).fill('50,00')
  await page.getByRole('button', { name: 'Save to wishlist' }).click()
  await page.getByRole('link', { name: 'View wishlist and alerts' }).click()
  await expect(page.getByText(/No reviewed stock/)).toBeVisible()
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)
  await page.goto('/creators')
  await expect(page.getByText('No reviewed collections yet')).toBeVisible()
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)
})

test('a late save refreshes the wishlist after navigation without a page reload', async ({
  page,
  context,
}) => {
  await context.request.post('/api/auth/demo', { data: {} })
  let resume!: () => void
  const release = new Promise<void>((resolve) => {
    resume = resolve
  })
  await page.route('**/api/watch', async (route) => {
    if (route.request().method() === 'POST') await release
    await route.continue()
  })
  await page.goto('/game/iron-reverie')
  await page.getByText('Price history & alerts', { exact: false }).first().click()
  await page.getByRole('checkbox', { name: /purchase request/ }).check()
  await page.getByLabel('Target total in EUR', { exact: false }).fill('50,00')
  try {
    await page.getByRole('button', { name: 'Save to wishlist' }).click()
    await expect(page.getByRole('button', { name: 'Saving…' })).toBeDisabled()
    const earlierRead = page.waitForResponse(
      (r) => r.url().includes('/api/watch?v=') && r.request().method() === 'GET',
    )
    await page.getByRole('link', { name: 'View wishlist and alerts' }).click()
    expect((await (await earlierRead).json()).items).toHaveLength(0)
    await expect(page.getByText('Saving your wishlist…')).toBeVisible()
    await expect(page.getByText('No games saved yet')).toHaveCount(0)
  } finally {
    resume()
  }
  await expect(page.getByText(/No reviewed stock/)).toBeVisible()
  await expect(page.getByText('No games saved yet')).toHaveCount(0)
  await expect(page.getByLabel('Target total in EUR')).toHaveValue('50.00')
})
