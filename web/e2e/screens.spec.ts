import AxeBuilder from '@axe-core/playwright'
import { expect } from '@playwright/test'

import { add, choose, dialog, open, signIn, test } from './helpers'

// These only read what app.spec.ts left behind, so they can run at the same time.
test.describe.configure({ mode: 'parallel' })

for (const colorScheme of ['light', 'dark'] as const) {
  test(`every screen is accessible and fits, ${colorScheme}`, async ({ page }, info) => {
    test.setTimeout(120_000) // many screens and sizes
    await page.emulateMedia({ colorScheme, reducedMotion: 'reduce' })
    const check = async (name: string) => {
      for (const width of [1360, 390, 320]) {
        await page.setViewportSize({ width, height: 844 })
        const wide = await page.evaluate(() =>
          [...document.querySelectorAll('main *, dialog *')].filter((e) => !e.closest('.sr') && (e.getBoundingClientRect().right > innerWidth + 1 || (e.clientWidth > 0 && e.scrollWidth > e.clientWidth + 1 && e.tagName !== 'SELECT'))).map((e) => `${e.className || e.tagName}: ${e.textContent?.slice(0, 40)}`))
        expect(wide, `${name} at ${width}`).toEqual([])
        expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth), `${name} at ${width}`).toBeLessThanOrEqual(0)
        await page.screenshot({ path: info.outputPath(`${name}-${width}.png`), fullPage: true })
      }
      const { violations } = await new AxeBuilder({ page }).analyze()
      expect(violations.map((v) => `${name}: ${v.id} ${v.nodes.map((n) => n.target).join(' ')}`)).toEqual([])
    }
    await page.goto('/')
    await expect(page.getByRole('button', { name: 'Entrar' })).toBeVisible()
    await check('sign-in')
    await signIn(page)
    for (const [name, title] of [['Início', 'home'], ['Extrato', 'statement'], ['Faturas', 'invoices'], ['Comandas', 'people'], ['Ajustes', 'settings']] as const) {
      await open(page, name)
      await expect(page.locator('.row, .mini').first()).toBeVisible()
      await check(title)
    }
    for (const [hash, title] of [['plano', 'Plano do ciclo'], ['saidas', 'O que sai da conta'], ['ciclos', 'Ciclos anteriores']] as const) {
      await page.goto(`/#${hash}`)
      await expect(page.getByRole('heading', { level: 1, name: title })).toBeVisible()
      await expect(page.getByText('Carregando')).toHaveCount(0)
      await check(hash)
    }
    await open(page, 'Comandas')
    await page.getByRole('link', { name: /^Ana/ }).click()
    await expect(page.locator('.items.tab')).toBeVisible()
    await check('tab')
    for (const name of ['Editar', 'Registrar pagamento', 'Pôr na comanda']) {
      await page.getByRole('button', { name }).click()
      await check(name.replace(/\W/g, ''))
      await page.keyboard.press('Escape')
    }
    await page.goto('/#plano')
    for (const name of [/^Renda/, /^Fechamento/, 'Adicionar gasto fixo', /^Aluguel/]) {
      await page.getByRole('button', { name }).click()
      await check(String(name).replace(/\W/g, ''))
      await page.keyboard.press('Escape')
    }
    await open(page, 'Ajustes')
    await page.getByRole('button', { name: 'Excluir minha conta' }).click()
    await check('delete')
    await page.keyboard.press('Escape')
    await page.getByRole('button', { name: 'Limpar lançamentos' }).click()
    await check('clear')
    await page.keyboard.press('Escape')
    await page.getByRole('button', { name: /^Cartão / }).click()
    await check('card')
    await page.keyboard.press('Escape')
    await add(page).click()
    await page.getByLabel('Valor em reais').pressSequentially('300')
    await page.getByText('Dividir', { exact: true }).click()
    await page.getByRole('checkbox', { name: 'Ana' }).check()
    await check('purchase')
    await dialog(page).getByLabel('Parcelas').selectOption('3 vezes')
    await check('form')
    await page.keyboard.press('Escape')
    await open(page, 'Ajustes')
    await page.getByRole('button', { name: 'Adicionar categoria' }).click()
    await check('icons')
    await page.keyboard.press('Escape')
    await open(page, 'Faturas')
    await page.locator('.months ~ .rows .row').first().click()
    await check('plan')
    await page.keyboard.press('Escape')
    await page.locator('.cols button').nth(2).click()
    await check('invoice')
    await page.route('**/api/plans?*', async (route) => {
      const response = await route.fetch()
      const plans = await response.json()
      Object.assign(plans[0].installments[0], { expected: true, missing: true })
      await route.fulfill({ response, json: plans })
    })
    await page.reload()
    await expect(page.getByRole('heading', { name: 'Não vieram na fatura' })).toBeVisible()
    await check('missing')
    await page.locator('.card').filter({ hasText: 'Não vieram na fatura' }).locator('.row').click()
    await check('missing-plan')
    await page.keyboard.press('Escape')
    await open(page, 'Início')
    await expect(page.getByRole('link', { name: /não veio na fatura/ })).toBeVisible()
    await check('home-missing')
    await page.unroute('**/api/plans?*')
    await page.evaluate(() => dispatchEvent(Object.assign(new Event('beforeinstallprompt', { cancelable: true }), { prompt: () => {} })))
    await expect(page.locator('.install')).toBeAttached()
    await check('install')
    // What was left behind is an invoice with more refunds than purchases, which has nothing to compare.
    await page.route('**/api/cycle?*', async (route) => {
      const response = await route.fetch()
      const cycle = await response.json()
      cycle.cards.forEach((card: { invoice_cents: number }) => (card.invoice_cents = 123456))
      await route.fulfill({ response, json: cycle })
    })
    await page.reload()
    await page.getByRole('button', { name: /^Conferir/ }).first().click()
    await page.getByLabel('Total no app do banco').fill('100')
    await page.getByRole('dialog').getByRole('button', { name: 'Conferir' }).click()
    await check('compare')
    await page.keyboard.press('Escape')
    await page.getByRole('button', { name: 'Ver a conta' }).click()
    await page.locator('.categories .row').first().click()
    await check('open')
    for (const name of ['Parcelas', 'Comandas']) {
      await page.locator('.switch').getByRole('button', { name }).click()
      await check(`home-${name}`)
    }
    await page.locator('.switch').getByRole('button', { name: 'Categorias' }).click()
    await page.getByRole('button', { name: 'Esconder valores' }).click()
    await check('hidden')
    await page.getByRole('button', { name: 'Esconder valores' }).click()
    await page.locator('.categories .row').first().click()
    await page.getByRole('link', { name: 'Ver no extrato' }).click()
    await expect(page.locator('.found')).toBeVisible()
    await check('category')
    await page.getByLabel('Buscar nos últimos 12 meses').fill('loja')
    await check('search')
    await page.goto('/#importar')
    await expect(page.getByRole('heading', { name: 'Importações' })).toBeVisible()
    await check('import')
    const difference = { transaction_id: crypto.randomUUID(), description: 'Loja de nome bem comprido', installment: { number: 2, count: 3 }, was_cents: -9999, cents: -8900 }
    await page.route('**/api/imports/review*', async (route) => {
      const response = await route.fetch()
      const forecast = { cycle: '2027-02', total_cents: -13900, same: 1, others: 1, items: [difference, { ...difference, transaction_id: crypto.randomUUID(), cents: null }, { ...difference, transaction_id: null, was_cents: null }] }
      await route.fulfill({ response, json: { ...(await response.json()), items: [], forecast } })
    })
    await choose(page, 'card')
    await expect(page.getByRole('heading', { name: 'O banco não vai cobrar' })).toBeVisible()
    await check('forecast')
    await page.unroute('**/api/imports/review*')
    await page.getByRole('button', { name: 'Cancelar' }).click()
    // The account exists by now, and its import was undone.
    await choose(page, 'checking')
    await expect(page.getByRole('heading', { name: 'Novos' })).toBeVisible()
    await check('review')
    await page.getByRole('button', { name: /^Dividir/ }).first().click()
    await check('share')
    await page.addInitScript(() => (navigator.credentials.get = () => Promise.reject(new Error('refused'))))
    await page.route('**/api/me', async (route) => {
      const response = await route.fetch()
      await route.fulfill({ response, json: { ...(await response.json()), lock: 'AAAA' } })
    })
    await page.reload()
    await page.getByRole('button', { name: 'Desbloquear', exact: true }).click()
    await page.getByText('Não consigo desbloquear').click()
    await expect(page.getByRole('alert')).toBeVisible()
    await check('locked')
  })
}
