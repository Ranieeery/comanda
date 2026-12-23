import { useState } from 'react'

import type { Cycle, Plan } from '../api/client'
import { cycleMonth } from '../lib/cycle'
import { monthName, shiftMonth, shortMonth } from '../lib/dates'
import { money } from '../lib/money'
import { Dialog } from './Dialog'

type Props = { plans: Plan[]; cycle: Cycle; now: string; go: (cycle: string) => void }

/** How much of the instalments, only the part of the user, falls in each of the next six cycles. */
export function PlanColumns({ plans, cycle, now, go }: Props) {
  const [opened, setOpened] = useState<string | null>(null)
  const columns = Array.from({ length: 6 }, (_, n) => {
    const id = shiftMonth(cycle.id, n)
    const month = cycleMonth(id, cycle.by_card)
    const items = plans
      .flatMap((p) => p.installments.filter((i) => i.cycle === id).map((i) => ({ ...i, plan: p, own: -i.amount_cents - i.shared_cents })))
      .sort((a, b) => b.own - a.own)
    return { id, month, items, total: items.reduce((sum, i) => sum + i.own, 0), name: `Parcelas ${cycle.by_card ? 'da fatura ' : ''}de ${monthName(month, now)}` }
  })
  const top = Math.max(...columns.map((c) => c.total), 1)
  const column = columns.find((c) => c.id === opened)

  function seeAll(id: string) {
    go(id)
    location.hash = 'extrato'
  }

  return (
    <>
      <ul className="cols">
        {columns.map((c) => (
          <li key={c.id}>
            <button aria-haspopup="dialog" onClick={() => setOpened(c.id)}>
              <span className="sr">{`${c.name}: ${money(c.total)}`}</span>
              <span aria-hidden="true">{Math.round(c.total / 100).toLocaleString('pt-BR')}</span>
              <i style={{ height: `${Math.max((c.total / top) * 92, 2)}px` }} />
              <span aria-hidden="true">{shortMonth(c.month)}</span>
            </button>
          </li>
        ))}
      </ul>
      {column && (
        <Dialog title={column.name} busy={false} close={() => setOpened(null)} submit={() => seeAll(column.id)}>
          {column.items.length === 0 && <p className="soft">Nenhuma parcela {cycle.by_card ? 'nesta fatura' : 'neste mês'}.</p>}
          {column.items.length > 0 && (
            <ul className="rows compact">
              {column.items.map((i) => (
                <li key={i.transaction_id} className="line">
                  <span>
                    {i.plan.description}
                    <small>{i.number === i.plan.count ? `Última parcela, ${i.number} de ${i.plan.count}` : `Parcela ${i.number} de ${i.plan.count}`}</small>
                    {i.shared_cents > 0 && <small>mais {money(i.shared_cents)} de outras pessoas</small>}
                  </span>
                  <span>{money(i.own)}</span>
                </li>
              ))}
              <li className="line">
                <b>Total</b>
                <b>{money(column.total)}</b>
              </li>
            </ul>
          )}
          <button className="btn">Ver todos os gastos {cycle.by_card ? 'do ciclo' : 'do mês'}</button>
        </Dialog>
      )}
    </>
  )
}
