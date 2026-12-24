import { type Browser, expect, type Page, test as base } from '@playwright/test'

import { addFriend, url } from './stack'

// Every test also fails on script errors and on what the Content Security Policy blocks.
export const test = base.extend<{ page: Page }>({
  page: async ({ page }, use) => {
    const errors: string[] = []
    page.on('pageerror', (e) => errors.push(e.message))
    page.on('console', (m) => {
      const expected = /Failed to load resource/.test(m.text()) // the tests cause these on purpose
      if (m.type() === 'error' && !expected) errors.push(m.text())
    })
    await use(page)
    expect(errors).toEqual([])
  },
})

export const slip = (page: Page) => page.locator('.slip .big')
export const nav = (page: Page, name: string) => page.getByRole('navigation').getByRole('link', { name })
// Waits for the new screen, because the old one also has rows with the same words.
export async function open(page: Page, name: string) {
  // On the phone, the settings are in the home screen.
  if (name === 'Ajustes' && (page.viewportSize()?.width ?? 0) < 960) {
    await open(page, 'Início')
    await page.getByRole('main').getByRole('link', { name }).click()
  } else await nav(page, name).click()
  await expect(page.getByRole('heading', { level: 1, name })).toBeAttached()
}
export const add = (page: Page) => page.getByRole('navigation').getByRole('button', { name: 'Lançar' })
export const dialog = (page: Page) => page.getByRole('dialog')
export const send = (page: Page, name: string) => dialog(page).getByRole('button', { name, exact: true }).click()

export async function signIn(page: Page) {
  await page.goto('/')
  await page.getByRole('button', { name: 'Entrar' }).click()
  await expect(page.getByRole('navigation')).toBeVisible()
}

/** Another person, in their own browser. */
export async function friendPage(browser: Browser) {
  const token = 'friend-of-the-tests'
  addFriend(token)
  const context = await browser.newContext({ serviceWorkers: 'block' })
  await context.addCookies([{ name: 'session', value: token, url }])
  return context.newPage()
}

export const file = (name: string) => `../internal/statement/testdata/${name}.ofx`
export const choose = (page: Page, name: string) => page.getByLabel('Escolher arquivo OFX').setInputFiles(file(name))
export const entry = (page: Page, name: string) => page.locator('.review').filter({ hasText: name })

/** What was recorded without a connection. */
export const waiting = (page: Page) => page.locator('.waiting')
/** The person comes back to the app. */
export const comeBack = (page: Page) => page.evaluate(() => void document.dispatchEvent(new Event('visibilitychange', { bubbles: true })))
