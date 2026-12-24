import { describe, expect, it } from 'vitest'

import type { Cycle, Fixed, Goal, Goals, Owed, Plan, Transaction } from '../api/client'
import { explainGap } from './check'
import { inCycle, leftAfter } from './cycle'
import { dayName, dayTitle, monthName, periodName, shiftDay, shiftMonth, shortMonth, today } from './dates'
import { asks, cyclesUntil, lacking, percent, perCycle, planOf, room, savedIn } from './goals'
import { setHidden } from './hidden'
import { firstOf, invoicesOf } from './invoices'
import { amount, money, roughly, typedCents } from './money'
import { check, onlyHidden, owedMoney, owedTotal } from './owed'
import { paceOf } from './pace'
import { mine, ownCents, sharesOf, type Split, splitOf, splitProblem } from './shares'
import { byCategory, categoriesBefore, changeOf, matching, noCategory, spentIn } from './summary'

describe('money', () => {
  it('formats cents', () => {
    expect(money(123456)).toBe('R$\u00a01.234,56')
    expect(money(-5)).toBe('−R$\u00a00,05')
    expect(amount(-100_000_000_000)).toBe('1.000.000.000,00')
  })
  it('hides everything but what is being typed', () => {
    const kept = new Map<string, string>()
    Object.assign(globalThis, { localStorage: { setItem: (k: string, v: string) => kept.set(k, v), removeItem: (k: string) => kept.delete(k) } })
    expect(roughly(-123456)).toBe('R$\u00a01.235')
    setHidden(true)
    expect([money(123456), money(-5), roughly(99), amount(1234)]).toEqual(['R$\u00a0••••', 'R$\u00a0••••', 'R$\u00a0••••', '12,34'])
    expect(kept.size).toBe(1)
    setHidden(false)
    expect(money(-5)).toBe('−R$\u00a00,05')
    expect(kept.size).toBe(0)
  })
  it('reads what was typed, cents first', () => {
    expect(typedCents('')).toBe(0)
    expect(typedCents('0,0')).toBe(0)
    expect(typedCents('1.234,5')).toBe(12345)
    expect(typedCents('999999999999999')).toBe(99_999_999_999)
  })
})

describe('dates', () => {
  it('knows the day in the time zone of the user', () => {
    const lateInBrazil = new Date('2027-01-01T01:30:00Z')
    expect(today('America/Sao_Paulo', lateInBrazil)).toBe('2026-12-31')
    expect(today('UTC', lateInBrazil)).toBe('2027-01-01')
  })
  it('moves between months', () => {
    expect(shiftMonth('2026-12', 1)).toBe('2027-01')
    expect(shiftMonth('2027-01', -1)).toBe('2026-12')
    expect(shiftDay('2028-03-01', -1)).toBe('2028-02-29')
  })
  it('names days and months', () => {
    expect(dayTitle('2026-12-22', '2026-12-22')).toBe('Hoje, 22 de dezembro')
    expect(dayTitle('2026-12-21', '2026-12-22')).toBe('Segunda, 21 de dezembro')
    expect(dayTitle('2026-12-19', '2026-12-22')).toBe('Sábado, 19 de dezembro')
    expect(dayTitle('2025-12-23', '2026-12-22')).toBe('Terça, 23 de dezembro de 2025')
    expect(monthName('2026-12', '2026-12-22')).toBe('dezembro')
    expect(monthName('2025-12', '2026-12-22')).toBe('dezembro de 2025')
    expect(shortMonth('2027-02')).toBe('fev')
    expect(dayName('2027-01-05', '2026-12-22')).toBe('5 de janeiro de 2027')
    expect(periodName({ from: '2026-11-24', to: '2026-12-24' }, '2026-12-22')).toBe('24 nov a 24 dez')
    expect(periodName({ from: '2026-12-25', to: '2027-01-24' }, '2026-12-22')).toBe('25 dez a 24 jan')
    expect(periodName({ from: '2025-11-24', to: '2025-12-24' }, '2026-12-22')).toBe('24 nov a 24 dez de 2025')
    expect(periodName({ from: '2026-12-01', to: '2026-12-31' }, '2026-12-22')).toBe('dezembro')
  })
})

describe('summary', () => {
  const spend = (cents: number, category: string | null = null, kind?: Transaction['kind']): Transaction => ({
    id: '', account_id: '', category_id: category, date: '2026-12-01', amount_cents: cents, description: '',
    kind: kind ?? (cents < 0 ? 'expense' : 'income'), fixed_id: null, goal_id: null, person_id: null, shares: [], installment: null, expected: false,
  })
  const market = { id: 'a', name: 'Mercado', icon: 'cart' as const }
  it('adds up each category, without what came in', () => {
    const got = byCategory([spend(-100, 'a'), spend(500_000), spend(-300), spend(-50, 'a'), spend(-10, 'deleted')], [market])
    expect(got).toEqual([{ id: noCategory, name: 'Sem categoria', icon: 'tag', cents: 310 }, { ...market, cents: 150 }])
  })
  it('subtracts refunds and leaves transfers out', () => {
    const got = byCategory([spend(-1000, 'a'), spend(300, 'a', 'refund'), spend(-5000, null, 'transfer'), spend(5000, null, 'transfer'), spend(200, 'b', 'refund')],
      [market, { id: 'b', name: 'Lazer', icon: 'ticket' }])
    expect(got).toEqual([{ ...market, cents: 700 }])
  })
  it('separates the card from the account, with the part of other people', () => {
    const on = (account_id: string, t: Transaction, shared = 0) => ({ ...t, account_id, shares: shared ? [{ person_id: 'p', amount_cents: shared }] : [] })
    const all = [on('card', spend(-1000), 400), on('card', spend(300, null, 'refund'), 100), on('bank', spend(-50)), on('bank', spend(-900, null, 'transfer')), on('bank', spend(5000))]
    expect(spentIn(all, [{ id: 'card' }])).toEqual({ cents: 700, shared: 300 })
    expect(spentIn(all, [{ id: 'bank' }])).toEqual({ cents: 50, shared: 0 })
  })
  // Cycles from the 24th to the 24th, on 22 December: two days are still to come.
  const cycle = { from: '2026-11-24', to: '2026-12-24', current: true, days_left: 3 } as Cycle
  const on = (date: string, cents: number, more: Partial<Transaction> = {}) => ({ ...spend(-cents, 'a'), date, ...more })
  it('compares with the same point of the cycle before', () => {
    const plan = { plan_id: 'p', number: 1, count: 3 }
    const before = [on('2026-10-25', 1000), on('2026-11-20', 200), on('2026-11-21', 40), on('2026-11-22', 9999), on('2026-11-23', 5, { installment: plan })]
    expect(categoriesBefore(before, cycle, '2026-12-22', [market])).toEqual(new Map([['a', 1245]]))
    expect(categoriesBefore(before, { ...cycle, current: false }, '2027-01-10', [market])).toEqual(new Map([['a', 11244]])) // both are over
  })
  it('does not compare with a cycle that was recorded from the middle on, nor before it starts', () => {
    const late = [on('2026-11-15', 1000), on('2026-10-25', 100, { installment: { plan_id: 'p', number: 1, count: 3 } })]
    expect(categoriesBefore(late, cycle, '2026-12-22', [market])).toBeNull()
    expect(categoriesBefore([on('2026-10-25', 1000)], { ...cycle, current: false }, '2026-11-01', [market])).toBeNull()
  })
  it('says how much it changed', () => {
    expect(changeOf(77, 100)).toEqual({ text: '23% a menos', tone: 'good' })
    expect(changeOf(150, 100)).toEqual({ text: '50% a mais', tone: 'bad' })
    expect(changeOf(1001, 1000)).toEqual({ text: 'igual', tone: 'same' })
    expect(changeOf(100)).toEqual({ text: 'novo', tone: 'same' })
    expect(changeOf(50_000, 100)).toEqual({ text: '500 vezes', tone: 'bad' })
  })
})

describe('pace', () => {
  const spend = (date: string, cents: number, more: Partial<Transaction> = {}): Transaction => ({
    id: '', account_id: '', category_id: null, date, amount_cents: -cents, description: '', kind: cents > 0 ? 'expense' : 'refund',
    fixed_id: null, goal_id: null, person_id: null, shares: [], installment: null, expected: false, ...more,
  })
  // Ten days, and R$ 100,00 for occasional spending.
  const cycle = (occasional: number, more: Partial<Cycle> = {}) =>
    ({ from: '2026-12-01', to: '2026-12-10', current: true, plan: { income_cents: 1, save_cents: 0 }, fixed: [{ id: 'rent' }], totals: { occasional_cents: occasional }, left_cents: 10_000 - occasional, ...more }) as Cycle
  it('adds up the occasional spending of each day', () => {
    const all = [
      spend('2026-11-28', 100), // the bank put it in this cycle
      spend('2026-12-02', 1000, { shares: [{ person_id: 'p', amount_cents: 400 }] }),
      spend('2026-12-03', -200),
      spend('2026-12-03', 5000, { fixed_id: 'rent' }),
      spend('2026-12-03', 5000, { installment: { plan_id: 'p', number: 1, count: 2 } }),
      spend('2026-12-03', 300, { fixed_id: 'one that no longer exists' }),
      spend('2026-12-03', 5000, { goal_id: 'trip' }),
      spend('2026-12-09', 700), // still to come
      spend('2026-12-01', 5000, { kind: 'transfer' }),
    ]
    const pace = paceOf(cycle(1500), all, '2026-12-04')!
    expect(pace.spent).toEqual([100, 700, 800, 800])
    expect([pace.room, pace.days, pace.expected(3), pace.expected(9)]).toEqual([10_000, 10, 4000, 10_000])
  })
  it('counts what still waits in this device', () => {
    expect(paceOf(cycle(900), [spend('2026-12-01', 500)], '2026-12-02')!.spent).toEqual([500, 900])
  })
  it('has nothing to say without a plan, without room, or before the cycle starts', () => {
    expect(paceOf(cycle(0, { plan: null }), [], '2026-12-02')).toBeNull()
    expect(paceOf(cycle(500, { left_cents: -500 }), [], '2026-12-02')).toBeNull()
    expect(paceOf(cycle(0, { current: false }), [], '2026-11-20')).toBeNull()
    expect(paceOf(cycle(500, { current: false }), [spend('2026-12-10', 500)], '2027-01-20')!.spent).toHaveLength(10)
  })
})

describe('goals', () => {
  const goal = (more: Partial<Goal> = {}) =>
    ({ id: 'trip', target_cents: 360_000, due: '2027-07', start_cents: 70_000, saved_cents: 180_000, used_cents: 40_000, cycles: [], uses: [], ...more }) as Goal
  const goals = (more: Partial<Goals> = {}): Goals => ({ cycle: '2027-01', by_card: true, free_cents: 95_000, closed: null, goals: [goal()], ...more })
  it('counts what it already paid as part of the way', () => {
    expect([lacking(goal()), percent(goal())]).toEqual([140_000, 61])
    expect([lacking(goal({ saved_cents: 400_000 })), percent(goal({ saved_cents: 400_000 }))]).toEqual([0, 100])
    expect(percent(goal({ saved_cents: 319_999, used_cents: 0, target_cents: 320_000 }))).toBe(99) // not yet
    expect(savedIn(goals())).toBe(275_000)
  })
  it('says what to put in each cycle until the month of the goal', () => {
    expect(cyclesUntil('2027-07', goals())).toBe(7)
    expect(cyclesUntil('2027-07', goals({ by_card: false }))).toBe(8) // the same cycle is December
    expect(perCycle(140_000, 7)).toBe(20_000)
    expect(perCycle(100_001, 3)).toBe(33_400) // whole reais, and never late because of the cents
    expect(planOf(goal(), goals())).toEqual({ each: 20_000, put: 0, late: false, next: 20_000 })
  })
  it('asks only for the rest of this cycle, and does not ask again after it', () => {
    const put = (cents: number) => goal({ saved_cents: 180_000 + cents, cycles: [{ cycle: '2026-12', amount_cents: 5 }, { cycle: '2027-01', amount_cents: cents }] })
    expect(planOf(put(5000), goals())).toMatchObject({ each: 20_000, next: 15_000 })
    expect(planOf(put(20_000), goals())).toMatchObject({ each: 20_000, next: 0 })
    expect(planOf(put(50_000), goals())).toMatchObject({ next: 0 })
    expect(planOf(goal({ due: '2027-01', target_cents: 220_050 }), goals())).toMatchObject({ each: 100, next: 50 }) // no more than it needs
  })
  it('has no plan without a month, when it is complete, or a late one', () => {
    expect(planOf(goal({ due: null }), goals())).toBeNull()
    expect(planOf(goal({ saved_cents: 320_000 }), goals())).toBeNull()
    expect(planOf(goal({ due: '2026-12' }), goals())).toMatchObject({ late: true })
  })
  it('takes more only while something is lacking, or to cover what it paid without having', () => {
    expect(room(goal())).toBe(140_000)
    expect(room(goal({ target_cents: 1000, saved_cents: -500, used_cents: 5000 }))).toBe(500)
    expect(room(goal({ target_cents: 1000 }))).toBeLessThanOrEqual(0)
  })
  it('asks about a cycle once, and never someone without goals', () => {
    const closed = { cycle: '2026-12', save_cents: 1, left_cents: 1, seen: false }
    expect(asks(goals({ closed }))).toBe(true)
    expect(asks(goals({ closed: { ...closed, seen: true } }))).toBe(false)
    expect(asks(goals({ closed: { ...closed, seen: true }, free_cents: -1 }))).toBe(true)
    expect(asks(goals({ closed, free_cents: -1, goals: [] }))).toBe(false)
    expect(asks(goals())).toBe(false)
  })
})

describe('search', () => {
  const t = (description: string) => ({ description }) as Transaction
  it('looks for every word, without the accents', () => {
    const all = [t('Pão de Açúcar'), t('Padaria'), t('Acucareiro')]
    expect(matching(all, ' ACUCAR  pao', () => []).map((x) => x.description)).toEqual(['Pão de Açúcar'])
    expect(matching(all, 'merc', (x) => [x.description === 'Padaria' ? 'Mercado' : undefined]).map((x) => x.description)).toEqual(['Padaria'])
  })
})

describe('the invoice of the bank', () => {
  const t = (date: string, amount_cents: number, description: string, more: Partial<Transaction> = {}) =>
    ({ date, amount_cents, description, kind: amount_cents < 0 ? 'expense' : 'refund', expected: false, ...more }) as Transaction
  const explain = (missing: number, around: { before?: Transaction[]; here?: Transaction[]; after?: Transaction[] }) =>
    explainGap(missing, { before: [], here: [], after: [], from: '2026-11-24', closes: '2026-12-25', ...around }, '2026-12-26')
  it('has nothing to explain when it is the same', () => {
    expect(explain(0, { here: [t('2026-12-01', -100, 'Loja')] })).toEqual([])
  })
  it('may have what the app put in another one', () => {
    const after = [t('2026-12-25', -1000, 'Mercado'), t('2026-12-25', -500, 'Padaria'), t('2027-01-10', -1500, 'Longe'), t('2026-12-26', -1500, 'Pix', { kind: 'transfer' })]
    expect(explain(1500, { after })).toEqual([expect.stringMatching(/^As compras de 25 de dezembro somam .* fatura seguinte/)])
    expect(explain(1000, { after })).toEqual([expect.stringMatching(/^Mercado, de 25 de dezembro, .* fatura seguinte/)])
    expect(explain(700, { before: [t('2026-11-23', -700, 'Posto'), t('2026-11-01', -700, 'Longe')] })).toEqual([expect.stringMatching(/^Posto, .* fatura anterior/)])
  })
  it('may not have something that the app has', () => {
    expect(explain(-900, { here: [t('2026-12-05', -900, 'Curso', { expected: true })] })).toEqual([expect.stringMatching(/^Curso, .* só uma previsão/)])
    expect(explain(300, { here: [t('2026-12-05', 300, 'Estorno')] })).toEqual([expect.stringMatching(/^Estorno, .*Pode não estar/)])
    expect(explain(-1500, { here: [t('2026-11-24', -1000, 'A'), t('2026-11-24', -500, 'B')] })).toEqual([expect.stringMatching(/fatura anterior/)])
    expect(explain(-1500, { here: [t('2026-12-24', -1000, 'A', { expected: true }), t('2026-12-20', -500, 'B', { expected: true })] })).toEqual([expect.stringMatching(/^As parcelas previstas/)])
  })
  it('sees what was recorded twice, or with the wrong sign', () => {
    expect(explain(-500, { here: [t('2026-12-05', -500, 'Café'), t('2026-12-07', -500, 'Cafeteria')] })).toEqual([expect.stringMatching(/^Há dois lançamentos desse valor: Café, .* e Cafeteria, /)])
    expect(explain(-500, { here: [t('2026-12-01', -500, 'Café'), t('2026-12-20', -500, 'Café')] })).toHaveLength(2)
    const fare = t('2026-12-25', -500, 'Metrô')
    expect(explain(500, { after: [fare, fare] })).toHaveLength(1)
    expect(explain(-400, { here: [t('2026-12-01', -200, 'Loja')] })).toEqual([expect.stringMatching(/sinal trocado/)])
  })
})

describe('instalments by invoice', () => {
  const cycle = { id: '2027-01' } as Cycle
  const plan = (cycles: string[], amount_cents: number, shared_cents = 0) =>
    ({ installments: cycles.map((cycle) => ({ cycle, amount_cents, shared_cents })) }) as Plan
  it('goes until the last one, with only the part of the user', () => {
    const got = invoicesOf([plan(['2026-12', '2027-01', '2027-02'], -1000, 400), plan(['2027-01', '2027-08'], -900)], cycle)
    expect(got.map((i) => i.id)).toEqual(['2027-01', '2027-02', '2027-03', '2027-04', '2027-05', '2027-06', '2027-07', '2027-08'])
    expect(got.map((i) => i.total)).toEqual([1500, 600, 0, 0, 0, 0, 0, 900])
    expect(got[0]!.items.map((i) => i.own)).toEqual([900, 600])
    expect(invoicesOf([], cycle)).toHaveLength(6)
  })
  it('starts at the next one, because the card already shows the open one', () => {
    const now = { ...cycle, current: true, by_card: true }
    const first = (plans: Plan[], seen: Cycle) => firstOf(invoicesOf(plans, seen), seen)!.id
    expect(first([plan(['2027-01', '2027-02'], -900)], now)).toBe('2027-02')
    expect(first([plan(['2027-01'], -900)], now)).toBe('2027-01') // nothing else to see
    expect(first([plan(['2027-01', '2027-02'], -900)], { ...now, by_card: false })).toBe('2027-01') // only months
    expect(first([plan(['2027-01', '2027-02'], -900)], { ...now, current: false })).toBe('2027-01') // chosen in the picker
  })
})

describe('cycle', () => {
  const cycle = { current: true, from: '2026-11-24', to: '2026-12-24', left_cents: 50_000, plan: { income_cents: 1, save_cents: 0 } } as Cycle
  const purchase = { cents: 10_000, shared: 0, count: 1, current: 1, date: '2026-12-22' }
  it('tells what is left after a purchase', () => {
    expect(leftAfter(cycle, purchase)).toBe(40_000)
    expect(leftAfter(cycle, { ...purchase, count: 3 })).toBe(50_000 - 3_334)
    expect(leftAfter(cycle, { ...purchase, count: 3, current: 2 })).toBe(50_000 - 3_333)
    expect(leftAfter(cycle, { ...purchase, shared: 5_000, count: 3 })).toBe(50_000 - 1_667)
    expect(leftAfter(cycle, { ...purchase, shared: 10_000 })).toBe(50_000)
    const bill = { amount_cents: 12_000, paid_cents: null } as Fixed
    expect(leftAfter(cycle, { ...purchase, fixed: bill })).toBe(52_000) // cheaper than planned
    expect(leftAfter(cycle, { ...purchase, fixed: { ...bill, paid_cents: 1 } })).toBe(40_000)
  })
  it('does not answer for another cycle, or without an income', () => {
    expect(leftAfter(cycle, { ...purchase, date: '2026-12-25' })).toBeNull()
    expect(leftAfter({ ...cycle, plan: null }, purchase)).toBeNull()
    expect(leftAfter(cycle, { ...purchase, cents: 0 })).toBeNull()
  })
  it('names the invoice by its due month', () => {
    expect(inCycle('2027-01', true, '2026-12-22')).toBe('na fatura de janeiro de 2027')
    expect(inCycle('2027-01', false, '2026-12-22')).toBe('em dezembro')
  })
})

describe('shares', () => {
  const people = (...ids: string[]) => ids.map((id) => ({ id }))
  it('divides in equal parts, and the leftover is of the user', () => {
    expect(sharesOf({ mode: 'split', people: people('a', 'b') }, 1000)).toEqual([{ person_id: 'a', amount_cents: 333 }, { person_id: 'b', amount_cents: 333 }])
    expect(sharesOf({ mode: 'other', people: people('a') }, 1000)).toEqual([{ person_id: 'a', amount_cents: 1000 }])
    expect(sharesOf({ mode: 'split', people: [{ id: 'a', cents: 700 }, { id: 'b' }] }, 900).map((s) => s.amount_cents)).toEqual([700, 300])
    expect(sharesOf(mine, 1000)).toEqual([])
  })
  it('opens again what was recorded', () => {
    for (const split of [mine, { mode: 'other', people: people('a') }, { mode: 'split', people: people('a', 'b') }, { mode: 'split', people: [{ id: 'a', cents: 1 }] }] as Split[]) {
      expect(sharesOf(splitOf(sharesOf(split, 1000), 1000), 1000)).toEqual(sharesOf(split, 1000))
    }
  })
  it('says what is wrong', () => {
    expect(splitProblem(mine, 1000)).toBe('')
    expect(splitProblem({ mode: 'split', people: [] }, 1000)).toContain('Escolha')
    expect(splitProblem({ mode: 'split', people: [{ id: 'a', cents: 1001 }] }, 1000)).toContain('passam')
    expect(splitProblem({ mode: 'split', people: [{ id: 'a', cents: 0 }] }, 1000)).toContain('valor')
    expect(splitProblem({ mode: 'split', people: [{ id: 'a', cents: 1000 }] }, 1000)).toBe('')
  })
  it('knows the part of the user', () => {
    const shares = [{ person_id: 'a', amount_cents: 300 }]
    expect(ownCents({ amount_cents: -1000, shares })).toBe(-700)
    expect(ownCents({ amount_cents: 1000, shares })).toBe(700)
  })
})

describe('checking a tab of someone else', () => {
  it('adds up what was bought, given back and paid', () => {
    const item = (amount_cents: number | null, payment = false) => ({ date: '2026-12-22', description: 'x', installment: null, amount_cents, payment, new: false })
    expect(check([item(6000), item(1500), item(-500), item(-2500, true)])).toEqual({ bought: 7500, refunded: 500, paid: 2500 })
    expect(check([])).toEqual({ bought: 0, refunded: 0, paid: 0 })
    expect(check([item(null), item(6000), item(-2500, true)])).toEqual({ bought: 6000, refunded: 0, paid: 2500 })
  })
  it('never says zero for what is hidden', () => {
    const tab = (owed_cents: number, hidden: boolean) => ({ owed_cents, hidden }) as Owed
    expect(owedMoney(tab(0, true))).toBe('R$\u00a0••••')
    expect(owedMoney(tab(-1000, true))).toBe('R$\u00a0••••') // paid a part, without knowing of how much
    expect(owedMoney(tab(3000, true))).toBe('R$\u00a030,00') // of the invoice that closed
    expect(owedMoney(tab(-1000, false))).toBe('−R$\u00a010,00')
    expect([tab(0, true), tab(3000, true)].map(onlyHidden)).toEqual([true, false])
    expect(owedTotal([tab(0, true), tab(-500, false)])).toBe('R$\u00a0••••')
    expect(owedTotal([tab(0, true), tab(3000, false)])).toBe('R$\u00a030,00')
    expect(owedTotal([tab(-500, false)])).toBe('R$\u00a00,00')
  })
})
