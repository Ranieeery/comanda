import type { Plan } from '../api/client'
import { monthName, monthOf, shiftMonth, shortMonth } from '../lib/dates'
import { money } from '../lib/money'

/** How much of the instalments falls in each of the next six months. */
export function PlanColumns({ plans, month }: { plans: Plan[]; month: string }) {
  const months = Array.from({ length: 6 }, (_, i) => shiftMonth(month, i))
  const all = plans.flatMap((p) => p.installments)
  const totals = months.map((m) => all.reduce((sum, i) => (monthOf(i.date) === m ? sum - i.amount_cents : sum), 0))
  const top = Math.max(...totals, 1)
  return (
    <ul className="cols">
      {months.map((m, i) => (
        <li key={m} title={`${monthName(m, month)}: ${money(totals[i]!)}`}>
          <span>{Math.round(totals[i]! / 100).toLocaleString('pt-BR')}</span>
          <i style={{ height: `${Math.max((totals[i]! / top) * 92, 2)}px` }} />
          <span>{shortMonth(m)}</span>
        </li>
      ))}
    </ul>
  )
}
