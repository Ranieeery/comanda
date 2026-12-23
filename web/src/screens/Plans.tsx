import { useState } from 'react'

import { ApiError, type Plan } from '../api/client'
import { useDeletePlan, useEndPlan, usePlans } from '../api/queries'
import { Dialog, Problem } from '../components/Dialog'
import { Failed } from '../components/Failed'
import { PlanColumns } from '../components/PlanColumns'
import type { ToastMessage } from '../components/Toast'
import { monthName, monthOf } from '../lib/dates'
import { money } from '../lib/money'

type Notify = (message: ToastMessage) => void

export function Plans({ now, notify }: { now: string; notify: Notify }) {
  const month = monthOf(now)
  const plans = usePlans(month)
  const [editing, setEditing] = useState<Plan | null>(null)
  return (
    <>
      <header className="top">
        <h1>Parcelas</h1>
      </header>
      <div className="page">
        {plans.isError && !plans.data && <Failed retry={plans.refetch} />}
        {plans.isPending && <p className="empty soft" role="status">Carregando</p>}
        {plans.data?.length === 0 && (
          <div className="empty">
            <p>Nenhuma compra parcelada em aberto. Importe a fatura do cartão ou lance uma compra em mais de uma vez.</p>
            <a className="btn quiet" href="#importar">Importar fatura</a>
          </div>
        )}
        {plans.data && plans.data.length > 0 && (
          <>
            <p className="lead">Quanto das suas compras parceladas cai em cada mês, em reais.</p>
            <PlanColumns plans={plans.data} month={month} />
            <section className="block">
              <div className="head">
                <h2>Quando cada compra acaba</h2>
              </div>
              <ul className="rows">
                {plans.data.map((p) => {
                  const last = p.installments.at(-1)!
                  const next = p.installments.find((i) => i.date >= `${month}-01`) ?? last
                  return (
                    <li key={p.id}>
                      <button className="row" onClick={() => setEditing(p)}>
                        <span>
                          <b>{p.description}</b>
                          <small>
                            Parcela {next.number} de {p.count}, acaba em {monthName(monthOf(last.date), now)}
                          </small>
                        </span>
                        <span>
                          {money(-last.amount_cents)}
                          <small>por mês</small>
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
      {editing && <PlanDialog plan={editing} now={now} close={() => setEditing(null)} notify={notify} />}
    </>
  )
}

function PlanDialog({ plan, now, close, notify }: { plan: Plan; now: string; close: () => void; notify: Notify }) {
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
              {i.number} de {plan.count}, {monthName(monthOf(i.date), now)}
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
