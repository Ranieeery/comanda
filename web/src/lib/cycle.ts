import type { Cycle, Fixed, Plan } from '../api/client'
import { monthName, shiftMonth } from './dates'

/** The month that names a cycle: the one in which its invoice falls due, or its own without a card. */
export const cycleMonth = (id: string, byCard: boolean) => (byCard ? id : shiftMonth(id, -1))

/** "na fatura de janeiro" or "em janeiro" */
export const inCycle = (id: string, byCard: boolean, now: string) => `${byCard ? 'na fatura de' : 'em'} ${monthName(cycleMonth(id, byCard), now)}`

/** The instalment of the cycle, or the next one after it. */
export const installmentIn = (plan: Plan, cycle: string) => plan.installments.find((i) => i.cycle >= cycle) ?? plan.installments.at(-1)!

type Purchase = { cents: number; shared: number; count: number; current: number; date: string; fixed?: Fixed }

/** How much can still be spent after a purchase that was not recorded yet. null when it does not
 * count in this cycle, or when the income is not known. */
export function leftAfter(cycle: Cycle, { cents, shared, count, current, date, fixed }: Purchase) {
  if (!cycle.current || !cycle.plan || !cents || date < cycle.from || date > cycle.to) return null
  // The leftover cents go to the first instalment.
  const each = Math.floor(cents / count)
  const whole = current === 1 ? cents - each * (count - 1) : each
  const now = whole - Math.floor((whole * shared) / cents) // only the part of the user
  // The real amount takes the place of the planned one.
  return cycle.left_cents - now + (fixed && fixed.paid_cents === null ? fixed.amount_cents : 0)
}
