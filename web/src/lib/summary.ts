import type { Category, Cycle, Transaction } from '../api/client'
import { shiftDay } from './dates'
import { ownCents } from './shares'

export type Slice = { id: string; name: string; icon: Category['icon']; cents: number }

export const noCategory = 'nenhuma'
export const isSpending = (t: Transaction) => t.kind === 'expense' || t.kind === 'refund'

/** What the user spent in each category, minus the refunds, the biggest first. */
export function byCategory(transactions: Transaction[], categories: Category[]) {
  const known = new Map(categories.map((c) => [c.id, c]))
  const totals = new Map<string, Slice>()
  for (const t of transactions) {
    if (!isSpending(t)) continue
    const { id, name, icon } = known.get(t.category_id ?? '') ?? { id: noCategory, name: 'Sem categoria', icon: 'tag' as const }
    const slice = totals.get(id) ?? { id, name, icon, cents: 0 }
    totals.set(id, { ...slice, cents: slice.cents - ownCents(t) })
  }
  return [...totals.values()].filter((s) => s.cents > 0).sort((a, b) => b.cents - a.cents)
}

/** What each category had in the cycle before, at the same distance from its end: comparing half
 * a cycle with a whole one would always say that it is going well. Instalments count whole in
 * both. null when there is nothing fair to compare with. */
export function categoriesBefore(before: Transaction[], cycle: Cycle, now: string, categories: Category[]) {
  if (now < cycle.from) return null
  const end = shiftDay(cycle.from, -1)
  // Who started to use the app in the middle of that cycle has only a part of it.
  const early = shiftDay(end, -21)
  if (!before.some((t) => isSpending(t) && !t.installment && t.date <= early)) return null
  const until = cycle.current ? shiftDay(cycle.from, -cycle.days_left) : end
  return new Map(byCategory(before.filter((t) => t.installment || t.date <= until), categories).map((s) => [s.id, s.cents]))
}

/** "23% a menos", and whether it is better, worse or the same. */
export function changeOf(cents: number, before = 0): { text: string; tone: 'good' | 'bad' | 'same' } {
  if (before <= 0) return { text: 'novo', tone: 'same' }
  const percent = Math.round((cents / before - 1) * 100)
  if (percent === 0) return { text: 'igual', tone: 'same' }
  if (percent < 0) return { text: `${-percent}% a menos`, tone: 'good' }
  return { text: percent >= 1000 ? `${Math.round(cents / before)} vezes` : `${percent}% a mais`, tone: 'bad' }
}

/** What was spent through some accounts, minus the refunds, and how much of it is of other people. */
export function spentIn(transactions: Transaction[], accounts: { id: string }[]) {
  const spent = transactions.filter((t) => isSpending(t) && accounts.some((a) => a.id === t.account_id))
  const cents = -spent.reduce((sum, t) => sum + t.amount_cents, 0)
  return { cents, shared: cents + spent.reduce((sum, t) => sum + ownCents(t), 0) }
}

const plain = (text: string) => text.normalize('NFD').replace(/\p{M}/gu, '').toLowerCase()

/** The transactions with every word that was typed, in any order, without looking at the accents. */
export function matching<T extends { description: string }>(transactions: T[], typed: string, details: (t: T) => (string | undefined)[] = () => []) {
  const words = plain(typed).split(/\s+/).filter(Boolean)
  return transactions.filter((t) => {
    const text = plain([t.description, ...details(t)].filter(Boolean).join(' '))
    return words.every((word) => text.includes(word))
  })
}
