import AxeBuilder from '@axe-core/playwright'
import { expect, type Page, test as base } from '@playwright/test'

// Every test also fails on script errors and on what the Content Security Policy blocks.
const test = base.extend<{ page: Page }>({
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

const slip = (page: Page) => page.locator('.slip .big')
const nav = (page: Page, name: string) => page.getByRole('navigation').getByRole('link', { name })
// Waits for the new screen, because the old one also has rows with the same words.
async function open(page: Page, name: string) {
  await nav(page, name).click()
  await expect(page.getByRole('heading', { level: 1, name })).toBeAttached()
}
const add = (page: Page) => page.getByRole('navigation').getByRole('button', { name: 'Lançar' })
const dialog = (page: Page) => page.getByRole('dialog')
const send = (page: Page, name: string) => dialog(page).getByRole('button', { name, exact: true }).click()

async function signIn(page: Page) {
  await page.goto('/')
  await page.getByRole('button', { name: 'Entrar' }).click()
  await expect(page.getByRole('navigation')).toBeVisible()
}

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
  await expect(page.locator('.items')).toContainText('Restaurantes')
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
  await page.route('**/api/transactions', async (route) => {
    if (route.request().method() !== 'POST') return route.continue()
    await route.fetch() // the service records it
    await route.abort() // and the phone never knows
  })
  await add(page).click()
  await page.getByLabel('Valor em reais').pressSequentially('1000')
  await page.getByLabel('Onde foi').fill('Farmácia')
  await send(page, 'Lançar')
  await expect(page.getByRole('alert')).toContainText('Sem conexão')

  // The second attempt finds the first one recorded, but the correction does not get through.
  await page.unroute('**/api/transactions')
  await page.route('**/api/transactions/*', (route) => route.abort())
  await page.getByLabel('Valor em reais').fill('2000')
  await send(page, 'Lançar')
  await expect(page.getByRole('alert')).toContainText('Sem conexão')
  await page.unroute('**/api/transactions/*')
  await send(page, 'Lançar')
  await expect(dialog(page)).toBeHidden()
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
  await page.route('**/api/transactions', (route) => route.abort())
  await page.keyboard.press('Enter')
  await expect(page.getByRole('status')).toContainText('Não consegui desfazer.')
  await page.unroute('**/api/transactions')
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
  await computer.evaluate(() => document.dispatchEvent(new Event('visibilitychange', { bubbles: true })))
  await expect(slip(computer)).toHaveText('R$100,00')
  await computer.close()
})

test('other months and the statement', async ({ page }) => {
  await signIn(page)
  await open(page, 'Extrato')
  await expect(page.locator('.row')).toHaveCount(4)
  await page.getByRole('button', { name: 'Mês anterior' }).click()
  await expect(page.getByText(/^Nada lançado em/)).toBeVisible()
  await page.getByRole('button', { name: 'Próximo mês' }).click()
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
  await send(page, 'Salvar nome')
  await expect(page.getByRole('button', { name: /^Cartão Cartão de crédito/ })).toBeVisible()

  await page.getByRole('button', { name: 'Adicionar categoria' }).click()
  await page.getByLabel('Nome').fill('mercado')
  await send(page, 'Adicionar categoria')
  await expect(page.getByRole('alert')).toHaveText('Já existe uma categoria com esse nome.')
  await page.getByLabel('Nome').fill('Pets')
  await send(page, 'Adicionar categoria')
  await expect(page.getByRole('button', { name: 'Pets' })).toBeVisible()

  await page.getByRole('button', { name: 'Mercado' }).click()
  await send(page, 'Excluir categoria')
  await send(page, 'Excluir mesmo assim')
  await open(page, 'Início')
  await expect(page.locator('.items')).toContainText('Sem categoria')
})

test('without the service, says so and recovers', async ({ page }) => {
  await signIn(page)
  await page.route('**/api/**', (route) => route.abort())
  await page.reload()
  await expect(page.getByRole('alert')).toContainText('Não consegui falar com o servidor', { timeout: 15_000 })
  await page.unroute('**/api/**')
  await page.getByRole('button', { name: 'Tentar de novo' }).click()
  await expect(slip(page)).toBeVisible()
})

for (const colorScheme of ['light', 'dark'] as const) {
  test(`every screen is accessible and fits, ${colorScheme}`, async ({ page }, info) => {
    await page.emulateMedia({ colorScheme, reducedMotion: 'reduce' })
    const check = async (name: string) => {
      for (const width of [1360, 390, 320]) {
        await page.setViewportSize({ width, height: 844 })
        expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth), `${name} at ${width}`).toBeLessThanOrEqual(0)
        await page.screenshot({ path: info.outputPath(`${name}-${width}.png`) })
      }
      const { violations } = await new AxeBuilder({ page }).analyze()
      expect(violations.map((v) => `${name}: ${v.id} ${v.nodes.map((n) => n.target).join(' ')}`)).toEqual([])
    }
    await page.goto('/')
    await expect(page.getByRole('button', { name: 'Entrar' })).toBeVisible()
    await check('sign-in')
    await signIn(page)
    for (const [name, title] of [['Início', 'home'], ['Extrato', 'statement'], ['Ajustes', 'settings']] as const) {
      await open(page, name)
      await expect(page.locator('.row').first()).toBeVisible()
      await check(title)
    }
    await add(page).click()
    await check('form')
  })
}

test('an expired session goes back to the sign-in screen', async ({ page }) => {
  await signIn(page)
  await expect(page.getByRole('button', { name: /Mercado Bom Preço/ })).toBeVisible()
  await page.context().clearCookies()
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
