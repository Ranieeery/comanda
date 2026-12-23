import type { Category, Transaction } from '../api/client'
import { ownCents } from './shares'

/** Without an ID, it is the sum of the smallest ones. */
export type Slice = { id?: string; name: string; cents: number }

const maxSlices = 6
export const noCategory = 'nenhuma'

/** What the user spent in each category, minus the refunds. Only expenses and refunds count. */
export function byCategory(transactions: Transaction[], categories: Category[]) {
  const names = new Map(categories.map((c) => [c.id, c.name]))
  const totals = new Map<string, Slice>()
  for (const t of transactions) {
    if (t.kind !== 'expense' && t.kind !== 'refund') continue
    const known = names.get(t.category_id ?? '')
    const id = known ? t.category_id! : noCategory
    const slice = totals.get(id) ?? { id, name: known ?? 'Sem categoria', cents: 0 }
    totals.set(id, { ...slice, cents: slice.cents - ownCents(t) })
  }
  let slices: Slice[] = [...totals.values()].filter((s) => s.cents > 0).sort((a, b) => b.cents - a.cents)
  if (slices.length > maxSlices) {
    const rest = slices.slice(maxSlices - 1).reduce((sum, s) => sum + s.cents, 0)
    slices = [...slices.slice(0, maxSlices - 1), { name: 'Outras', cents: rest }]
  }
  return slices
}

/** What was spent through some accounts, minus the refunds, and how much of it is of other people. */
export function spentIn(transactions: Transaction[], accounts: { id: string }[]) {
  const spent = transactions.filter((t) => (t.kind === 'expense' || t.kind === 'refund') && accounts.some((a) => a.id === t.account_id))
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
