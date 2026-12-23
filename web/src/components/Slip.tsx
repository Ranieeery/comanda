import type { Cycle } from '../api/client'
import { dayName } from '../lib/dates'
import { amount, money } from '../lib/money'

/** The answer to "how much can I still spend", and what explains it. */
export function Slip({ cycle, now }: { cycle: Cycle; now: string }) {
  const { plan, totals, left_cents: left } = cycle
  const spent = totals.fixed_cents + totals.installments_cents + totals.occasional_cents
  const over = !!plan && left < 0
  const items: [string, number][] = [
    ['Fixos', totals.fixed_cents],
    ['Parcelas', totals.installments_cents],
    ['Ocasionais', totals.occasional_cents],
  ]
  if (plan) items.unshift(['Guardar', plan.save_cents])
  const whole = Math.max(plan ? plan.income_cents : spent, 1)
  const [title, note] = explained(cycle, now)
  return (
    <section className="slip">
      <h2>{title}</h2>
      <p className={over ? 'big over' : 'big'}>
        <small>{(plan ? left : spent) < 0 && '−'}R$</small>
        {amount(plan ? left : spent)}
      </p>
      <p>{note}</p>
      <ul className="items">
        {plan && (
          <li>
            <span>Renda</span>
            <span />
            <b>{money(plan.income_cents)}</b>
          </li>
        )}
        {items.map(([name, cents]) => (
          <li key={name}>
            <span>{name}</span>
            <span className="bar">{cents > 0 && <i style={{ width: `${Math.min(100, (cents / whole) * 100)}%` }} />}</span>
            <b>{money(plan ? -cents : cents)}</b>
          </li>
        ))}
      </ul>
    </section>
  )
}

function explained({ plan, totals, left_cents: left, current, days_left, to, by_card }: Cycle, now: string) {
  if (!plan) {
    return [by_card ? 'Gastos do ciclo' : 'Gastos do mês', totals.received_cents ? `Entraram ${money(totals.received_cents)}` : 'Nenhuma entrada lançada']
  }
  const over = 'Passei do que podia gastar'
  if (current) {
    return left < 0
      ? [over, 'Isso sai do que você ia guardar neste ciclo.']
      : ['Posso gastar', `Dá ${money(Math.floor(left / Math.max(days_left, 1)))} por dia até ${dayName(to, now)}`]
  }
  if (to >= now) return [left < 0 ? 'Vou passar do que posso gastar' : 'Vou poder gastar', 'Contando só o que já está previsto.']
  const saved = plan.save_cents + left
  return [left < 0 ? over : 'Sobrou', saved < 0 ? `Faltaram ${money(-saved)} para fechar o ciclo.` : `Guardado de verdade: ${money(saved)}`]
}
