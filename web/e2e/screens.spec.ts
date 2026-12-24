import AxeBuilder from '@axe-core/playwright'
import { expect, type Page, type TestInfo } from '@playwright/test'

import { add, choose, dialog, friendPage, open, signIn, test } from './helpers'

// These only read what app.spec.ts left behind, so they can run at the same time.
test.describe.configure({ mode: 'parallel' })

/** Looks at a screen in every width, with a picture of each one. */
function checker(page: Page, info: TestInfo) {
  return async (name: string) => {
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
}

for (const colorScheme of ['light', 'dark'] as const) {
  test(`every screen is accessible and fits, ${colorScheme}`, async ({ page }, info) => {
    test.setTimeout(120_000) // many screens and sizes
    await page.emulateMedia({ colorScheme, reducedMotion: 'reduce' })
    const check = checker(page, info)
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
    // Whatever the day is, a cycle just ended with something to decide.
    const ended = { cycle: '2026-12', save_cents: 80000, left_cents: 15000, seen: false }
    const goals = async (change: object) => {
      await page.unroute('**/api/goals?*')
      await page.route('**/api/goals?*', async (route) => {
        const response = await route.fetch()
        const all = await response.json()
        const other = { ...all.goals[0], id: crypto.randomUUID(), name: 'Uma reserva de nome bem comprido', due: null, start_cents: 0, used_cents: 0, uses: [], cycles: [] }
        await route.fulfill({ response, json: { ...all, free_cents: 113000, goals: [...all.goals, other, { ...other, id: crypto.randomUUID(), name: 'Pronta', saved_cents: 360000 }], ...change } })
      })
      await page.reload()
    }
    await page.goto('/#metas')
    await goals({ closed: ended })
    await page.getByRole('button', { name: 'Pôr nas metas' }).click()
    await check('goals-put')
    await page.keyboard.press('Escape')
    await open(page, 'Início')
    await expect(page.getByRole('heading', { name: 'O ciclo fechou' })).toBeVisible()
    await check('home-closed')
    await goals({ closed: ended, free_cents: -12000 })
    await page.getByRole('button', { name: 'Escolher de qual meta tirar' }).click()
    await check('goals-take')
    await page.keyboard.press('Escape')
    await check('home-short')
    await goals({ closed: null })
    await page.goto('/#metas')
    await expect(page.getByRole('heading', { name: 'Sem meta' })).toBeVisible()
    await check('goals')
    await page.getByRole('link', { name: /^Viagem/ }).click()
    await expect(page.getByRole('heading', { name: 'O que entrou e saiu' })).toBeVisible()
    await check('goal')
    await page.getByRole('button', { name: 'Editar' }).click()
    await check('goal-form')
    await page.keyboard.press('Escape')
    await page.getByRole('button', { name: 'Usar', exact: true }).click()
    await page.getByLabel('Valor em reais').pressSequentially('12345')
    await check('goal-use')
    await page.keyboard.press('Escape')
    await goals({ goals: [] })
    await page.goto('/#metas')
    await expect(page.getByRole('button', { name: 'Criar uma meta' })).toBeVisible()
    await check('goals-none')
    await page.unroute('**/api/goals?*')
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

  test(`a tab in two accounts is accessible and fits, ${colorScheme}`, async ({ page, browser }, info) => {
    test.setTimeout(120_000)
    await page.emulateMedia({ colorScheme, reducedMotion: 'reduce' })
    const check = checker(page, info)
    await signIn(page)
    await page.goto('/#comandas')
    await page.getByRole('link', { name: /^Ana/ }).click()
    // The answers are made up, because both themes use the same tab at the same time.
    const link = async (change: object | null) => {
      await page.unroute('**/api/people**')
      await page.route('**/api/people**', async (route) => {
        const response = await route.fetch()
        const got = await response.json()
        for (const p of Array.isArray(got) ? got : [got.person]) if (p.name === 'Ana') p.link = change && { name: null, code: null, until: null, claim: null, ...change }
        await route.fulfill({ response, json: got })
      })
      await page.reload()
    }
    await link(null)
    await page.getByRole('button', { name: 'Convidar Ana' }).click()
    await check('invite')
    await page.keyboard.press('Escape')
    await link({ code: '7K2MQ9XD', until: '2027-01-05T12:00:00Z' })
    await expect(page.getByRole('heading', { name: 'Convite esperando Ana' })).toBeVisible()
    await check('invited')
    await page.getByRole('button', { name: 'Ver convite' }).click()
    await check('code')
    await page.keyboard.press('Escape')
    const claim = { id: crypto.randomUUID(), amount_cents: 123456, date: '2026-12-22', refused: false, match: { transaction_id: crypto.randomUUID(), date: '2026-12-22', description: 'Transferência recebida de um nome bem comprido' } }
    await link({ name: 'Ana Prado de Nome Bem Comprido', claim })
    await expect(page.getByRole('heading', { name: /^Ligada/ })).toBeVisible()
    await check('linked')
    await page.getByRole('button', { name: 'Recebi', exact: true }).click()
    await check('received')
    await page.getByLabel(/^É outro/).check()
    await check('received-new')
    await page.keyboard.press('Escape')
    await page.getByRole('button', { name: 'Desligar' }).click()
    await check('unlink')

    const friend = await friendPage(browser)
    await friend.emulateMedia({ colorScheme, reducedMotion: 'reduce' })
    const see = checker(friend, info)
    const month = { cycle: '2027-02', amount_cents: 1000 }
    const tab = { id: crypto.randomUUID(), name: 'Carla Nogueira de Nome Bem Comprido', color: 0, closed: false, owed_cents: 123456, late_cents: 0, late_since: null, due: '2027-01-04', next: [month, { ...month, cycle: '2027-03' }], counts: true, news: true, claim: null }
    const item = { date: '2026-12-22', description: 'Jantar', installment: null, amount_cents: 60000, payment: false, new: true }
    const items = [item, { ...item, description: 'Uma compra de nome bem comprido na loja', installment: { number: 10, count: 12 }, amount_cents: 88456, new: false }, { ...item, amount_cents: -5000, new: false }, { ...item, payment: true, amount_cents: -20000, new: false }]
    const owed = async (change: object) => {
      await friend.unroute('**/api/owed**')
      await friend.route('**/api/owed**', (route) => {
        const now = { ...tab, ...change }
        const { pathname } = new URL(route.request().url())
        return pathname.endsWith('/seen') ? route.fulfill({ status: 204 }) : route.fulfill({ json: pathname.endsWith('/owed') ? [now] : { tab: now, items } })
      })
      await friend.reload()
    }
    await friend.route('**/api/invitations/preview', (route) => route.fulfill({ json: { name: tab.name } }))
    await friend.goto('/#convite/7K2MQ9XD')
    await expect(friend.getByRole('button', { name: 'Aceitar' })).toBeVisible()
    await see('invitation')
    await friend.goto('/#convite')
    await expect(friend.getByLabel('Código do convite')).toBeVisible()
    await see('invitation-code')
    await friend.goto('/#comandas')
    await owed({})
    await expect(friend.locator('.mini').first()).toBeVisible()
    await see('owed-list')
    await friend.goto(`/#devo/${tab.id}`)
    await friend.getByRole('button', { name: 'Conferir a conta' }).click()
    await see('owed')
    await friend.getByRole('button', { name: 'Já paguei' }).click()
    await see('pay')
    await friend.keyboard.press('Escape')
    await friend.getByRole('button', { name: 'Sair desta comanda' }).click()
    await see('leave')
    const said = { id: crypto.randomUUID(), amount_cents: 123456, date: '2026-12-22', refused: false }
    await owed({ claim: said, late_cents: 5000, late_since: '2026-12-01', news: false })
    await expect(friend.getByRole('heading', { name: /^Esperando/ })).toBeVisible()
    await see('owed-waiting')
    await owed({ claim: { ...said, refused: true } })
    await expect(friend.getByRole('heading', { name: /não encontrou/ })).toBeVisible()
    await see('owed-refused')
    await friend.goto('/#inicio')
    await expect(friend.getByRole('heading', { name: 'Para pagar' })).toBeVisible()
    await see('owed-home')
    await friend.context().close()
  })
}
