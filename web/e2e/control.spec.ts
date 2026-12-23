import { readFile } from 'node:fs/promises'

import { expect } from '@playwright/test'

import { add, comeBack, dialog, open, send, signIn, slip, test, waiting } from './helpers'

test.describe.configure({ mode: 'serial' })

test('opens and records without a connection', async ({ page, context }) => {
  await signIn(page)
  await expect(slip(page)).toBeVisible()
  await page.evaluate(() => navigator.serviceWorker.ready)
  await expect.poll(() => page.evaluate(() => !!navigator.serviceWorker.controller)).toBe(true)
  await page.waitForTimeout(1200) // the data is saved once a second
  const before = await slip(page).textContent()

  await context.setOffline(true)
  await page.reload()
  await expect(page.getByText(/^Sem conexão\. Mostrando os dados de hoje, /)).toBeVisible()
  await expect(slip(page)).toHaveText(before!)
  await add(page).click()
  await page.getByLabel('Valor em reais').pressSequentially('1234')
  await page.getByLabel('Onde foi').fill('Feira offline')
  await send(page, 'Lançar')
  await expect(waiting(page).getByRole('button', { name: /Feira offline .*guardado só neste aparelho/ })).toBeVisible()
  await expect(slip(page)).not.toHaveText(before!) // it already counts
  const after = await slip(page).textContent()

  // It survives closing the app, and leaving would lose it.
  await page.reload()
  await expect(waiting(page).getByRole('button', { name: /Feira offline/ })).toBeVisible()
  await expect(slip(page)).toHaveText(after!)
  await open(page, 'Ajustes')
  await page.getByRole('button', { name: 'Sair', exact: true }).click()
  await expect(page.getByRole('alert')).toContainText('Se sair agora, ela se perde.')
  await open(page, 'Início')

  await context.setOffline(false)
  await expect(waiting(page)).toHaveCount(0)
  await expect(slip(page)).toHaveText(after!)
  await open(page, 'Extrato')
  await expect(page.getByRole('button', { name: /Feira offline/ })).toHaveCount(1)
  await expect(page.getByText(/^Sem conexão/)).toHaveCount(0)
})

test('something recorded offline can be given up', async ({ page, context }) => {
  await signIn(page)
  await expect(slip(page)).toBeVisible()
  await context.setOffline(true)
  await add(page).click()
  await page.getByLabel('Valor em reais').pressSequentially('100')
  await page.getByLabel('Onde foi').fill('Engano')
  await send(page, 'Lançar')
  await waiting(page).getByRole('button', { name: /Engano/ }).click()
  await send(page, 'Excluir lançamento')
  await expect(waiting(page)).toHaveCount(0)
  await context.setOffline(false)
  await comeBack(page)
  await open(page, 'Extrato')
  await expect(page.locator('.row').first()).toBeVisible()
  await expect(page.getByRole('button', { name: /Engano/ })).toHaveCount(0)
})

test('devices, export and deletion', async ({ page, browser }) => {
  const phone = await browser.newContext({ viewport: { width: 390, height: 844 } })
  const other = await phone.newPage()
  await signIn(other)
  await signIn(page)
  await open(page, 'Ajustes')
  await expect(page.getByText('Este aparelho')).toHaveCount(1)
  const sessions = page.getByRole('button', { name: /^Encerrar/ })
  await expect(sessions.first()).toBeVisible()
  for (let left = await sessions.count(); left > 0; left--) {
    await sessions.first().click()
    await expect(sessions).toHaveCount(left - 1)
  }
  await comeBack(other)
  await expect(other.getByRole('button', { name: 'Entrar' })).toBeVisible()
  await phone.close()

  // After ten minutes, it asks for another login.
  let old = true
  await page.route('**/api/export?*', (route) => (old ? route.fulfill({ status: 403, contentType: 'application/problem+json', body: '{}' }) : route.continue()))
  await page.getByRole('button', { name: 'Exportar lançamentos para planilha' }).click()
  await expect(dialog(page).getByRole('heading')).toHaveText('Entre de novo para continuar')
  old = false
  const saving = page.waitForEvent('download')
  await send(page, 'Entrar de novo')
  const file = await saving
  expect(file.suggestedFilename()).toMatch(/^comanda-\d{4}-\d\d-\d\d\.csv$/)
  expect(await readFile(await file.path(), 'utf8')).toContain('Feira offline;-12,34;')
  await expect(dialog(page)).toBeHidden()

  await page.getByRole('button', { name: 'Excluir minha conta' }).click()
  await send(page, 'Excluir para sempre')
  await expect(page.getByRole('alert')).toHaveText('Digite excluir para confirmar.')
  await page.getByLabel('Para confirmar, digite excluir').fill('Excluir')
  await send(page, 'Excluir para sempre')
  await expect(page.getByRole('button', { name: 'Entrar' })).toBeVisible()
  expect(await page.evaluate(() => localStorage.getItem('comanda.data'))).toBeNull()
  await page.getByRole('button', { name: 'Entrar' }).click()
  await expect(page.getByText('Para começar, adicione o cartão ou a conta que você usa.')).toBeVisible()
})
