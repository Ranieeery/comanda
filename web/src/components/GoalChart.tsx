import type { Goal, Goals } from '../api/client'
import { cycleMonth } from '../lib/cycle'
import { monthName, shiftMonth } from '../lib/dates'
import { cyclesUntil, lacking, reached } from '../lib/goals'
import { roughly } from '../lib/money'

/** What was put in a goal, and the way to its month. The texts of the screen say the same. */
export function GoalChart({ goal, goals, now }: { goal: Goal; goals: Goals; now: string }) {
  const steps = [goal.start_cents]
  // One step for each cycle since the first, also those without anything.
  for (let cycle = goal.cycles[0]?.cycle ?? goals.cycle; cycle <= goals.cycle; cycle = shiftMonth(cycle, 1)) {
    steps.push(steps.at(-1)! + (goal.cycles.find((c) => c.cycle === cycle)?.amount_cents ?? 0))
  }
  const last = steps.length - 1
  const due = goal.due && lacking(goal) > 0 && cyclesUntil(goal.due, goals) > 0 ? goal.due : null
  const end = last + (due ? Math.max(cyclesUntil(due, goals) - 1, 1) : 0)
  const top = Math.max(goal.target_cents, ...steps) * 1.04
  const x = (i: number) => (i / Math.max(end, 1)) * 100
  const y = (cents: number) => 100 - (Math.max(cents, 0) / top) * 100
  const real = steps.map((cents, i) => (i ? `H${x(i)}V${y(cents)}` : `M0 ${y(cents)}`)).join('')
  return (
    <div aria-hidden="true">
      <div className="pace still">
        <span className="goal" style={{ top: `${y(goal.target_cents)}%` }}>Meta: {roughly(goal.target_cents)}</span>
        <svg viewBox="0 0 100 100" preserveAspectRatio="none">
          <path className="line" d={`M0 ${y(goal.target_cents)}H100`} />
          <path className="area" d={`${real}V100H0Z`} />
          {due && <path className="even" d={`M${x(last)} ${y(reached(goal))}L100 ${y(goal.target_cents)}`} />}
          <path className="real" d={real} />
        </svg>
        <i style={{ '--at': x(last) / 100, top: `${y(steps[last]!)}%` } as object} />
      </div>
      <p className="ends">
        <span className="period">{goal.cycles[0] ? monthName(cycleMonth(goal.cycles[0].cycle, goals.by_card), now) : ''}</span>
        {due ? <span>prazo, {monthName(due, now)}</span> : <span>hoje</span>}
      </p>
    </div>
  )
}
