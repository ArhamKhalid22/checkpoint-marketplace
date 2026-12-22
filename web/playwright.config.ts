import { defineConfig, devices } from '@playwright/test'

import { resolve } from 'node:path'

const providerURL = 'http://localhost:18195'
const external = process.env.CHECKPOINT_E2E_BASE_URL
const baseURL = external ?? 'http://127.0.0.1:18188'
// Recovery deliberately purchases the final key of an offer that comparison
// tests need in stock. Run it against a different disposable PostgreSQL schema.
const recoveryURL = process.env.CHECKPOINT_RECOVERY_BASE_URL ?? external ?? 'http://127.0.0.1:18189'
const recovery = '**/recovery.desktop.e2e.ts'

export default defineConfig({
  testDir: './tests',
  testMatch: '**/*.e2e.ts',
  forbidOnly: !!process.env.CI,
  reporter: 'list',
  use: { baseURL, trace: 'retain-on-failure' },
  projects: [
    ...(external
      ? []
      : [
          {
            name: 'providers',
            testMatch: '**/*.providers.e2e.ts',
            use: { ...devices['Desktop Chrome'], baseURL: providerURL },
          },
        ]),
    { name: 'recovery', testMatch: recovery, use: { ...devices['Desktop Chrome'], baseURL: recoveryURL } },
    {
      name: 'desktop',
      testMatch: '**/*.desktop.e2e.ts',
      testIgnore: recovery,
      use: { ...devices['Desktop Chrome'] },
    },
    { name: 'mobile', testMatch: '**/*.mobile.e2e.ts', use: { ...devices['Pixel 7'] } },
  ],
  webServer: external
    ? undefined
    : [
        {
          command: 'go test -tags showcase -count=1 -timeout=0 -run ^TestProviderPreview$ ./internal/market',
          cwd: resolve('..'),
          env: { CHECKPOINT_PREVIEW_PORT: '18195', CHECKPOINT_PREVIEW_WEB: resolve('dist') },
          url: providerURL + '/healthz',
          timeout: 90_000,
          gracefulShutdown: { signal: 'SIGTERM' as const, timeout: 10_000 },
          stderr: 'pipe' as const,
        },
        ...[baseURL, recoveryURL].map((url) => ({
          command: 'node tests/serve.mjs',
          env: { CHECKPOINT_TEST_PORT: new URL(url).port },
          url: url + '/healthz',
          timeout: 90_000,
          gracefulShutdown: { signal: 'SIGTERM' as const, timeout: 10_000 },
          stdout: 'pipe' as const,
          stderr: 'pipe' as const,
        })),
      ],
})
