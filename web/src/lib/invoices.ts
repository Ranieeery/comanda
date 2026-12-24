import type { Cycle, Plan } from '../api/client'
import { shiftMonth } from './dates'

type Item = Plan['installments'][number] & { plan: Plan; own: number }
/** The instalments that fall in a cycle, the biggest first. Amounts are only the part of the user. */
export type Invoice = { id: string; items: Item[]; total: number }

/** From this cycle until the last instalment. */
export function invoicesOf(plans: Plan[], cycle: Cycle, least = 6): Invoice[] {
  const items = plans.flatMap((plan) => plan.installments.map((i) => ({ ...i, plan, own: -i.amount_cents - i.shared_cents })))
  const last = items.reduce((max, i) => (i.cycle > max ? i.cycle : max), cycle.id)
  const all: Invoice[] = []
  for (let id = cycle.id; id <= last || all.length < least; id = shiftMonth(id, 1)) {
    const here = items.filter((i) => i.cycle === id).sort((a, b) => b.own - a.own)
    all.push({ id, items: here, total: here.reduce((sum, i) => sum + i.own, 0) })
  }
  return all
}

/** The open invoice, whose total is in the card and has more than instalments. */
export const isOpen = (invoice: Invoice, cycle: Cycle) => cycle.current && cycle.by_card && invoice.id === cycle.id

/** Which one to show first: the next one, as the bank does, if there is something in it. */
export const firstOf = (invoices: Invoice[], cycle: Cycle) =>
  invoices.find((i) => !isOpen(i, cycle) && (i.items.length > 0 || !cycle.current)) ?? invoices[0]
