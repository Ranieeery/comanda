import { expect, type Page, type Route } from '@playwright/test'

import { add, choose, comeBack, dialog, entry, friendPage, nav, open, send, signIn, slip, test, waiting } from './helpers'

async function record(page: Page, digits: string, description: string, category = '') {
  await add(page).click()
  await page.getByLabel('Valor em reais').pressSequentially(digits)
  await page.getByLabel(/Onde foi|De onde veio/).fill(description)
  if (category) await page.getByLabel('Categoria').selectOption(category)
  await send(page, 'Lançar')
  await expect(dialog(page)).toBeHidden()
}

test.describe.configure({ mode: 'serial' })

test('first use: from an empty app to the first purchase', async ({ page }) => {
  await signIn(page)
  await page.getByRole('button', { name: 'Adicionar conta' }).click()
  await page.getByLabel('Nome').fill('Cartão Teste')
  await send(page, 'Adicionar conta')

  // The form of the purchase comes right after.
  await expect(dialog(page).getByRole('heading')).toHaveText('Lançar')
  await send(page, 'Lançar')
  await expect(page.getByRole('alert')).toHaveText('Digite o valor.')
  await page.getByLabel('Valor em reais').pressSequentially('4590')
  await expect(page.getByLabel('Valor em reais')).toHaveValue('45,90')
  await send(page, 'Lançar')
  await expect(page.getByRole('alert')).toHaveText('Escreva onde foi.')
  await page.getByLabel('Onde foi').fill('Padaria <b>Central</b>')
  await page.getByLabel('Categoria').selectOption('Restaurantes')
  await send(page, 'Lançar')

  await expect(slip(page)).toHaveText('R$45,90')
  await expect(page.locator('.categories')).toContainText('Restaurantes')
  await expect(page.getByText('Padaria <b>Central</b>')).toBeVisible()
  await expect(page.getByText(/^Hoje, /)).toBeVisible()
})

test('edits, deletes and undoes', async ({ page }) => {
  await signIn(page)
  await page.getByRole('button', { name: /Padaria/ }).click()
  await page.getByLabel('Valor em reais').fill('5000')
  await send(page, 'Salvar alterações')
  await expect(slip(page)).toHaveText('R$50,00')

  await page.getByRole('button', { name: /Padaria/ }).click()
  await send(page, 'Excluir lançamento')
  await expect(slip(page)).toHaveText('R$0,00')
  await page.getByRole('button', { name: 'Desfazer' }).click()
  await expect(slip(page)).toHaveText('R$50,00')
})

test('income does not count as spending', async ({ page }) => {
  await signIn(page)
  await add(page).click()
  await page.getByText('Entrada', { exact: true }).click()
  await page.getByLabel('Valor em reais').pressSequentially('300000')
  await page.getByLabel('De onde veio').fill('Salário')
  await send(page, 'Lançar')
  await expect(page.locator('.slip')).toContainText('Entraram R$ 3.000,00')
  await expect(slip(page)).toHaveText('R$50,00')
})

test('a lost answer does not duplicate, and keeps what was corrected', async ({ page }) => {
  await signIn(page)
  const loses = async (route: Route) => {
    if (route.request().method() !== 'POST') return route.continue()
    await route.fetch() // the service records it
    await route.abort() // and the phone never knows
  }
  await page.route('**/api/transactions', loses)
  await add(page).click()
  await page.getByLabel('Valor em reais').pressSequentially('1000')
  await page.getByLabel('Onde foi').fill('Farmácia')
  await send(page, 'Lançar')
  await expect(dialog(page)).toBeHidden()
  await expect(page.getByText('Sem conexão. Guardado neste aparelho.')).toBeVisible()

  // It is corrected while it waits, and the first version is already in the service.
  await waiting(page).getByRole('button', { name: /Farmácia/ }).click()
  await page.getByLabel('Valor em reais').fill('2000')
  await send(page, 'Salvar alterações')
  await expect(waiting(page).getByRole('button', { name: /Farmácia .*R\$ 20,00/ })).toHaveCount(1)
  await page.unrouteAll({ behavior: 'wait' }) // one more try may be on its way
  await comeBack(page)
  await expect(waiting(page)).toHaveCount(0)
  await expect(slip(page)).toHaveText('R$70,00')
  await expect(page.getByRole('button', { name: /Farmácia/ })).toHaveCount(1)
})

test('a slow answer does not close the next form, and a failed undo can be repeated', async ({ page }) => {
  await signIn(page)
  let answer = () => {}
  await page.route('**/api/transactions/*', async (route) => {
    await new Promise<void>((resolve) => (answer = resolve))
    await route.continue()
  })
  await page.getByRole('button', { name: /Farmácia/ }).click()
  await send(page, 'Salvar alterações')
  await expect(dialog(page).getByRole('button', { name: 'Fechar' })).toBeDisabled()
  await page.keyboard.press('Escape')
  await expect(dialog(page)).toBeVisible()
  answer()
  await expect(dialog(page)).toBeHidden()
  await page.unroute('**/api/transactions/*')

  await page.getByRole('button', { name: /Farmácia/ }).click()
  await send(page, 'Excluir lançamento')
  await expect(page.getByRole('button', { name: 'Desfazer' })).toBeFocused()
  await page.route('**/api/transactions?*', (route) => route.abort())
  await page.keyboard.press('Enter')
  await expect(page.locator('.toast-area')).toContainText('Não consegui desfazer.')
  await page.unroute('**/api/transactions?*')
  await page.getByRole('button', { name: 'Tentar de novo' }).click()
  await expect(slip(page)).toHaveText('R$70,00')
})

test('an account deleted on another device leaves the form', async ({ page }) => {
  await signIn(page)
  const other = await page.request.post('/api/accounts', { data: { kind: 'checking', name: 'Conta antiga' } })
  await page.reload()
  await add(page).click()
  await page.getByRole('combobox', { name: /^Conta/ }).selectOption('Conta antiga')
  await page.getByLabel('Valor em reais').pressSequentially('100')
  await page.getByLabel('Onde foi').fill('Teste')
  await page.request.delete(`/api/accounts/${(await other.json()).id}`)
  await send(page, 'Lançar')
  await expect(page.getByRole('alert')).toHaveText('Esta conta foi excluída. Escolha outra.')
  await expect(page.getByRole('combobox', { name: /^Conta/ }).locator('option')).toHaveText(['Cartão Teste'])
})

test('keyboard focus follows the forms', async ({ page }) => {
  await signIn(page)
  await add(page).focus()
  await page.keyboard.press('Enter')
  await expect(page.getByLabel('Valor em reais')).toBeFocused()
  await page.keyboard.press('Escape')
  await expect(add(page)).toBeFocused()
})

test('what is recorded on the phone shows up on the computer', async ({ page, browser }) => {
  await signIn(page)
  const computer = await browser.newPage({ viewport: { width: 1360, height: 860 } })
  await signIn(computer)
  await record(page, '3000', 'Mercado Bom Preço', 'Mercado')
  await comeBack(computer)
  await expect(slip(computer)).toHaveText('R$100,00')
  await computer.close()
})

test('other cycles and the statement', async ({ page }) => {
  await signIn(page)
  await open(page, 'Extrato')
  await expect(page.locator('.row')).toHaveCount(4)
  await page.getByRole('button', { name: 'Ciclo anterior' }).click()
  await expect(page.getByText('Nada lançado neste ciclo.')).toBeVisible()
  await page.getByRole('button', { name: 'Próximo ciclo' }).click()
  await expect(page.locator('.row')).toHaveCount(4)
})

test('accounts and categories', async ({ page }) => {
  await signIn(page)
  await open(page, 'Ajustes')
  await page.getByRole('button', { name: /Cartão Teste/ }).click()
  await send(page, 'Excluir conta')
  await send(page, 'Excluir mesmo assim')
  await expect(page.getByRole('alert')).toContainText('Esta conta tem lançamentos')
  await page.getByLabel('Nome').fill('Cartão')
  await send(page, 'Salvar alterações')
  await expect(page.getByRole('button', { name: /^Cartão Informar vencimento/ })).toBeVisible()

  await page.getByRole('button', { name: 'Adicionar categoria' }).click()
  await page.getByLabel('Nome').fill('mercado')
  await send(page, 'Adicionar categoria')
  await expect(page.getByRole('alert')).toHaveText('Já existe uma categoria com esse nome.')
  await page.getByLabel('Nome').fill('Pets')
  await page.getByRole('radio', { name: 'Pata' }).check()
  await send(page, 'Adicionar categoria')
  await page.getByRole('button', { name: 'Pets' }).click()
  await expect(page.getByRole('radio', { name: 'Pata' })).toBeChecked()
  await page.keyboard.press('Escape')

  await page.getByRole('button', { name: 'Mercado' }).click()
  await send(page, 'Excluir categoria')
  await send(page, 'Excluir mesmo assim')
  await open(page, 'Início')
  await expect(page.locator('.categories')).toContainText('Sem categoria')
})

test('instalments written by hand', async ({ page }) => {
  await signIn(page)
  await add(page).click()
  await page.getByLabel('Valor em reais').pressSequentially('10000')
  await page.getByLabel('Onde foi').fill('Tênis')
  await dialog(page).getByLabel('Parcelas').selectOption('3 vezes')
  await expect(page.getByText('Cada parcela fica em R$ 33,33')).toBeVisible()

  // The answers are lost, and the person changes their mind twice before there is a connection.
  const loses = async (route: Route) => {
    if (route.request().method() === 'POST') await route.fetch()
    await route.abort()
  }
  await page.route('**/api/plans', loses)
  await page.route('**/api/plans/*', (route) => route.abort())
  await send(page, 'Lançar')
  await expect(dialog(page)).toBeHidden()
  for (const count of ['À vista', '4 vezes']) {
    await waiting(page).getByRole('button', { name: /Tênis/ }).click()
    await dialog(page).getByLabel('Parcelas').selectOption(count)
    await send(page, 'Salvar alterações')
    await expect(dialog(page)).toBeHidden()
  }
  await page.unrouteAll({ behavior: 'wait' })
  await comeBack(page)
  await expect(waiting(page)).toHaveCount(0)

  await open(page, 'Faturas')
  await expect(page.locator('.row')).toHaveCount(1)
  await page.getByRole('button', { name: /Tênis Parcela 1 de 4/ }).click()
  await dialog(page).getByRole('button', { name: 'Encerrar as 3 parcelas futuras' }).click()
  await expect(page.getByRole('button', { name: /Tênis Parcela 1 de 4/ })).toBeVisible()
  await page.getByRole('button', { name: /Tênis/ }).click()
  await send(page, 'Excluir a compra inteira')
  await send(page, 'Excluir mesmo assim')
  await expect(page.getByText('Nenhuma compra parcelada em aberto.')).toBeVisible()
})

test('remembers the category of a store', async ({ page }) => {
  await signIn(page)
  await record(page, '100', 'Livraria Azul', 'Lazer')
  await add(page).click()
  await page.getByLabel('Onde foi').fill('LIVRARIA AZUL')
  await page.getByLabel('Valor em reais').focus()
  await expect(page.getByRole('combobox', { name: /^Categoria/ }).locator('option:checked')).toHaveText('Lazer')
})

test('imports the card, reconciles, and does not import twice', async ({ page }) => {
  await page.clock.setFixedTime('2026-12-22T15:00:00Z') // the statement is from this month
  await signIn(page)
  const [card] = await (await page.request.get('/api/accounts')).json()
  for (const [cents, description, date] of [[-3000, 'Café e prosa', '2026-12-15'], [-8990, 'Bolo', '2026-12-19']]) {
    await page.request.post('/api/transactions', {
      data: { id: crypto.randomUUID(), account_id: card.id, date, amount_cents: cents, description },
    })
  }
  await open(page, 'Extrato')
  await page.getByRole('link', { name: 'Importar' }).click()
  await page.getByLabel('Escolher arquivo OFX').setInputFiles({ name: 'x.ofx', mimeType: '', buffer: Buffer.from('nada') })
  await expect(page.getByRole('alert')).toContainText('Não reconheci este arquivo')

  await choose(page, 'card')
  await expect(page.getByRole('heading', { name: 'É a mesma compra?' })).toBeVisible()
  await expect(entry(page, 'Você lançou Café e prosa')).toHaveCount(1)
  await expect(page.getByText('1 já estava lançado')).toBeVisible()
  await expect(entry(page, 'Loja Exemplo').filter({ hasText: 'Cria também as 2 parcelas' })).toBeVisible()
  await entry(page, 'Software').getByRole('combobox').selectOption('Assinaturas')
  await entry(page, 'IOF').getByRole('button', { name: /Deixar de fora/ }).click()

  // The answer is lost, and trying again does not import twice.
  await page.route('**/api/imports', async (route) => {
    if (route.request().method() !== 'POST') return route.continue()
    await route.fetch()
    await route.abort()
  })
  await page.getByRole('button', { name: 'Importar 9 lançamentos' }).click()
  await expect(page.getByRole('alert')).toContainText('nada foi gravado pela metade')
  await page.unrouteAll({ behavior: 'wait' })
  await page.getByRole('button', { name: 'Importar 9 lançamentos' }).click()

  await expect(page.getByRole('heading', { name: 'Extrato' })).toBeVisible()
  await expect(page.getByRole('button', { name: /Café e prosa .* R\$ 35,00/ })).toHaveCount(1)
  await expect(page.getByRole('button', { name: /Café & Prosa/ })).toHaveCount(1)
  await expect(page.getByRole('button', { name: /Bolo/ })).toHaveCount(1)
  await expect(page.getByRole('button', { name: /Software .*Assinaturas/ })).toBeVisible()
  await expect(page.getByRole('button', { name: /IOF/ })).toHaveCount(0)
  // The statement taught the closing, and each instalment is in its invoice.
  await expect(page.locator('.month')).toContainText('24 nov a 24 dez')
  await expect(page.getByRole('button', { name: /Eletro Exemplo .*parcela 10 de 12/ })).toBeVisible()
  await page.getByRole('button', { name: 'Próximo ciclo' }).click()
  await expect(page.locator('.month')).toContainText('25 dez a 24 jan')
  await expect(page.getByRole('button', { name: /Eletro Exemplo .*parcela 11 de 12.*Prevista/ })).toBeVisible()

  await open(page, 'Faturas')
  await expect(page.getByRole('button', { name: /Eletro Exemplo Parcela 11 de 12, até março de 2027/ })).toBeVisible()

  // Choosing another invoice only changes the total and the list.
  const invoice = page.locator('.months')
  await expect(invoice).toContainText('Fatura de fevereiro de 2027') // the one of January is open, and in the card
  await page.getByRole('button', { name: /^Parcelas da fatura atual/ }).click()
  await expect(invoice).toContainText('já no total do cartão')
  await expect(page.getByRole('button', { name: /Eletro Exemplo Parcela 10 de 12/ })).toBeVisible()
  await page.getByRole('button', { name: /^Fatura de março de 2027/ }).click()
  await expect(invoice).toContainText('Fatura de março de 2027')
  await expect(page.getByRole('button', { name: /Eletro Exemplo Última parcela, 12 de 12/ })).toBeVisible()
  await page.getByRole('button', { name: /^Fatura de abril de 2027/ }).click()
  await expect(page.getByText('Nenhuma parcela nesta fatura.')).toBeVisible()
  await expect(invoice).toContainText('a menos que no mês anterior')
  await open(page, 'Início')
  await page.getByRole('button', { name: 'Parcelas', exact: true }).click()
  await page.getByRole('button', { name: /^Fatura de março de 2027/ }).click()
  await expect(invoice).toContainText('Fatura de março de 2027')
  await expect(page.locator('.month')).toContainText('25 dez a 24 jan') // the rest of the screen stays
  await page.getByRole('link', { name: 'Ver todas as parcelas' }).click()
  await expect(page.getByRole('heading', { level: 1, name: 'Faturas' })).toBeVisible()
  await expect(invoice).toContainText('Fatura de março de 2027')
  await page.getByRole('link', { name: 'Ver todos os gastos do ciclo' }).click()
  await expect(page.getByRole('heading', { level: 1, name: 'Extrato' })).toBeVisible()
  await expect(page.locator('.month')).toContainText('25 jan a 21 fev')
  await expect(page.getByRole('button', { name: /Eletro Exemplo .*parcela 12 de 12/ })).toBeVisible()
  await page.goto('/#importar')
  await choose(page, 'card')
  await expect(page.getByText('Os 10 lançamentos deste arquivo já foram importados.')).toBeVisible()

  // One that was imported before the app kept the balance of the bank.
  let sent: { items: unknown[]; opening_cents: number } | undefined
  await page.route('**/api/imports/review*', async (route) => {
    const response = await route.fetch()
    await route.fulfill({ response, json: { ...(await response.json()), opening_cents: 250_000 } })
  })
  await page.route('**/api/imports', async (route) => {
    if (route.request().method() !== 'POST') return route.continue()
    sent = route.request().postDataJSON()
    await route.fulfill({ status: 201, json: { id: crypto.randomUUID() } })
  })
  await page.getByRole('button', { name: 'Escolher outro arquivo' }).click()
  await choose(page, 'card')
  await page.getByRole('button', { name: 'Guardar saldo' }).click()
  await expect(page.getByText('Importação concluída')).toBeVisible()
  expect(sent).toMatchObject({ items: [], opening_cents: 250_000 })
})

test('tells of an instalment that did not come in the invoice', async ({ page }) => {
  await page.clock.setFixedTime('2026-12-22T15:00:00Z')
  await signIn(page)
  // As if the one of this month had been expected, and not in the file.
  await page.route('**/api/plans?*', async (route) => {
    const response = await route.fetch()
    const plans = await response.json()
    const found = plans.find((p: { description: string }) => p.description === 'Eletro Exemplo').installments[0]
    Object.assign(found, { expected: true, missing: true })
    await route.fulfill({ response, json: plans })
  })
  let ended = ''
  await page.route('**/api/plans/*/expected?*', (route) => {
    ended = route.request().url()
    return route.fulfill({ status: 204 })
  })
  await page.reload()
  await page.getByRole('link', { name: /1 parcela não veio na fatura/ }).click()
  await expect(page.getByRole('heading', { name: 'Não vieram na fatura' })).toBeVisible()
  await page.getByRole('button', { name: /Eletro Exemplo Parcela 10 de 12, em janeiro/ }).click()
  await expect(dialog(page)).toContainText('O banco não cobrou a parcela 10.')
  await expect(dialog(page)).toContainText('(não veio)')
  await dialog(page).getByRole('button', { name: 'Encerrar as 3 parcelas que faltam' }).click()
  await expect(page.getByText('Parcelas encerradas')).toBeVisible()
  expect(ended).toContain('after=2026-11-24') // the day before it, so that it goes too
})

test('the next invoice of the bank corrects what is expected', async ({ page }) => {
  await page.clock.setFixedTime('2026-12-22T15:00:00Z')
  await signIn(page)
  const plans = await (await page.request.get('/api/plans?from=2026-12-01')).json()
  const loja = plans.find((p: { description: string }) => p.description === 'Loja Exemplo').installments[1]
  const eletro = plans.find((p: { description: string }) => p.description === 'Eletro Exemplo').installments[1]
  // The service only calls it a forecast until the invoice opens, whatever the clock of the page says.
  const forecast = {
    cycle: '2027-02', total_cents: -13900, same: 1, others: 1,
    items: [
      { transaction_id: loja.transaction_id, description: 'Loja Exemplo', installment: { number: 2, count: 3 }, was_cents: -9999, cents: -8900 },
      { transaction_id: eletro.transaction_id, description: 'Eletro Exemplo', installment: { number: 11, count: 12 }, was_cents: -18900, cents: null },
      { transaction_id: null, description: 'Bicicleta', installment: { number: 1, count: 2 }, was_cents: null, cents: -5000 },
    ],
  }
  await page.route('**/api/imports/review*', async (route) => {
    const response = await route.fetch()
    await route.fulfill({ response, json: { ...(await response.json()), items: [], forecast } })
  })
  let sent = ''
  await page.route('**/api/forecast*', (route) => {
    sent = route.request().url()
    return route.fulfill({ status: 204 })
  })
  await page.goto('/#importar')
  await choose(page, 'card')
  await expect(page.getByText('A fatura de fevereiro de 2027 ainda não abriu.')).toContainText('R$ 139,00')
  await expect(page.getByText('1 parcela já está igual.')).toContainText('1 lançamento que não é parcela fica para quando ela abrir.')
  await expect(page.locator('.row').filter({ hasText: 'Loja Exemplo' })).toContainText('Aqui estava R$ 99,99')
  await expect(page.locator('.row').filter({ hasText: 'Bicicleta' })).toContainText('Parcela 1 de 2')
  await page.getByRole('button', { name: 'Manter mesmo assim Eletro Exemplo' }).click()
  await expect(page.getByRole('button', { name: 'Tirar da previsão Eletro Exemplo' })).toBeVisible()
  await page.getByRole('button', { name: 'Atualizar a previsão' }).click()
  await expect(page.getByText('Previsão atualizada')).toBeVisible()
  await expect(page.getByRole('heading', { level: 1, name: 'Faturas' })).toBeVisible()
  await expect(page.locator('.months')).toContainText('Fatura de fevereiro de 2027')
  expect(new URL(sent).searchParams.getAll('keep')).toEqual([eletro.transaction_id])
})

test('imports an account that does not exist yet, and undoes it', async ({ page }) => {
  await page.clock.setFixedTime('2026-12-22T15:00:00Z')
  await signIn(page)
  await page.goto('/#importar')
  await choose(page, 'checking')
  await page.getByRole('button', { name: 'Adicionar conta' }).click()
  await expect(page.getByLabel('Nome')).toHaveValue('Conta Nubank')
  await send(page, 'Adicionar conta')
  await expect(entry(page, 'Pagamento de fatura').locator('option:checked')).toHaveText('Entre minhas contas (não é gasto)')
  await entry(page, 'Pix para Ana').getByRole('combobox').selectOption('Entre minhas contas (não é gasto)')
  await page.getByRole('button', { name: 'Importar 9 lançamentos' }).click()
  await expect(page.getByRole('button', { name: /Pix para Ana Exemplo de Souza Entre contas/ })).toBeVisible()
  await open(page, 'Início')
  await expect(page.locator('.slip')).toContainText('Entraram')

  await page.goto('/#importar')
  const latest = page.locator('.review').filter({ hasText: 'Conta Nubank' })
  await latest.getByRole('button', { name: 'Desfazer' }).click()
  await latest.getByRole('button', { name: 'Desfazer importação' }).click()
  await expect(latest).toHaveCount(0)
  await open(page, 'Extrato')
  await expect(page.getByRole('button', { name: /Pix para Ana/ })).toHaveCount(0)
  await expect(page.getByRole('button', { name: /Eletro Exemplo/ })).toBeVisible()
})

const cardOf = (page: Page) => page.locator('.card').filter({ has: page.getByRole('heading', { name: 'Cartão', exact: true }) })
const centsOf = (text: string) => Number(text.replace(/\D/g, '')) * (text.includes('−') ? -1 : 1)
const slipCents = async (page: Page) => centsOf(await slip(page).innerText())
const reais = (cents: number) => (cents / 100).toLocaleString('pt-BR', { minimumFractionDigits: 2 })

test('how much can still be spent', async ({ page }) => {
  await page.clock.setFixedTime('2026-12-22T15:00:00Z')
  await signIn(page)
  await expect(page.locator('.slip')).toContainText('Gastos do ciclo')
  const spent = await slipCents(page)
  await page.getByRole('button', { name: 'Calcular quanto posso gastar' }).click()
  await send(page, 'Salvar')
  await expect(page.getByRole('alert')).toHaveText('Digite quanto entra por ciclo.')
  await page.getByLabel('Quanto entra por ciclo').pressSequentially('1000000')
  await page.getByLabel('Quanto você quer guardar').pressSequentially('100000')
  await expect(page.getByText('Ficam R$ 9.000,00 para os gastos do ciclo.')).toBeVisible()
  await send(page, 'Salvar')
  await expect(page.locator('.slip')).toContainText('Posso gastar')
  await expect(page.locator('.slip')).toContainText('por dia até 24 de dezembro')
  const start = await slipCents(page)
  expect(start).toBe(900_000 - spent)

  // The limit of the card may be what holds the person back.
  await page.getByRole('button', { name: 'Informar limite' }).click()
  await page.getByLabel('Limite').pressSequentially('300000')
  await send(page, 'Salvar alterações')
  const free = page.locator('.parts .row').filter({ hasText: 'Limite livre' })
  await expect(free).toContainText('No crédito, vale este')
  await expect(cardOf(page)).toContainText('Fatura até agora. Fecha em 25 de dezembro e vence em 4 de janeiro')
  await free.click() // its number takes the place of the one above
  await expect(cardOf(page)).toContainText('Limite livre. De R$ 3.000,00.')
  await expect(cardOf(page).locator('.num')).toHaveText((await free.locator('span').last().textContent())!)
  // The parts add up to the limit, also when the invoice is a credit, as here.
  const parts = await page.locator('.parts .row > span:last-child').allTextContents()
  expect(parts.reduce((sum, text) => sum + centsOf(text), 0)).toBe(300_000)

  // A fixed expense counts before it is paid, and then the real amount takes its place.
  await page.getByRole('link', { name: /Plano do ciclo/ }).click()
  await page.getByRole('button', { name: 'Adicionar gasto fixo' }).click()
  await page.getByLabel('Nome').fill('Aluguel')
  await page.getByLabel('Valor', { exact: true }).pressSequentially('150000')
  await page.route('**/api/fixed', async (route) => {
    await route.fetch()
    await route.abort()
  })
  await send(page, 'Adicionar')
  await expect(page.getByRole('alert')).toContainText('Sem conexão')
  await page.unroute('**/api/fixed')
  await send(page, 'Adicionar')
  await expect(page.getByRole('button', { name: /^Aluguel Dia 5/ })).toHaveCount(1)
  await page.getByRole('link', { name: 'Voltar para o início' }).click()
  await expect.poll(() => slipCents(page)).toBe(start - 150_000)

  await add(page).click()
  await page.getByLabel('Valor em reais').pressSequentially('160000')
  await page.getByLabel('Onde foi').fill('Aluguel da casa')
  await page.getByLabel('Valor em reais').focus()
  await expect(page.getByLabel('É um gasto fixo?').locator('option:checked')).toHaveText('Aluguel')
  await expect(page.locator('.after')).toContainText(((start - 160_000) / 100).toLocaleString('pt-BR', { minimumFractionDigits: 2 }))
  await send(page, 'Lançar')
  await expect.poll(() => slipCents(page)).toBe(start - 160_000)
  await page.getByRole('link', { name: /Plano do ciclo/ }).click()
  await expect(page.getByRole('button', { name: /^Aluguel Pago em 22 de dezembro .*previsto R\$ 1\.500,00/ })).toBeVisible()

  await page.getByRole('link', { name: 'Voltar para o início' }).click()
  await page.getByRole('link', { name: /O que sai da conta/ }).click()
  await expect(page.locator('.row').filter({ hasText: 'Fatura, pelo que já está nela' }).first()).toBeVisible()
  await expect(page.locator('.row').filter({ hasText: 'Aluguel' })).toHaveCount(1) // the one of this cycle is paid
})

test('compares the invoice with the one of the bank', async ({ page }) => {
  await page.clock.setFixedTime('2026-12-22T15:00:00Z')
  await signIn(page)
  const card = (await (await page.request.get('/api/accounts')).json()).find((a: { kind: string }) => a.kind === 'credit_card')
  const id = crypto.randomUUID()
  await page.request.post('/api/transactions', { data: { id, account_id: card.id, date: '2026-12-20', amount_cents: -500000, description: 'Geladeira' } })
  await page.reload()
  const row = cardOf(page)
  await expect(row.locator('.num')).toHaveText(/^R\$\s4\./) // and not the last number that the device had
  const cents = Number((await row.locator('.num').textContent())!.replace(/\D/g, ''))
  await row.getByRole('button', { name: 'Conferir' }).click()
  const bank = page.getByLabel('Total no app do banco')
  await bank.fill(String(cents))
  await send(page, 'Conferir')
  await expect(dialog(page).getByRole('status')).toHaveText('Bate, centavo por centavo.')
  await bank.fill(String(cents - 1))
  await expect(dialog(page).getByRole('status')).toBeEmpty()
  await send(page, 'Conferir')
  await expect(dialog(page).getByRole('status')).toContainText('Há R$ 0,01 a mais no Comanda.Nenhum lançamento sozinho')
  await page.keyboard.press('Escape')
  const more = { id: crypto.randomUUID(), account_id: card.id, date: '2026-12-25', amount_cents: -7777, description: 'Ceia' }
  await page.request.post('/api/transactions', { data: more })
  await page.reload()
  await row.getByRole('button', { name: 'Conferir' }).click()
  await bank.fill(String(cents + 7777))
  await bank.press('Enter')
  await expect(dialog(page).getByRole('status')).toContainText('Ceia, de 25 de dezembro, tem esse valor e está na fatura seguinte.')
  await page.request.delete(`/api/transactions/${id}`)
  await page.request.delete(`/api/transactions/${more.id}`)
})

test('a payment in advance leaves the invoice', async ({ page }) => {
  await page.clock.setFixedTime('2026-12-22T15:00:00Z')
  await signIn(page)
  const card = (await (await page.request.get('/api/accounts')).json()).find((a: { kind: string }) => a.kind === 'credit_card')
  const number = cardOf(page).locator('.num')
  const slipBefore = await slipCents(page)
  const before = centsOf(await number.innerText())
  const id = crypto.randomUUID()
  await page.request.post('/api/transactions', { data: { id, account_id: card.id, date: '2026-12-21', amount_cents: 20000, kind: 'transfer', description: 'Pagamento recebido' } })
  await page.reload()
  await expect(cardOf(page)).toContainText('Já sem R$ 200,00 que você pagou adiantado.')
  await expect.poll(async () => centsOf(await number.innerText())).toBe(before - 20000)
  expect(await slipCents(page)).toBe(slipBefore) // paying is not spending
  await page.request.delete(`/api/transactions/${id}`)
})

test('hides the values, and remembers it', async ({ page }) => {
  await page.clock.setFixedTime('2026-12-22T15:00:00Z')
  await signIn(page)
  const eye = page.getByRole('button', { name: 'Esconder valores' })
  await expect(page.locator('.tip')).toContainText('Até hoje, gastei R$')
  await eye.click()
  const values = async () => (await page.locator('body').innerText()).match(/\d,\d\d|[+−]R\$/g) // nor the signs
  expect(await values()).toBeNull()
  await page.reload()
  await expect(slip(page)).toHaveText('R$••••')
  await open(page, 'Extrato')
  await expect(page.locator('.row').first()).toBeVisible()
  expect(await values()).toBeNull()
  await expect(eye).toHaveAttribute('aria-pressed', 'true')
  await add(page).click()
  await page.getByLabel('Valor em reais').pressSequentially('1234')
  await expect(page.getByLabel('Valor em reais')).toHaveValue('12,34') // what is being typed shows
  await page.keyboard.press('Escape')
  await eye.click()
  await open(page, 'Início')
  await expect(slip(page)).toHaveText(/\d,\d\d$/)
})

test('compares each category with the cycle before', async ({ page }) => {
  await page.clock.setFixedTime('2026-12-22T15:00:00Z')
  await signIn(page)
  const [accounts, categories] = await Promise.all(['accounts', 'categories'].map(async (what) => (await page.request.get(`/api/${what}`)).json()))
  const [account, health] = [accounts[0].id, categories.find((c: { name: string }) => c.name === 'Saúde').id]
  const ids: string[] = []
  for (const [date, cents] of [['2026-10-26', -10000], ['2026-11-22', -90000], ['2026-12-10', -7700]]) {
    ids.push(crypto.randomUUID())
    await page.request.post('/api/transactions', { data: { id: ids.at(-1), account_id: account, category_id: health, date, amount_cents: cents, description: 'Consulta' } })
  }
  await page.reload()
  await expect(page.getByText('Comparado com esta altura do ciclo anterior')).toBeVisible()
  const more = page.getByRole('button', { name: /^Ver as \d+ categorias/ })
  if (await more.isVisible()) await more.click()
  await expect(page.getByRole('button', { name: /^Saúde R\$ 77,00 23% a menos/ })).toBeVisible() // the last days of that cycle do not count yet
  for (const id of ids) await page.request.delete(`/api/transactions/${id}`)
})

test('finds what was spent', async ({ page }) => {
  await page.clock.setFixedTime('2026-12-22T15:00:00Z')
  await signIn(page)
  const slice = page.locator('.categories > li').first()
  const cents = await slice.locator('b').nth(1).textContent()
  await slice.getByRole('button').first().click()
  await expect(slice.locator('.inside .row')).not.toHaveCount(0)
  await slice.getByRole('link', { name: 'Ver no extrato' }).click()
  await expect(page.getByRole('heading', { level: 1, name: 'Extrato' })).toBeVisible()
  await expect(page.locator('.found')).toContainText(`sua parte dos gastos é ${cents}`)
  await page.getByRole('link', { name: 'Ver tudo' }).click()
  await expect(page.locator('.found')).toHaveCount(0)

  await page.getByLabel('Buscar nos últimos 12 meses').fill('cafe prosa')
  await expect(page.locator('.found')).toContainText('2 lançamentos')
  await expect(page.locator('.row')).toHaveCount(2)
  await expect(page.locator('.month')).toHaveCount(0)
  await page.getByLabel('Buscar nos últimos 12 meses').fill('nada disso')
  await expect(page.locator('.found')).toHaveText('nada encontrado')
  await page.getByLabel('Buscar nos últimos 12 meses').fill('')
  await expect(page.locator('.month')).toBeVisible()
})

test('the statement can pay a fixed expense', async ({ page }) => {
  await page.clock.setFixedTime('2026-12-22T15:00:00Z')
  await signIn(page)
  await page.goto('/#importar')
  await choose(page, 'checking')
  await entry(page, 'Pix para Ana').getByRole('combobox').selectOption('Aluguel')
  let sent: { items: { description: string; fixed_id: string | null; category_id: string | null }[] } | undefined
  await page.route('**/api/imports', (route) => {
    if (route.request().method() !== 'POST') return route.continue()
    sent = route.request().postDataJSON()
    return route.abort()
  })
  await page.getByRole('button', { name: 'Importar 9 lançamentos' }).click()
  await expect(page.getByRole('alert')).toBeVisible()
  expect(sent!.items.filter((i) => i.fixed_id).map((i) => i.description)).toEqual([expect.stringContaining('Ana')])
  expect(sent!.items.some((i) => i.category_id?.startsWith('fixed'))).toBe(false)
})

test('the closing can be corrected, and the cycle turns', async ({ page }) => {
  await page.clock.setFixedTime('2026-12-22T15:00:00Z')
  await signIn(page)
  const left = await slipCents(page)
  await page.goto('/#plano')
  const closing = async (day: string) => {
    await page.getByRole('button', { name: /Fechamento da fatura/ }).click()
    await page.getByLabel('Esta fatura fecha em').fill(day)
    await send(page, 'Salvar')
  }
  await closing('2026-12-01')
  await expect(page.getByRole('alert')).toContainText('perto demais')
  await page.keyboard.press('Escape')
  await closing('2026-12-27')
  await expect(page.getByRole('button', { name: /Fechamento da fatura .*27 de dezembro/ })).toBeVisible()
  await closing('2026-12-25')
  await expect(page.getByRole('button', { name: /Fechamento da fatura .*25 de dezembro/ })).toBeVisible()

  await page.clock.setFixedTime('2026-12-25T15:00:00Z')
  await page.goto('/#ciclos')
  await page.reload()
  await page.getByRole('button', { name: /24 nov a 24 dez Sobrou/ }).click()
  await expect(page.locator('.slip')).toContainText('Guardado de verdade')
  await expect(cardOf(page)).toContainText('Fatura')
  await expect(page.locator('.tip')).toContainText('No ciclo, gastei')
  expect(await slipCents(page)).toBe(left)
  await page.getByRole('button', { name: 'Próximo ciclo' }).click()
  await expect(page.locator('.slip')).toContainText('por dia até 24 de janeiro de 2027')

  // Spending too much says so.
  await page.getByRole('link', { name: /Plano do ciclo/ }).click()
  await page.getByRole('button', { name: /^Renda/ }).click()
  await page.getByLabel('Quanto entra por ciclo').fill('100000')
  await send(page, 'Salvar')
  await open(page, 'Início')
  await expect(page.locator('.slip')).toContainText('Passei do que podia gastar')
})

test('saves for a goal, only with what the person confirms', async ({ page }) => {
  await page.clock.setFixedTime('2026-12-25T15:00:00Z')
  await signIn(page)
  const left = await slipCents(page)
  const home = page.getByRole('main')
  await expect(home.getByText('O ciclo fechou')).toHaveCount(0) // without goals it does not ask
  await home.getByRole('link', { name: /^Metas/ }).click()
  await page.getByRole('button', { name: 'Criar uma meta' }).click()
  await send(page, 'Criar meta')
  await expect(page.getByRole('alert')).toHaveText('Dê um nome para a meta.')
  await page.getByLabel('Nome').fill('Viagem para o litoral')
  await page.getByLabel('Quanto custa').pressSequentially('360000')
  await page.getByLabel('Já tenho').pressSequentially('80000')
  await page.getByLabel('Até quando').selectOption('julho de 2027')
  await expect(dialog(page)).toContainText('são R$ 467,00 por ciclo') // 2.800 in the six cycles from February to July
  await page.getByRole('radio', { name: 'Avião' }).check()
  await page.route('**/api/goals', async (route) => { // the answer is lost, and trying again makes one goal
    await route.fetch()
    await route.abort()
  })
  await send(page, 'Criar meta')
  await expect(page.getByRole('alert')).toContainText('Sem conexão')
  await page.unroute('**/api/goals')
  await send(page, 'Criar meta')
  await expect(page.getByRole('heading', { level: 1, name: 'Viagem para o litoral' })).toBeVisible()
  await expect(home).toContainText('Faltam R$ 2.800,00 para R$ 3.600,00')
  await page.getByRole('link', { name: 'Voltar para as metas' }).click()
  await page.getByRole('button', { name: 'Criar uma meta' }).click()
  await page.getByLabel('Nome').fill('Notebook')
  await page.getByLabel('Quanto custa').pressSequentially('450000')
  await send(page, 'Criar meta')
  await expect(page.getByRole('heading', { level: 1, name: 'Notebook' })).toBeVisible()

  // The cycle that ended asks, and nothing goes by itself.
  await open(page, 'Início')
  const closed = page.locator('.card').filter({ hasText: 'O ciclo fechou' })
  const saved = centsOf((await closed.locator('.num').textContent())!)
  expect(saved).toBeGreaterThan(100_000)
  await expect(closed).toContainText('Está sem meta até você escolher.')
  await closed.getByRole('button', { name: 'Pôr nas metas' }).click()
  await dialog(page).getByRole('button', { name: 'Pôr R$ 467,00 para o prazo de Viagem para o litoral' }).click()
  await dialog(page).getByLabel('Notebook').fill('99999999')
  await send(page, 'Confirmar')
  await expect(page.getByRole('alert')).toContainText('Notebook: o máximo é R$ 4.500,00.')
  await dialog(page).getByLabel('Notebook').fill('10000')
  await expect.poll(async () => centsOf((await dialog(page).locator('.pair b').textContent())!)).toBe(saved - 56_700)
  await send(page, 'Confirmar')
  await expect(dialog(page)).toHaveCount(0)
  await expect(closed).toHaveCount(0)
  expect(await slipCents(page)).toBe(left)
  await page.getByRole('link', { name: 'Ver metas' }).click()
  await expect(page.locator('.row').filter({ hasText: 'Viagem para o litoral' })).toContainText('No ritmo do prazo')
  await expect(page.locator('.card').filter({ hasText: 'chega aqui, com a sobra' })).toContainText(reais(saved - 56_700))

  // What the goal pays does not change what can still be spent.
  await page.getByRole('link', { name: /Viagem para o litoral/ }).click()
  await expect(home).toContainText('Neste você já pôs.')
  await page.getByRole('button', { name: 'Usar', exact: true }).click()
  await page.getByLabel('Valor em reais').pressSequentially('40000')
  await page.getByLabel('Onde foi').fill('Pousada')
  await expect(page.getByLabel('É um gasto fixo?')).toHaveCount(0)
  await expect(page.locator('.after')).toContainText('a meta fica comR$ 867,00')
  await send(page, 'Lançar')
  await expect(home).toContainText('Guardados, e mais R$ 400,00 já usados.')
  await expect(home.locator('.row').filter({ hasText: 'Pousada' })).toContainText('−R$ 400,00')
  await page.getByRole('button', { name: 'Devolver para sem meta' }).click()
  await dialog(page).getByLabel('Viagem para o litoral').fill('6700')
  await send(page, 'Confirmar')
  await expect(home.locator('.num')).toHaveText('R$ 800,00')
  await open(page, 'Início')
  expect(await slipCents(page)).toBe(left)
  const spent = page.getByRole('button', { name: /Pousada/ })
  await expect(spent).toContainText('Pago com a meta Viagem para o litoral')

  // Without the goal, it is a purchase like any other.
  const choose = async (goal: string) => {
    await spent.click()
    await page.getByLabel('Pagar com uma meta?').selectOption(goal)
    await send(page, 'Salvar alterações')
    await expect(dialog(page)).toHaveCount(0)
  }
  await choose('Não')
  await expect.poll(() => slipCents(page)).toBe(left - 40_000)
  await choose('Viagem para o litoral')
  await expect.poll(() => slipCents(page)).toBe(left)

  await page.goto('/#metas')
  await page.getByRole('link', { name: /Notebook/ }).click()
  await page.getByRole('button', { name: 'Editar' }).click()
  await send(page, 'Excluir meta')
  await expect(dialog(page)).toContainText('R$ 100,00 voltam para sem meta.')
  await send(page, 'Excluir mesmo assim')
  await expect(page.getByRole('heading', { level: 1, name: 'Metas' })).toBeVisible()
  await expect(page.locator('.card').filter({ hasText: 'chega aqui, com a sobra' })).toContainText(reais(saved - 40_000))
  await expect(page.locator('.row').filter({ hasText: 'Notebook' })).toHaveCount(0)
})

test('tabs of other people', async ({ page }) => {
  await page.clock.setFixedTime('2026-12-22T15:00:00Z')
  await signIn(page)
  const before = await slipCents(page)
  await add(page).click()
  await page.getByLabel('Valor em reais').pressSequentially('10000')
  await page.getByLabel('Onde foi').fill('Jantar')
  await page.getByText('Dividir', { exact: true }).click()

  // There is nobody yet, so the form asks for a name and comes back to the purchase.
  const person = page.getByRole('dialog', { name: 'Abrir uma comanda' })
  await person.getByLabel('Com quem').fill('Ana')
  await person.getByRole('button', { name: 'Abrir comanda' }).click()
  await expect(person).toBeHidden()
  await expect(page.getByLabel('Parte de Ana')).toHaveValue('50,00')
  await page.getByRole('button', { name: 'Nova pessoa' }).click()
  await person.getByLabel('Com quem').fill('ana')
  await person.getByRole('button', { name: 'Abrir comanda' }).click()
  await expect(person.getByRole('alert')).toHaveText('Já existe uma comanda de ana.')
  await person.getByLabel('Com quem').fill('Léo')
  await person.getByRole('button', { name: 'Abrir comanda' }).click()
  await expect(page.getByLabel('Parte de Léo')).toHaveValue('33,33')
  await page.getByLabel('Parte de Léo').fill('9000')
  await send(page, 'Lançar')
  await expect(page.getByRole('alert')).toHaveText('As partes passam do valor da compra.')
  await page.getByLabel('Parte de Léo').fill('1000')
  await page.getByLabel('Parte de Ana').fill('5000')
  await expect(page.getByText('Sua parte fica em R$ 40,00.')).toBeVisible()
  await send(page, 'Lançar')
  await expect(dialog(page)).toBeHidden()
  await expect.poll(() => slipCents(page)).toBe(before - 4000)
  await expect(page.getByRole('button', { name: /Jantar .*R\$ 50,00 na comanda de Ana.*R\$ 10,00 na comanda de Léo/ })).toBeVisible()

  // The next purchase in the same place remembers who it was with.
  await add(page).click()
  await page.getByLabel('Onde foi').fill('Jantar')
  await page.getByLabel('Valor em reais').pressSequentially('2000')
  await page.getByRole('button', { name: 'Da última vez foi para a comanda de Ana. Pôr de novo?' }).click()
  await dialog(page).getByLabel('Parcelas').selectOption('2 vezes')
  await send(page, 'Lançar')
  await expect(dialog(page)).toBeHidden()

  await open(page, 'Comandas')
  await expect(page.getByText('Para receber até este ciclo')).toBeVisible()
  await expect(page.locator('.num')).toHaveText('R$ 70,00')
  await page.getByRole('link', { name: /^Ana R\$ 60,00/ }).click()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Comanda de Ana')
  await expect(page.getByText('Na fatura de fevereiro de 2027')).toBeVisible()

  // A part of it is paid, which is not income.
  await page.getByRole('button', { name: 'Registrar pagamento' }).click()
  await expect(page.getByLabel('Valor em reais')).toHaveValue('60,00')
  await expect(page.getByLabel('De quem')).toHaveValue(/./)
  await expect(page.getByRole('combobox', { name: /^Conta/ }).locator('option:checked')).toHaveText('Conta Nubank')
  await page.getByLabel('Valor em reais').fill('2500')
  await send(page, 'Lançar')
  await expect(dialog(page)).toBeHidden()
  await expect(page.locator('.slip .big')).toHaveText('R$35,00')
  await expect(page.locator('.items.tab')).toContainText('Pagamento')

  // It cannot close while something is owed.
  await page.getByRole('button', { name: 'Editar' }).click()
  await send(page, 'Fechar a comanda')
  await expect(page.getByRole('alert')).toContainText('Ainda há algo para pagar')
  await page.keyboard.press('Escape')

  // After the due date of the invoice, it is late. The first is a holiday, before a weekend.
  await page.clock.setFixedTime('2027-01-05T15:00:00Z')
  await page.goto('/#comandas')
  await page.reload()
  await expect(page.getByRole('link', { name: /^Ana .*venceram em 4 de janeiro/ })).toBeVisible()
  await expect(page.getByRole('link', { name: /^Léo .*Venceu em 4 de janeiro/ })).toBeVisible()
  await page.getByRole('link', { name: /^Léo/ }).click()
  await page.getByRole('button', { name: 'Registrar pagamento' }).click()
  await send(page, 'Lançar')
  await expect(page.locator('.slip')).toContainText('Tudo certo')
  await page.getByRole('button', { name: 'Editar' }).click()
  await send(page, 'Excluir')
  await expect(page.getByRole('alert')).toContainText('Feche em vez de excluir')
  await send(page, 'Fechar a comanda')
  await expect(page.locator('.slip')).toContainText('Comanda fechada')
  await open(page, 'Comandas')
  await expect(page.getByText('1 comanda fechada')).toBeVisible()
})

test('the person also sees the tab, and pays it', async ({ page, browser }) => {
  const friend = await friendPage(browser)
  const day = '2026-12-22T15:00:00Z'
  await page.clock.setFixedTime(day)
  await friend.clock.setFixedTime(day)
  await signIn(page)
  await open(page, 'Comandas')
  await page.getByRole('link', { name: /^Ana .*Vence em 4 de janeiro/ }).click()
  await page.getByRole('button', { name: 'Convidar Ana' }).click()
  await expect(dialog(page)).toContainText('O total de uma compra dividida')
  await send(page, 'Criar convite')
  const code = (await dialog(page).locator('.code').textContent())!
  expect(code).toMatch(/^[0-9A-Z]{4}-[0-9A-Z]{4}$/)
  await page.keyboard.press('Escape')
  await expect(page.getByRole('heading', { name: 'Convite esperando Ana' })).toBeVisible()

  // She has a plan of her own, without a card.
  const account = await (await friend.request.post('/api/accounts', { data: { kind: 'checking', name: 'Conta' } })).json()
  expect((await friend.request.put('/api/cycles/2027-01/plan', { data: { income_cents: 100000, save_cents: 0 } })).status()).toBe(204)
  expect((await friend.request.post('/api/transactions', { data: { id: crypto.randomUUID(), account_id: account.id, date: '2026-12-20', amount_cents: -1000, description: 'Padaria' } })).status()).toBe(201)
  await friend.goto('/#comandas')
  await friend.getByRole('link', { name: 'Tenho um convite' }).click()
  await friend.getByLabel('Código do convite').fill('ZZZZ-ZZZZ')
  await friend.getByRole('button', { name: 'Abrir convite' }).click()
  await expect(friend.getByRole('alert')).toContainText('Este convite não existe')
  await friend.goto(`/#convite/${code}`)
  await expect(friend.getByRole('heading', { level: 1 })).toHaveText('Convite de Carla Nogueira')
  await expect(friend.getByText('R$')).toHaveCount(0) // not before accepting
  await friend.getByRole('button', { name: 'Aceitar' }).click()
  await expect(friend.getByRole('alert')).toHaveText('Escolha quando quer ver o valor.')
  await friend.getByLabel(/^Só quando a fatura fechar/).check()
  await friend.getByRole('button', { name: 'Aceitar' }).click()
  await expect(friend.getByRole('heading', { level: 1 })).toHaveText('Comanda com Carla Nogueira')

  // She never sees how much it is, on any screen, until the owner tells.
  await expect(slip(friend)).toHaveText('R$••••')
  await expect(friend.getByText('O valor aparece em 25 de dezembro, quando a fatura fechar')).toBeVisible()
  await expect(friend.getByRole('button', { name: 'Conferir a conta' })).toBeHidden()
  await expect(friend.locator('.items')).not.toContainText('60,00')
  for (const screen of ['Início', 'Comandas']) {
    await open(friend, screen)
    await expect(friend.getByRole('link', { name: /^Carla Nogueira .*Aparece em 25 de dezembro/ })).toContainText('••••')
    await expect(friend.getByText('35,00')).toHaveCount(0)
  }
  await page.reload()
  await expect(page.getByText('Ana prefere ver o valor só quando a fatura fechar, em 25 de dezembro.')).toBeVisible()
  // The card goes away as soon as the tab is read again, which may be before the rest ends.
  await page.route('**/api/me', async (route) => {
    await new Promise((resolve) => setTimeout(resolve, 500))
    await route.continue()
  })
  await page.getByRole('button', { name: 'Avisar o valor agora' }).click()
  await expect(page.getByText('Agora Ana vê o valor')).toBeVisible()
  await page.unrouteAll({ behavior: 'wait' })
  await expect(page.getByRole('button', { name: 'Avisar o valor agora' })).toBeHidden()
  await friend.getByRole('link', { name: /^Carla Nogueira/ }).click()
  await friend.reload()
  await expect(slip(friend)).toHaveText('R$35,00')
  await expect(friend.getByText('Pague até 4 de janeiro de 2027')).toBeVisible()
  await friend.getByRole('button', { name: 'Conferir a conta' }).click()
  await expect(friend.locator('.sum')).toHaveText('ComprasR$\u00a060,00Pagamentos−R$\u00a025,00Falta pagarR$\u00a035,00')
  await expect(friend.locator('.slip')).not.toContainText('Léo')

  // It only counts when she says so.
  const home = async (value: string) => {
    await open(friend, 'Início')
    await friend.reload()
    await expect(slip(friend)).toHaveText(value)
  }
  const tab = () => friend.getByRole('link', { name: /^Carla Nogueira/ }).click()
  await home('R$990,00')
  await tab()
  // The choice stays where it was put, also while it is being recorded.
  expect(await friend.getByLabel(/^Contar no que posso gastar/).evaluate((radio: HTMLInputElement) => (radio.click(), radio.checked))).toBe(true)
  await expect(friend.getByText('As compras deste ciclo já contam')).toBeVisible()
  await home('R$930,00')
  await friend.getByRole('button', { name: 'Ver a conta' }).click()
  await expect(friend.locator('.sum')).toContainText('Comandas a pagar')

  // She pays. For her it is recorded at once, and in the tab only when it is confirmed.
  await tab()
  await friend.getByRole('button', { name: 'Já paguei' }).click()
  await expect(friend.getByLabel('Quanto')).toHaveValue('35,00')
  await send(friend, 'Avisar Carla Nogueira')
  await expect(friend.getByRole('heading', { name: 'Esperando Carla Nogueira confirmar' })).toBeVisible()
  await expect(slip(friend)).toHaveText('R$35,00')
  await home('R$930,00')
  await open(friend, 'Extrato')
  await expect(friend.getByRole('button', { name: /Pix para Carla Nogueira/ })).toBeVisible()

  await open(page, 'Início')
  await page.reload()
  await expect(page.getByRole('heading', { name: 'Ana avisou que pagou' })).toBeVisible()
  await page.getByRole('button', { name: 'Não recebi' }).click()
  await expect(page.getByText('Ana vai ver que você não encontrou')).toBeVisible()
  await expect(page.getByRole('heading', { name: 'Ana avisou que pagou' })).toBeHidden()
  await home('R$930,00')
  await friend.getByRole('button', { name: 'Avisar de novo' }).click()
  await expect(friend.getByLabel(/^Lançar o Pix/)).not.toBeChecked()
  await send(friend, 'Avisar Carla Nogueira')
  await expect(dialog(friend)).toBeHidden()

  await page.goto('/#comandas')
  await page.reload()
  await page.getByRole('button', { name: 'Recebi', exact: true }).click()
  await send(page, 'Confirmar')
  await expect(page.getByText('Pagamento na comanda')).toBeVisible()
  await page.getByRole('link', { name: /^Ana R\$ 0,00/ }).click()
  await expect(page.getByRole('heading', { name: 'Ligada à conta de Ana Prado' })).toBeVisible()

  // What enters later shows as new, once.
  await page.getByRole('button', { name: 'Pôr na comanda' }).click()
  await page.getByLabel('Valor em reais').pressSequentially('1500')
  await page.getByLabel('Onde foi').fill('Farmácia')
  await send(page, 'Lançar')
  await expect(slip(page)).toHaveText('R$15,00')
  await friend.goto('/#comandas')
  await friend.reload()
  await friend.getByRole('link', { name: /^Carla Nogueira .*Tem coisa nova/ }).click()
  await expect(friend.locator('.items li').first()).toContainText('FarmáciaNovo')
  await expect(slip(friend)).toHaveText('R$••••') // what came after she was told waits again
  const eye = friend.getByRole('button', { name: 'Ocultar o valor até a fatura fechar' })
  await eye.click()
  await friend.keyboard.press('Escape')
  await expect(slip(friend)).toHaveText('R$••••')
  await eye.click()
  await send(friend, 'Ver o valor')
  await expect(slip(friend)).toHaveText('R$15,00')
  await expect(eye).toHaveAttribute('aria-pressed', 'false')
  await eye.click()
  await expect(slip(friend)).toHaveText('R$••••')
  await eye.click()
  await send(friend, 'Ver o valor')
  await expect(slip(friend)).toHaveText('R$15,00')
  await open(friend, 'Comandas')
  await expect(friend.getByRole('link', { name: /^Carla Nogueira .*Pague até/ })).toBeVisible()

  // Each one can end it, and the other keeps what is theirs.
  await tab()
  await friend.getByRole('button', { name: 'Sair desta comanda' }).click()
  await send(friend, 'Sair')
  await expect(friend.getByRole('heading', { level: 1, name: 'Comandas' })).toBeVisible()
  await expect(friend.getByRole('link', { name: /^Carla Nogueira/ })).toHaveCount(0)
  await home('R$915,00') // what counted goes on counting
  await page.reload()
  await expect(page.getByRole('button', { name: 'Convidar Ana' })).toBeVisible()
  await expect(slip(page)).toHaveText('R$15,00')
  await friend.context().close()
})

test('the statement goes to a tab', async ({ page }) => {
  await page.clock.setFixedTime('2026-12-22T15:00:00Z')
  await signIn(page)
  await page.goto('/#importar')
  await choose(page, 'checking')
  const spent = page.locator('.review').filter({ has: page.getByRole('button', { name: /^Dividir/ }) }).first()
  await spent.getByRole('button', { name: /^Dividir/ }).click()
  await dialog(page).getByText('De outra pessoa').click()
  await send(page, 'Pronto')
  await expect(page.locator('.review').getByText('Na comanda de Ana')).toHaveCount(1)
  await page.locator('.review').filter({ has: page.locator('.in') }).first().getByRole('combobox').selectOption('Ana')
  type Sent = { items: { kind: string; person_id: string | null; shares: { amount_cents: number }[]; amount_cents: number }[] }
  let sent: Sent | undefined
  await page.route('**/api/imports', (route) => {
    if (route.request().method() !== 'POST') return route.continue()
    sent = route.request().postDataJSON()
    return route.abort()
  })
  await page.getByRole('button', { name: 'Importar 9 lançamentos' }).click()
  await expect(page.getByRole('alert')).toBeVisible()
  const shared = sent!.items.filter((i) => i.shares.length)
  expect(shared.map((i) => i.shares[0]!.amount_cents)).toEqual([-shared[0]!.amount_cents])
  expect(sent!.items.filter((i) => i.kind === 'repayment' && i.person_id)).toHaveLength(1)
})

test('without the service, shows the last data, or says so and recovers', async ({ page }) => {
  await signIn(page)
  const before = await slip(page).textContent()
  await page.waitForTimeout(1200) // the data is saved once a second
  await page.route('**/api/**', (route) => route.abort())
  await page.reload()
  await expect(page.getByText(/^Sem conexão\. Mostrando os dados de hoje, /)).toBeVisible()
  await expect(slip(page)).toHaveText(before!)
  await page.evaluate(() => addEventListener('pagehide', () => localStorage.clear())) // after the app saves
  await page.reload()
  await expect(page.getByRole('alert')).toContainText('Não consegui falar com o servidor', { timeout: 15_000 })
  await page.unroute('**/api/**')
  await page.getByRole('button', { name: 'Tentar de novo' }).click()
  await expect(slip(page)).toBeVisible()
  await expect(page.getByText(/^Sem conexão/)).toHaveCount(0)
})

test('puts back the manifest that an ad blocker took out', async ({ page }) => {
  await page.route('/', async (route) => {
    const response = await route.fetch()
    await route.fulfill({ response, body: (await response.text()).replace(/<link rel="manifest"[^>]*>/, '') })
  })
  await page.goto('/')
  await expect(page.getByRole('button', { name: 'Entrar' })).toBeVisible()
  await expect(page.locator('link[rel=manifest]')).toHaveAttribute('href', '/manifest.webmanifest')
  const cdp = await page.context().newCDPSession(page)
  await expect.poll(async () => (await cdp.send('Page.getAppManifest')).url).toContain('/manifest.webmanifest')
})

test('invites to install the app', async ({ page, browser }) => {
  // The tests offer it themselves, to know when.
  const offer = (page: Page) =>
    page.evaluate(() => {
      const prompt = () => Promise.resolve(void (document.body.dataset.asked = 'yes'))
      dispatchEvent(Object.assign(new Event('beforeinstallprompt', { cancelable: true }), { prompt }))
    })
  const note = (page: Page) => page.getByRole('region', { name: 'Instalar o app' })
  await signIn(page)
  await expect(slip(page)).toBeVisible()
  await offer(page)
  await expect(note(page)).toBeInViewport({ ratio: 1 })
  await open(page, 'Extrato') // it follows to the other screens
  await note(page).getByRole('button', { name: 'Agora não' }).click()
  await expect(note(page)).toHaveCount(0)
  await page.reload()
  await expect(page.getByRole('heading', { level: 1, name: 'Extrato' })).toBeVisible()
  await offer(page)
  await expect(note(page)).toHaveCount(0)
  await open(page, 'Ajustes') // it is still in the settings
  await expect(page.getByRole('button', { name: 'Instalar', exact: true })).toBeVisible()

  // A month later it asks again, and uses the offer of the browser.
  await page.evaluate(() => localStorage.setItem('comanda.invite', String(Date.now() - 31 * 24 * 60 * 60 * 1000)))
  await page.reload()
  await offer(page)
  await note(page).getByRole('button', { name: 'Instalar' }).click()
  await expect(page.locator('body')).toHaveAttribute('data-asked', 'yes')
  await expect(note(page)).toHaveCount(0)

  // Who removed the app is invited again, because the browser only offers what is not installed.
  await page.evaluate(() => dispatchEvent(new Event('appinstalled')))
  await page.reload()
  await expect(page.getByRole('heading', { level: 1, name: 'Ajustes' })).toBeVisible()
  await expect(note(page)).toHaveCount(0)
  await offer(page)
  await expect(note(page)).toBeVisible()

  // Without the offer there is no card, because the button would not install it.
  await page.evaluate(() => localStorage.removeItem('comanda.invite'))
  await page.reload()
  await expect(slip(page).or(page.getByRole('heading', { level: 1, name: 'Ajustes' }))).toBeVisible()
  await expect(note(page)).toHaveCount(0)
  await open(page, 'Ajustes')
  await expect(page.getByText('O navegador não ofereceu a instalação direta.')).toBeVisible()
  await page.addInitScript(() => Object.assign(navigator, { getInstalledRelatedApps: async () => [{ platform: 'webapp' }] }))
  await page.reload()
  await expect(page.getByText('O Comanda já está instalado neste aparelho.')).toBeVisible()
  await expect(note(page)).toHaveCount(0)

  // A phone whose browser has no such offer gets the steps.
  const context = await browser.newContext({ viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true })
  const phone = await context.newPage()
  await phone.addInitScript(() => { delete (window as { onbeforeinstallprompt?: unknown }).onbeforeinstallprompt })
  await signIn(phone)
  await note(phone).getByRole('button', { name: 'Instalar' }).click()
  await expect(dialog(phone)).toContainText('Abra o menu do navegador')
  await send(phone, 'Entendi')
  await expect(note(phone)).toHaveCount(0)
  await context.close()
})

test('an expired session goes back to the sign-in screen', async ({ page }) => {
  await signIn(page)
  await expect(page.getByRole('button', { name: /Mercado Bom Preço/ })).toBeVisible()
  await page.request.post('/api/auth/logout') // from another device
  await nav(page, 'Extrato').click() // reads the transactions again
  await expect(page.getByRole('button', { name: 'Entrar' })).toBeVisible()
  await expect(page.getByText('Mercado Bom Preço')).toBeHidden()
})

test('offers the login with Google and explains a refusal', async ({ page }) => {
  await page.route('**/api/auth/methods', (route) => route.fulfill({ json: { google: true, local: false } }))
  await page.goto('/?login=denied')
  await expect(page.getByRole('link', { name: 'Entrar com Google' })).toHaveAttribute('href', '/api/auth/google')
  await expect(page.getByRole('button', { name: 'Entrar' })).toHaveCount(0)
  await expect(page.getByRole('alert')).toContainText('não está na lista')
  await page.reload() // the reason belongs to one attempt
  await expect(page.getByRole('link', { name: 'Entrar com Google' })).toBeVisible()
  await expect(page.getByRole('alert')).toHaveCount(0)
  await page.goto('/?login=__proto__')
  await expect(page.getByRole('link', { name: 'Entrar com Google' })).toBeVisible()
})

test('signs out', async ({ page }) => {
  await signIn(page)
  await open(page, 'Ajustes')
  await page.getByRole('button', { name: 'Sair' }).click()
  await expect(page.getByRole('button', { name: 'Entrar' })).toBeVisible()
  await page.reload()
  await expect(page.getByRole('button', { name: 'Entrar' })).toBeVisible()
})
