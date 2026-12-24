import { useState } from 'react'

import type { Cycle } from '../api/client'
import { dayName } from '../lib/dates'
import { money, shown, sign, unknown } from '../lib/money'
import { Icon } from './icons'

type Props = { cycle: Cycle; now: string; hides: boolean }

/** The answer to "how much can I still spend", and what explains it. It is always right, also when
 * it counts a tab whose amounts the person chose not to see yet: then it says so. */
export function Slip({ cycle, now, hides }: Props) {
  const { plan, totals, left_cents: left } = cycle
  const [open, setOpen] = useState(false)
  const spent = totals.fixed_cents + totals.installments_cents + totals.occasional_cents + totals.tabs_cents
  const items: [string, number][] = [
    ['Gastos fixos', totals.fixed_cents],
    ['Parcelas', totals.installments_cents],
    ['Ocasionais', totals.occasional_cents],
  ]
  const hidden = hides && totals.tabs_cents !== 0
  if (totals.tabs_cents && !hidden) items.push(['Comandas a pagar', totals.tabs_cents])
  if (plan) items.unshift(['Guardar', plan.save_cents])
  const [title, note] = explained(cycle, now)
  return (
    <section className="slip">
      <h2>{title}</h2>
      <p className={plan && left < 0 ? 'big over' : 'big'}>
        <small>{sign(plan ? left : spent)}R$</small>
        {shown(plan ? left : spent)}
      </p>
      <p>{note}</p>
      {hidden && <p>Já conta uma comanda com valor oculto</p>}
      <button className="toggle" aria-expanded={open} onClick={() => setOpen(!open)}>
        {open ? 'Fechar a conta' : 'Ver a conta'}
        <Icon name={open ? 'up' : 'down'} size={18} />
      </button>
      {open && (
        <ul className="sum">
          {plan && <li><span>Renda</span><b>{money(plan.income_cents)}</b></li>}
          {items.map(([name, cents]) => (
            <li key={name}><span>{name}</span><b>{money(plan ? -cents : cents)}</b></li>
          ))}
          {hidden && <li><span>Comandas a pagar</span><b>{unknown}</b></li>}
        </ul>
      )}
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
