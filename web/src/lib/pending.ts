import type { Cycle } from '../api/client'
import type { Delivery } from '../offline/outbox'
import { sharedCents } from './shares'

type Purchase = { cents: number; shared: number; count: number; current: number }

/** The instalment that falls now, and the part of the user in it. */
export function partNow({ cents, shared, count, current }: Purchase) {
  // The leftover cents go to the first instalment.
  const each = Math.floor(cents / count)
  const whole = current === 1 ? cents - each * (count - 1) : each
  return { whole, own: whole - Math.floor((whole * shared) / cents), each }
}

/** The cycle as it will be when the service gets what is waiting in this device. */
export const withPending = (cycle: Cycle, pending: Delivery[]) => pending.reduce(add, cycle)

function add(cycle: Cycle, entry: Delivery): Cycle {
  const { date, account_id, shares = [] } = entry.body
  const plan = entry.kind === 'plan'
  if (date < cycle.from || (!plan && entry.body.kind !== 'expense' && entry.body.kind !== 'refund')) return cycle
  const amount = plan ? entry.body.total_cents : entry.body.amount_cents
  const [count, current] = plan ? [entry.body.count, entry.body.current ?? 1] : [1, 1]
  const sign = amount < 0 ? 1 : -1 // a refund gives back
  const { whole, own, each } = partNow({ cents: Math.abs(amount), shared: sharedCents(shares), count, current })

  const cards = cycle.cards.map((card) =>
    card.account_id !== account_id
      ? card
      : {
          ...card,
          invoice_cents: card.invoice_cents + (date < card.closes ? sign * whole : 0),
          future_cents: card.future_cents + sign * (each * (count - current) + (date < card.closes ? 0 : whole)),
          free_cents: card.free_cents === null ? null : card.free_cents - sign * (whole + each * (count - current)),
        })
  if (date > cycle.to || entry.body.goal_id) return { ...cycle, cards }

  const totals = { ...cycle.totals }
  const paid = plan ? undefined : cycle.fixed.find((f) => f.id === entry.body.fixed_id)
  let change = sign * own
  if (plan) totals.installments_cents += change
  else if (!paid) totals.occasional_cents += change
  else {
    if (paid.paid_cents === null) change -= paid.amount_cents // the real amount takes the place of the planned one
    totals.fixed_cents += change
  }
  const fixed = cycle.fixed.map((f) => (f === paid ? { ...f, date, paid_cents: (f.paid_cents ?? 0) + sign * own } : f))
  return { ...cycle, cards, totals, fixed, left_cents: cycle.plan ? cycle.left_cents - change : cycle.left_cents }
}
