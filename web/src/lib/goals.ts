import type { Goal, Goals } from '../api/client'
import { cycleMonth } from './cycle'

/** What was already put aside for a goal. What it paid is part of the way, although it is no longer there. */
export const reached = (goal: Goal) => goal.saved_cents + goal.used_cents
export const lacking = (goal: Goal) => Math.max(goal.target_cents - reached(goal), 0)
export const percent = (goal: Goal) => Math.max(0, Math.min(100, Math.floor((reached(goal) / goal.target_cents) * 100)))

/** Everything that was saved, with a goal or without. */
export const savedIn = (goals: Goals) => goals.free_cents + goals.goals.reduce((sum, g) => sum + g.saved_cents, 0)

const months = (month: string) => Number(month.slice(0, 4)) * 12 + Number(month.slice(5))

/** How many cycles there are to save until a month, counting the current one. 0 when it passed. */
export const cyclesUntil = (due: string, { cycle, by_card }: Goals) => Math.max(months(due) - months(cycleMonth(cycle, by_card)) + 1, 0)

/** What to put in each cycle to have it on time, in whole reais. It may be a little more than needed. */
export const perCycle = (cents: number, cycles: number) => Math.ceil(cents / Math.max(cycles, 1) / 100) * 100

/** How a goal goes against its month. null without one, or when there is nothing else to save. */
export function planOf(goal: Goal, goals: Goals) {
  const lack = lacking(goal)
  if (!goal.due || !lack) return null
  const cycles = cyclesUntil(goal.due, goals)
  const put = goal.cycles.find((c) => c.cycle === goals.cycle)?.amount_cents ?? 0
  const each = perCycle(lack + put, cycles)
  return { each, put, late: cycles === 0, next: Math.min(Math.max(each - put, 0), lack) }
}

/** The goals that can still receive something. One that paid more than it had can, even when complete. */
export const room = (goal: Goal) => Math.max(lacking(goal), -goal.saved_cents)

/** Whether there is something about the money without a goal that the person should decide. */
export const asks = (goals?: Goals) => !!goals?.goals.length && (goals.free_cents < 0 || goals.closed?.seen === false)
