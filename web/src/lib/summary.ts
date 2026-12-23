import type { Category, Transaction } from '../api/client'

export type Slice = { name: string; cents: number }

const maxSlices = 6

/** How much went out in each category and how much came in. */
export function summarize(transactions: Transaction[], categories: Category[]) {
  const names = new Map(categories.map((c) => [c.id, c.name]))
  const totals = new Map<string, number>()
  let spent = 0
  let received = 0
  for (const t of transactions) {
    if (t.amount_cents > 0) {
      received += t.amount_cents
      continue
    }
    spent -= t.amount_cents
    const name = names.get(t.category_id ?? '') ?? 'Sem categoria'
    totals.set(name, (totals.get(name) ?? 0) - t.amount_cents)
  }
  let slices: Slice[] = [...totals].map(([name, cents]) => ({ name, cents })).sort((a, b) => b.cents - a.cents)
  if (slices.length > maxSlices) {
    const rest = slices.slice(maxSlices - 1).reduce((sum, s) => sum + s.cents, 0)
    slices = [...slices.slice(0, maxSlices - 1), { name: 'Outras', cents: rest }]
  }
  return { spent, received, slices }
}
