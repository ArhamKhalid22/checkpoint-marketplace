import { defineConfig, devices } from '@playwright/test'

const baseURL = process.env.CHECKPOINT_SHOWCASE_URL
if (!baseURL || !/^https:\/\/checkpoint-marketplace-lab(-[a-z0-9]+)?\.onrender\.com$/.test(baseURL)) {
  throw new Error('Set CHECKPOINT_SHOWCASE_URL to the separate Render lab origin.')
}
export default defineConfig({
  testDir: './tests',
  outputDir: './test-results-showcase',
  testMatch: '**/*.providers.e2e.ts',
  forbidOnly: true,
  reporter: 'list',
  workers: 1,
  retries: 0,
  timeout: 100_000,
  expect: { timeout: 15_000 },
  use: {
    ...devices['Desktop Chrome'],
    baseURL,
    actionTimeout: 20_000,
    trace: 'off',
    screenshot: 'off',
    video: 'off',
  },
})
