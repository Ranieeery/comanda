import type { Cycle, Plan } from '../api/client'
import { cycleMonth } from '../lib/cycle'
import { monthName } from '../lib/dates'
import { money } from '../lib/money'

/** The instalments that an invoice should have had, and did not. */
export const missingIn = (plans: Plan[]) => plans.flatMap((plan) => plan.installments.filter((i) => i.missing).map((i) => ({ plan, ...i })))

/** The app does not know why they did not come, so the person decides. */
export function MissingList({ plans, cycle, now, open }: { plans: Plan[]; cycle: Cycle; now: string; open: (plan: Plan) => void }) {
  const missing = missingIn(plans)
  if (!missing.length) return null
  return (
    <section className="card">
      <div className="head"><h2>Não vieram na fatura</h2></div>
      <p className="soft">O app esperava estas parcelas, mas o arquivo do banco não as trouxe. Elas continuam contando até você decidir.</p>
      <ul className="rows">
        {missing.map((i) => (
          <li key={i.transaction_id}>
            <button className="row" onClick={() => open(i.plan)}>
              <span>
                <b>{i.plan.description}</b>
                <small>Parcela {i.number} de {i.plan.count}, em {monthName(cycleMonth(i.cycle, cycle.by_card), now)}</small>
              </span>
              <span>{money(-i.amount_cents - i.shared_cents)}</span>
            </button>
          </li>
        ))}
      </ul>
    </section>
  )
}
