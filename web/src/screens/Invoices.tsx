import { useState } from 'react'

import { ApiError, type Cycle, type Plan } from '../api/client'
import { useAccounts, useCycle, useDeletePlan, useEndPlan, usePlans, useTransactions } from '../api/queries'
import { CardLimit } from '../components/CardLimit'
import { Dialog, Problem } from '../components/Dialog'
import { Eye } from '../components/Eye'
import { Failed } from '../components/Failed'
import { InstallmentRows, InvoiceMonths } from '../components/InvoiceMonths'
import { MissingList } from '../components/MissingList'
import type { ToastMessage } from '../components/Toast'
import { cycleMonth } from '../lib/cycle'
import { monthName, shiftDay } from '../lib/dates'
import { firstOf, invoicesOf } from '../lib/invoices'
import { money } from '../lib/money'

type Notify = (message: ToastMessage) => void

type Props = { now: string; month: string; go: (cycle: string) => void; notify: Notify }

/** The cards, and the instalments that are already in each invoice. */
export function Invoices({ now, month, go, notify }: Props) {
  const query = useCycle(now)
  const cycle = query.data
  const plans = usePlans(cycle)
  const transactions = useTransactions(cycle?.id)
  const cards = useAccounts().data?.filter((a) => a.kind === 'credit_card') ?? []
  const failed = [query, plans].filter((q) => q.isError && !q.data)
  const [chosen, setChosen] = useState(month)
  const [editing, setEditing] = useState<Plan | null>(null)
  const invoices = cycle && plans.data?.length ? invoicesOf(plans.data, cycle) : []
  const invoice = invoices.find((i) => i.id === chosen) ?? (cycle && firstOf(invoices, cycle))
  return (
    <>
      <header className="top">
        <h1>Faturas</h1>
        <Eye />
      </header>
      <div className="page">
        {failed.length > 0 && <Failed retry={() => failed.forEach((q) => void q.refetch())} />}
        {!failed.length && !plans.data && <p className="empty soft" role="status">Carregando</p>}
        {cycle && transactions.data && cards.map((account) => (
          <CardLimit key={account.id} cycle={cycle} account={account} transactions={transactions.data} several={cards.length > 1} now={now} notify={notify} />
        ))}
        {cycle && plans.data && <MissingList plans={plans.data} cycle={cycle} now={now} open={setEditing} />}
        {plans.data?.length === 0 && (
          <div className="empty">
            <p>Nenhuma compra parcelada em aberto. Importe a fatura do cartão ou lance uma compra em mais de uma vez.</p>
            <a className="btn quiet" href="#importar">Importar fatura</a>
          </div>
        )}
        {cycle && invoice && (
          <section className="card" aria-label="Parcelas">
            <InvoiceMonths invoices={invoices} chosen={invoice} choose={setChosen} cycle={cycle} now={now} />
            <InstallmentRows items={invoice.items} cycle={cycle} now={now} open={(item) => setEditing(item.plan)} />
            <a className="btn quiet" href="#extrato" onClick={() => go(invoice.id)}>Ver todos os gastos {cycle.by_card ? 'do ciclo' : 'do mês'}</a>
          </section>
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
  const missing = plan.installments.find((i) => i.missing)
  const after = missing ? shiftDay(missing.date, -1) : now
  const coming = plan.installments.filter((i) => i.expected && i.date > after)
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
              {i.expected && <span className="soft"> ({i.missing ? 'não veio' : 'prevista'})</span>}
            </span>
            <span>{money(-i.amount_cents)}</span>
          </li>
        ))}
      </ul>
      {(end.error || remove.error) && <Problem text="Não consegui salvar. Tente de novo." />}
      {coming.length > 0 && (
        <>
          <p className="soft">
            {missing
              ? `O banco não cobrou a parcela ${missing.number}. Se a compra foi cancelada ou paga adiantado, encerre. Se a cobrança só atrasou, deixe como está.`
              : 'Pagou adiantado ou a compra foi estornada? Encerre as parcelas que ainda viriam.'}
          </p>
          <button type="button" className="btn" disabled={busy} onClick={() => void run(() => end.mutateAsync({ id: plan.id, after }), 'Parcelas encerradas')}>
            Encerrar {coming.length === 1 ? `a parcela ${missing ? 'que não veio' : 'futura'}` : `as ${coming.length} parcelas ${missing ? 'que faltam' : 'futuras'}`}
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
