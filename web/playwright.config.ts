import { defineConfig, devices } from '@playwright/test'

const baseURL = process.env.CHECKPOINT_E2E_BASE_URL ?? 'http://127.0.0.1:18188'

export default defineConfig({
  testDir: './tests',
  testMatch: '**/*.e2e.ts',
  forbidOnly: !!process.env.CI,
  reporter: 'list',
  use: { baseURL, trace: 'retain-on-failure' },
  projects: [
    { name: 'desktop', testMatch: '**/*.desktop.e2e.ts', use: { ...devices['Desktop Chrome'] } },
    { name: 'mobile', testMatch: '**/*.mobile.e2e.ts', use: { ...devices['Pixel 7'] } },
  ],
  webServer: process.env.CHECKPOINT_E2E_BASE_URL ? undefined : {
    command: 'node tests/serve.mjs',
    url: `${baseURL}/healthz`,
    timeout: 90_000,
    gracefulShutdown: { signal: 'SIGTERM', timeout: 10_000 },
    stdout: 'pipe',
    stderr: 'pipe',
  },
})
