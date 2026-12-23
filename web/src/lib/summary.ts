import type { Category, Transaction } from '../api/client'
import { ownCents } from './shares'

export type Slice = { name: string; cents: number }

const maxSlices = 6

/** What the user spent in each category, minus the refunds. Only expenses and refunds count. */
export function byCategory(transactions: Transaction[], categories: Category[]) {
  const names = new Map(categories.map((c) => [c.id, c.name]))
  const totals = new Map<string, number>()
  for (const t of transactions) {
    if (t.kind !== 'expense' && t.kind !== 'refund') continue
    const name = names.get(t.category_id ?? '') ?? 'Sem categoria'
    totals.set(name, (totals.get(name) ?? 0) - ownCents(t))
  }
  let slices: Slice[] = [...totals].map(([name, cents]) => ({ name, cents })).filter((s) => s.cents > 0).sort((a, b) => b.cents - a.cents)
  if (slices.length > maxSlices) {
    const rest = slices.slice(maxSlices - 1).reduce((sum, s) => sum + s.cents, 0)
    slices = [...slices.slice(0, maxSlices - 1), { name: 'Outras', cents: rest }]
  }
  return slices
}
