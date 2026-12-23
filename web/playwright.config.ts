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
    // The last one, because it deletes the user.
    { name: 'control', testMatch: 'control.spec.ts', dependencies: ['screens'], use: { serviceWorkers: 'allow' } },
  ],
  forbidOnly: !!process.env.CI,
  timeout: 20_000,
  expect: { timeout: 5_000 },
  use: {
    baseURL: url,
    // The whole browser, because the reduced one has no notifications. Or an installed one, such as msedge.
    channel: process.env.PLAYWRIGHT_CHANNEL ?? 'chromium',
    serviceWorkers: 'block', // they would answer before the routes of the tests
    locale: 'pt-BR',
    timezoneId: 'America/Sao_Paulo',
    viewport: { width: 390, height: 844 },
    trace: 'retain-on-failure',
  },
})
