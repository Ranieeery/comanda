import { describe, expect, it } from 'vitest'

import type { Transaction } from '../api/client'
import { dayTitle, monthBounds, monthName, shiftMonth, shortMonth, today } from './dates'
import { amount, money, typedCents } from './money'
import { summarize } from './summary'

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
    expect(monthBounds('2028-02')).toEqual({ from: '2028-02-01', to: '2028-02-29' })
    expect(monthBounds('2026-12')).toEqual({ from: '2026-12-01', to: '2026-12-31' })
  })
  it('names days and months', () => {
    expect(dayTitle('2026-12-22', '2026-12-22')).toBe('Hoje, 22 de dezembro')
    expect(dayTitle('2026-12-21', '2026-12-22')).toBe('Segunda, 21 de dezembro')
    expect(dayTitle('2026-12-19', '2026-12-22')).toBe('Sábado, 19 de dezembro')
    expect(monthName('2026-12', '2026-12-22')).toBe('dezembro')
    expect(monthName('2025-12', '2026-12-22')).toBe('dezembro de 2025')
    expect(shortMonth('2027-02')).toBe('fev')
  })
})

describe('summary', () => {
  const spend = (cents: number, category: string | null = null, kind?: Transaction['kind']): Transaction => ({
    id: '', account_id: '', category_id: category, date: '2026-12-01', amount_cents: cents, description: '',
    kind: kind ?? (cents < 0 ? 'expense' : 'income'), installment: null, expected: false,
  })
  it('separates what came in from what went out, by category', () => {
    const got = summarize([spend(-100, 'a'), spend(500_000), spend(-300), spend(-50, 'a'), spend(-10, 'deleted')], [{ id: 'a', name: 'Mercado' }])
    expect(got).toEqual({ spent: 460, received: 500_000, slices: [{ name: 'Sem categoria', cents: 310 }, { name: 'Mercado', cents: 150 }] })
  })
  it('subtracts refunds and leaves transfers out', () => {
    const got = summarize([spend(-1000, 'a'), spend(300, 'a', 'refund'), spend(-5000, null, 'transfer'), spend(5000, null, 'transfer'), spend(200, 'b', 'refund')],
      [{ id: 'a', name: 'Mercado' }, { id: 'b', name: 'Lazer' }])
    expect(got).toEqual({ spent: 500, received: 0, slices: [{ name: 'Mercado', cents: 700 }] })
  })
  it('groups the smallest ones, and the parts always add up to the total', () => {
    const ids = ['a', 'b', 'c', 'd', 'e', 'f', 'g']
    const { spent, slices } = summarize(ids.map((id, i) => spend(-(i + 1), id)), ids.map((id) => ({ id, name: id })))
    expect(slices).toHaveLength(6)
    expect(slices.at(-1)).toEqual({ name: 'Outras', cents: 3 })
    expect(slices.reduce((sum, s) => sum + s.cents, 0)).toBe(spent)
  })
})
