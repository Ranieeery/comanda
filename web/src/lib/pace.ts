import type { Cycle, Transaction } from '../api/client'
import { ownCents } from './shares'
import { isSpending } from './summary'

const utc = (day: string) => Date.parse(`${day}T00:00:00Z`)
export const daysBetween = (from: string, to: string) => Math.round((utc(to) - utc(from)) / 86_400_000)

/** How the occasional spending goes along the cycle. */
export type Pace = {
  room: number // for occasional spending in the whole cycle
  days: number // of the cycle
  spent: number[] // until each day, up to today
  expected: (day: number) => number // spending the same every day
}

/** null when there is no plan to compare with, nothing left for occasional spending after what is
 * already committed, or the cycle has not started. */
export function paceOf(cycle: Cycle, transactions: Transaction[], now: string): Pace | null {
  const room = cycle.left_cents + cycle.totals.occasional_cents
  if (!cycle.plan || room <= 0 || now < cycle.from) return null
  const days = daysBetween(cycle.from, cycle.to) + 1
  const last = Math.min(daysBetween(cycle.from, now), days - 1)
  const daily = Array<number>(last + 1).fill(0)
  let later = 0
  for (const t of transactions) {
    // The same rule of the service: neither an instalment, nor a fixed expense that still exists, nor
    // what a goal pays.
    if (!isSpending(t) || t.installment || t.goal_id || cycle.fixed.some((f) => f.id === t.fixed_id)) continue
    const day = Math.max(daysBetween(cycle.from, t.date), 0) // the bank may bring some from before
    if (day > last && cycle.current) later -= ownCents(t)
    else daily[Math.min(day, last)]! -= ownCents(t)
  }
  let sum = 0
  const spent = daily.map((cents) => (sum += cents))
  // The total of the service is the one that counts, also with what still waits in this device.
  spent[last] = cycle.totals.occasional_cents - later
  return { room, days, spent, expected: (day) => (room * (day + 1)) / days }
}
