import { defineConfig } from '@playwright/test'

import { url } from './e2e/stack'

export default defineConfig({
  testDir: 'e2e',
  globalSetup: './e2e/stack.ts',
  workers: 2,
  // The local login has a single user, so the tests that change something go one after the other.
  projects: [
    { name: 'flows', testMatch: 'app.spec.ts' },
    { name: 'screens', testMatch: 'screens.spec.ts', dependencies: ['flows'] },
  ],
  forbidOnly: !!process.env.CI,
  timeout: 20_000,
  expect: { timeout: 5_000 },
  use: {
    baseURL: url,
    channel: process.env.PLAYWRIGHT_CHANNEL, // such as msedge, to use an installed browser
    locale: 'pt-BR',
    timezoneId: 'America/Sao_Paulo',
    viewport: { width: 390, height: 844 },
    trace: 'retain-on-failure',
  },
})
