import { describe, expect, it } from 'vitest'

import type { Cycle, Fixed, Transaction } from '../api/client'
import { inCycle, leftAfter } from './cycle'
import { dayName, dayTitle, monthName, periodName, shiftDay, shiftMonth, shortMonth, today } from './dates'
import { amount, money, typedCents } from './money'
import { mine, ownCents, sharesOf, type Split, splitOf, splitProblem } from './shares'
import { byCategory, spentIn } from './summary'

describe('money', () => {
  it('formats cents', () => {
    expect(money(123456)).toBe('R$\u00a01.234,56')
    expect(money(-5)).toBe('−R$\u00a00,05')
    expect(amount(-100_000_000_000)).toBe('1.000.000.000,00')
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
    kind: kind ?? (cents < 0 ? 'expense' : 'income'), fixed_id: null, person_id: null, shares: [], installment: null, expected: false,
  })
  it('adds up each category, without what came in', () => {
    const got = byCategory([spend(-100, 'a'), spend(500_000), spend(-300), spend(-50, 'a'), spend(-10, 'deleted')], [{ id: 'a', name: 'Mercado' }])
    expect(got).toEqual([{ name: 'Sem categoria', cents: 310 }, { name: 'Mercado', cents: 150 }])
  })
  it('subtracts refunds and leaves transfers out', () => {
    const got = byCategory([spend(-1000, 'a'), spend(300, 'a', 'refund'), spend(-5000, null, 'transfer'), spend(5000, null, 'transfer'), spend(200, 'b', 'refund')],
      [{ id: 'a', name: 'Mercado' }, { id: 'b', name: 'Lazer' }])
    expect(got).toEqual([{ name: 'Mercado', cents: 700 }])
  })
  it('separates the card from the account, with the part of other people', () => {
    const on = (account_id: string, t: Transaction, shared = 0) => ({ ...t, account_id, shares: shared ? [{ person_id: 'p', amount_cents: shared }] : [] })
    const all = [on('card', spend(-1000), 400), on('card', spend(300, null, 'refund'), 100), on('bank', spend(-50)), on('bank', spend(-900, null, 'transfer')), on('bank', spend(5000))]
    expect(spentIn(all, [{ id: 'card' }])).toEqual({ cents: 700, shared: 300 })
    expect(spentIn(all, [{ id: 'bank' }])).toEqual({ cents: 50, shared: 0 })
  })
  it('groups the smallest ones', () => {
    const ids = ['a', 'b', 'c', 'd', 'e', 'f', 'g']
    const slices = byCategory(ids.map((id, i) => spend(-(i + 1), id)), ids.map((id) => ({ id, name: id })))
    expect(slices).toHaveLength(6)
    expect(slices.at(-1)).toEqual({ name: 'Outras', cents: 3 })
    expect(slices.reduce((sum, s) => sum + s.cents, 0)).toBe(28)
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
