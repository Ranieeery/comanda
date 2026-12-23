import { defineConfig } from '@playwright/test'

import { url } from './e2e/stack'

export default defineConfig({
  testDir: 'e2e',
  globalSetup: './e2e/stack.ts',
  workers: 1, // the local login has a single user, shared by the tests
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
