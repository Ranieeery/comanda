import type { Cycle, Plan } from '../api/client'
import { cycleMonth } from '../lib/cycle'
import { monthName, shiftMonth, shortMonth } from '../lib/dates'
import { money } from '../lib/money'

/** How much of the instalments, only the part of the user, falls in each of the next six cycles. */
export function PlanColumns({ plans, cycle, now }: { plans: Plan[]; cycle: Cycle; now: string }) {
  const cycles = Array.from({ length: 6 }, (_, i) => shiftMonth(cycle.id, i))
  const all = plans.flatMap((p) => p.installments)
  const totals = cycles.map((c) => all.reduce((sum, i) => (i.cycle === c ? sum - i.amount_cents - i.shared_cents : sum), 0))
  const top = Math.max(...totals, 1)
  return (
    <ul className="cols">
      {cycles.map((c, i) => (
        <li key={c} title={`${monthName(cycleMonth(c, cycle.by_card), now)}: ${money(totals[i]!)}`}>
          <span>{Math.round(totals[i]! / 100).toLocaleString('pt-BR')}</span>
          <i style={{ height: `${Math.max((totals[i]! / top) * 92, 2)}px` }} />
          <span>{shortMonth(cycleMonth(c, cycle.by_card))}</span>
        </li>
      ))}
    </ul>
  )
}
