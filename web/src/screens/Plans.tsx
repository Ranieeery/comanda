import { useState } from 'react'

import { ApiError, type Cycle, type Plan } from '../api/client'
import { useCycle, useDeletePlan, useEndPlan, usePlans } from '../api/queries'
import { Dialog, Problem } from '../components/Dialog'
import { Failed } from '../components/Failed'
import { PlanColumns } from '../components/PlanColumns'
import type { ToastMessage } from '../components/Toast'
import { cycleMonth, inCycle, installmentIn } from '../lib/cycle'
import { monthName } from '../lib/dates'
import { money } from '../lib/money'

type Notify = (message: ToastMessage) => void

export function Plans({ now, go, notify }: { now: string; go: (cycle: string) => void; notify: Notify }) {
  const query = useCycle(now)
  const cycle = query.data
  const plans = usePlans(cycle)
  const failed = [query, plans].filter((q) => q.isError && !q.data)
  const [editing, setEditing] = useState<Plan | null>(null)
  return (
    <>
      <header className="top">
        <h1>Parcelas</h1>
      </header>
      <div className="page">
        {failed.length > 0 && <Failed retry={() => failed.forEach((q) => void q.refetch())} />}
        {!failed.length && !plans.data && <p className="empty soft" role="status">Carregando</p>}
        {plans.data?.length === 0 && (
          <div className="empty">
            <p>Nenhuma compra parcelada em aberto. Importe a fatura do cartão ou lance uma compra em mais de uma vez.</p>
            <a className="btn quiet" href="#importar">Importar fatura</a>
          </div>
        )}
        {cycle && plans.data && plans.data.length > 0 && (
          <>
            <p className="lead">{cycle.by_card ? 'Sua parte das compras parceladas em cada fatura, pelo mês em que ela vence, em reais. Toque em uma para ver as compras.' : 'Sua parte das compras parceladas em cada mês, em reais. Toque em um para ver as compras.'}</p>
            <PlanColumns plans={plans.data} cycle={cycle} now={now} go={go} />
            <section className="block">
              <div className="head">
                <h2>Quando cada compra acaba</h2>
              </div>
              <ul className="rows">
                {plans.data.map((p) => {
                  const last = p.installments.at(-1)!
                  return (
                    <li key={p.id}>
                      <button className="row" onClick={() => setEditing(p)}>
                        <span>
                          <b>{p.description}</b>
                          <small>
                            Parcela {installmentIn(p, cycle.id).number} de {p.count}, acaba {inCycle(last.cycle, cycle.by_card, now)}
                          </small>
                          {last.shared_cents > 0 && <small>{money(last.shared_cents)} de outras pessoas</small>}
                        </span>
                        <span>
                          {money(-last.amount_cents)}
                          <small>por {cycle.by_card ? 'fatura' : 'mês'}</small>
                        </span>
                      </button>
                    </li>
                  )
                })}
              </ul>
            </section>
          </>
        )}
      </div>
      {cycle && editing && <PlanDialog plan={editing} cycle={cycle} now={now} close={() => setEditing(null)} notify={notify} />}
    </>
  )
}

function PlanDialog({ plan, cycle, now, close, notify }: { plan: Plan; cycle: Cycle; now: string; close: () => void; notify: Notify }) {
  const end = useEndPlan()
  const remove = useDeletePlan()
  const [confirming, setConfirming] = useState(false)
  const coming = plan.installments.filter((i) => i.expected && i.date > now)
  const busy = end.isPending || remove.isPending

  async function run(change: () => Promise<unknown>, done: string) {
    try {
      await change()
    } catch (error) {
      if (!(error instanceof ApiError && error.status === 404)) return // shown below
    }
    notify({ text: done })
    close()
  }

  return (
    <Dialog title={plan.description} busy={busy} close={close} submit={close}>
      <ul className="rows compact">
        {plan.installments.map((i) => (
          <li key={i.number} className="line">
            <span>
              {i.number} de {plan.count}, {cycle.by_card && 'fatura de '}{monthName(cycleMonth(i.cycle, cycle.by_card), now)}
              {i.expected && <span className="soft"> (prevista)</span>}
            </span>
            <span>{money(-i.amount_cents)}</span>
          </li>
        ))}
      </ul>
      {(end.error || remove.error) && <Problem text="Não consegui salvar. Tente de novo." />}
      {coming.length > 0 && (
        <>
          <p className="soft">Pagou adiantado ou a compra foi estornada? Encerre as parcelas que ainda viriam.</p>
          <button type="button" className="btn" disabled={busy} onClick={() => void run(() => end.mutateAsync({ id: plan.id, after: now }), 'Parcelas futuras encerradas')}>
            Encerrar {coming.length === 1 ? 'a parcela futura' : `as ${coming.length} parcelas futuras`}
          </button>
        </>
      )}
      {confirming && <p className="soft">Isso apaga também as parcelas que já passaram.</p>}
      <button
        type="button"
        className="btn quiet"
        disabled={busy}
        onClick={() => (confirming ? void run(() => remove.mutateAsync(plan.id), 'Compra excluída') : setConfirming(true))}
      >
        {confirming ? 'Excluir mesmo assim' : 'Excluir a compra inteira'}
      </button>
    </Dialog>
  )
}
