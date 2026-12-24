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

test('an ad blocker does not take the app away', async ({ page, context }) => {
  await signIn(page)
  await page.evaluate(() => navigator.serviceWorker.ready)
  await expect.poll(() => page.evaluate(async () => (await caches.keys()).length)).toBe(1)

  // It empties what the app kept, and leaves its own mark.
  await page.evaluate(async () => {
    for (const name of await caches.keys()) await caches.delete(name)
    await caches.open('of-the-ad-blocker')
  })
  await page.reload()
  await expect(page.getByRole('navigation')).toBeVisible()
  await expect.poll(() => page.evaluate(async () => (await caches.keys()).length)).toBe(2)
  await expect.poll(() => page.evaluate(async () => !!(await caches.match('/')))).toBe(true)
  await context.setOffline(true)
  await page.reload()
  await expect(page.getByRole('navigation')).toBeVisible()
  await context.setOffline(false)
})

test('looks for a new version when the person comes back', async ({ page }) => {
  await page.addInitScript(() => {
    ServiceWorkerRegistration.prototype.update = function () {
      document.documentElement.dataset.looked = String(Number(document.documentElement.dataset.looked ?? 0) + 1)
      return Promise.resolve(this)
    }
  })
  await signIn(page)
  await page.evaluate(() => navigator.serviceWorker.ready)
  const html = page.locator('html')
  await comeBack(page)
  await expect(html).not.toHaveAttribute('data-looked') // it has just loaded
  await page.clock.setFixedTime(Date.now() + 11 * 60 * 1000)
  await comeBack(page)
  await expect(html).toHaveAttribute('data-looked', '1')
  await comeBack(page)
  await expect(html).toHaveAttribute('data-looked', '1')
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

test('notifications', async ({ page, context }) => {
  await context.grantPermissions(['notifications'])
  // The browser of the tests has no push service, so only the subscription is a stand-in.
  await page.addInitScript(() => {
    const encode = (size: number, first = 1) => Uint8Array.from({ length: size }, (_, i) => (i ? 1 : first)).buffer
    // A point of the curve, so that the service accepts it.
    const point = Uint8Array.from(atob('BCVxsr7N/eNgVRqvHtD0zTZsEc6+VV+JvLexhqUzORcxaOzi6+AYWXvTBHm4bjyPjs7Vd8pZGH6SRpkNtoIAiw4='), (c) => c.charCodeAt(0)).buffer
    const saved = () => sessionStorage.getItem('stand-in')
    const make = () => ({
      endpoint: 'https://fcm.googleapis.com/fcm/send/e2e',
      options: { applicationServerKey: Uint8Array.from(atob(saved()!), (c) => c.charCodeAt(0)).buffer },
      getKey: (name: string) => (name === 'auth' ? encode(16) : point),
      unsubscribe: async () => (sessionStorage.removeItem('stand-in'), true),
    })
    Object.assign(PushManager.prototype, {
      getSubscription: async () => (saved() ? make() : null),
      subscribe: async ({ applicationServerKey: key }: { applicationServerKey: Uint8Array }) => {
        sessionStorage.setItem('stand-in', btoa(String.fromCharCode(...key)))
        return make()
      },
    })
  })
  let tested = 0
  await page.route('**/api/push/test', (route) => (tested++ ? route.fulfill({ status: 204 }) : route.abort()))
  await signIn(page)
  await page.evaluate(() => navigator.serviceWorker.ready)
  await open(page, 'Ajustes')
  const on = page.getByRole('button', { name: 'Ligar neste aparelho', exact: true }) // the other name contains it
  const off = page.getByRole('button', { name: 'Desligar neste aparelho' })
  await on.click()
  await expect(page.getByText('Não consegui ligar os avisos.')).toBeVisible()
  await expect(on).toBeEnabled()
  await on.click()
  await expect(off).toBeVisible()
  await page.reload()
  await expect(off).toBeVisible()
  const state = async () => (await (await page.request.get('/api/push')).json()).endpoint
  expect(await state()).toContain('/e2e')

  // What the push service would deliver.
  const cdp = await context.newCDPSession(page)
  const registered = new Promise<string>((found) =>
    cdp.on('ServiceWorker.workerRegistrationUpdated', ({ registrations }) => registrations[0] && found(registrations[0].registrationId)))
  await cdp.send('ServiceWorker.enable')
  const message = { title: 'Vence amanhã', body: 'Aluguel', tag: 'due', url: '/#saidas' }
  const deliver = async () =>
    cdp.send('ServiceWorker.deliverPushMessage', { origin: new URL(page.url()).origin, registrationId: await registered, data: JSON.stringify(message) })
  const shown = () => page.evaluate(async () => (await (await navigator.serviceWorker.ready).getNotifications()).map((n) => `${n.title}: ${n.body} ${n.data}`))
  // Once, the browser took this stand-in for a delivery and nothing came of it. Another try tells
  // that from a worker that does not show it. The tag makes the repeated ones a single notification.
  await expect(async () => {
    await deliver()
    await expect.poll(shown, { timeout: 1_000 }).toEqual(['Vence amanhã: Aluguel /#saidas'])
  }).toPass({ timeout: 10_000 })

  // The screen reads it again as soon as the service forgot the device, which must not bring it back.
  await page.route('**/api/push', async (route) => {
    if (route.request().method() !== 'DELETE') return route.continue()
    const response = await route.fetch()
    const read = page.waitForResponse((r) => r.url().endsWith('/api/push') && r.request().method() === 'GET')
    await comeBack(page)
    await read
    await page.waitForTimeout(300) // for what the screen does with it
    await route.fulfill({ response })
  })
  await off.click()
  await expect(on).toBeVisible()
  expect(await state()).toBeNull()
  await page.unroute('**/api/push')
  await on.click()
  await expect(off).toBeVisible()
  await page.getByRole('button', { name: 'Sair' }).click()
  await expect(page.getByRole('button', { name: 'Entrar' })).toBeVisible()
  await signIn(page)
  await open(page, 'Ajustes')
  await expect(on).toBeVisible()
})

test('the lock of the app', async ({ page, context }) => {
  const cdp = await context.newCDPSession(page)
  await cdp.send('WebAuthn.enable')
  const { authenticatorId } = await cdp.send('WebAuthn.addVirtualAuthenticator', {
    options: { protocol: 'ctap2', transport: 'internal', hasResidentKey: true, hasUserVerification: true, isUserVerified: true, automaticPresenceSimulation: true },
  })
  const recognized = (isUserVerified: boolean) => cdp.send('WebAuthn.setUserVerified', { authenticatorId, isUserVerified })
  await signIn(page)
  await open(page, 'Ajustes')
  await page.getByRole('button', { name: 'Ligar bloqueio' }).click()
  await expect(page.getByRole('button', { name: 'Desligar bloqueio' })).toBeVisible()
  await page.reload() // still in use
  await expect(page.getByRole('button', { name: 'Desligar bloqueio' })).toBeVisible()

  // Opening the app again asks who it is, and shows nothing until then.
  await recognized(false)
  const again = async () => {
    await page.evaluate(() => sessionStorage.clear())
    await page.goto('/?again')
  }
  await again()
  const unlock = page.getByRole('button', { name: 'Desbloquear', exact: true })
  const opens = async () => {
    await recognized(true)
    const inside = page.getByRole('navigation')
    await expect(async () => { // it also tries by itself, and may be faster
      if (await inside.isVisible()) return
      await unlock.click({ timeout: 1000 })
      await expect(inside).toBeVisible({ timeout: 2000 })
    }).toPass()
  }
  await unlock.click()
  await expect(page.getByRole('alert')).toContainText('Não consegui confirmar que é você.')
  await expect(page.getByText('R$')).toHaveCount(0)
  await expect(page.getByRole('navigation')).toHaveCount(0)

  // What the service answers when it is locked too.
  await page.route('**/api/transactions', (route) => (route.request().method() === 'POST' ? route.fulfill({ status: 423, contentType: 'application/problem+json', body: '{}' }) : route.continue()))
  await page.getByRole('button', { name: 'Lançar sem desbloquear' }).click()
  await page.getByLabel('Valor em reais').pressSequentially('4321')
  await expect(dialog(page)).not.toContainText('posso gastar')
  await expect(dialog(page).getByLabel('É um gasto fixo?')).toHaveCount(0)
  await page.getByLabel('Onde foi').fill('Padaria com o app fechado')
  await send(page, 'Lançar')
  await expect(page.getByText('Guardado. Vai ser enviado quando você desbloquear.')).toBeVisible()
  await expect(page.getByText('Padaria')).toHaveCount(0)
  await page.unrouteAll({ behavior: 'wait' })
  await opens()
  await expect(page.getByRole('navigation')).toBeVisible()
  await open(page, 'Extrato')
  await expect(page.getByRole('button', { name: /Padaria com o app fechado/ })).toHaveCount(1)
  await expect(waiting(page)).toHaveCount(0)

  // When the device recognizes the person, opening the app is enough.
  await again()
  await expect(page.getByRole('navigation')).toBeVisible()

  // Without a connection, the device checks it alone.
  await context.setOffline(true)
  await again()
  await expect(page.getByRole('navigation')).toBeVisible()
  await context.setOffline(false)

  // Time without use locks it too.
  await page.evaluate(() => sessionStorage.setItem('comanda.open', String(Date.now() - 6 * 60 * 1000)))
  await recognized(false)
  await page.keyboard.press('Shift')
  await expect(unlock).toBeVisible()
  await opens()
  await expect(page.getByRole('navigation')).toBeVisible()

  // The service locked first, with the form open. The purchase is not lost, and goes after unlocking.
  await recognized(false)
  await page.route('**/api/transactions', (route) => (route.request().method() === 'POST' ? route.fulfill({ status: 423, contentType: 'application/problem+json', body: '{}' }) : route.continue()))
  await page.getByRole('navigation').getByRole('button', { name: 'Lançar' }).click()
  await page.getByLabel('Valor em reais').pressSequentially('1111')
  await page.getByLabel('Onde foi').fill('Banca')
  await send(page, 'Lançar')
  await expect(unlock).toBeVisible()
  await page.unrouteAll({ behavior: 'wait' })
  await opens()
  await open(page, 'Extrato')
  await expect(page.getByRole('button', { name: /Banca/ })).toHaveCount(1)
  await expect(waiting(page)).toHaveCount(0)
  await open(page, 'Ajustes')
  await page.getByRole('button', { name: 'Desligar bloqueio' }).click()
  await expect(page.getByRole('button', { name: 'Ligar bloqueio' })).toBeVisible()
  await again()
  await expect(page.getByRole('navigation')).toBeVisible()
})

test('devices, export and deletion', async ({ page, browser }) => {
  const phone = await browser.newContext({ viewport: { width: 390, height: 844 } })
  const other = await phone.newPage()
  await signIn(other)
  await signIn(page)
  await open(page, 'Ajustes')
  await expect(page.getByText('Este aparelho', { exact: true })).toHaveCount(1)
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

  // Starting over, without losing what was set up.
  await page.getByRole('button', { name: 'Limpar lançamentos' }).click()
  await page.getByLabel('Para confirmar, digite limpar').fill('excluir')
  await send(page, 'Limpar para sempre')
  await expect(page.getByRole('alert')).toHaveText('Digite limpar para confirmar.')
  await page.getByLabel('Para confirmar, digite limpar').fill('limpar')
  await send(page, 'Limpar para sempre')
  await expect(page.getByText('Lançamentos apagados')).toBeVisible()
  await expect(dialog(page)).toBeHidden()
  await expect(page.getByRole('button', { name: /^Cartão / })).toBeVisible()
  await open(page, 'Início')
  await expect(page.getByText('Nada lançado neste ciclo.')).toBeVisible()
  await expect(page.locator('.slip')).toContainText('Posso gastar') // the income stayed
  await open(page, 'Ajustes')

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
