import { useState } from 'react'

import type { Cycle, Fixed } from '../api/client'
import { Back } from '../components/Back'
import { BudgetDialog } from '../components/BudgetDialog'
import { ClosingDialog } from '../components/ClosingDialog'
import { Failed } from '../components/Failed'
import { FixedDialog } from '../components/FixedDialog'
import type { ToastMessage } from '../components/Toast'
import { useCycle } from '../api/queries'
import { dayName } from '../lib/dates'
import { money } from '../lib/money'

/** What the user decides about the current cycle and the next ones. */
export function Budget({ now, notify }: { now: string; notify: (message: ToastMessage) => void }) {
  const query = useCycle(now)
  const cycle = query.data
  const [editing, setEditing] = useState<'plan' | 'closing' | 'fixed' | Fixed | null>(null)
  const close = () => setEditing(null)
  return (
    <>
      <Back title="Plano do ciclo" />
      <div className="page">
        {query.isError && !cycle && <Failed retry={query.refetch} />}
        {query.isPending && <p className="empty soft" role="status">Carregando</p>}
        {cycle && (
          <>
            <section className="card tight">
              <ul className="rows">
                <li>
                  <button className="row" onClick={() => setEditing('plan')}>
                    <span>
                      <b>Renda</b>
                      {cycle.totals.received_cents > 0 && <small>Entraram {money(cycle.totals.received_cents)} até agora</small>}
                    </span>
                    <span>{cycle.plan ? money(cycle.plan.income_cents) : 'Informar'}</span>
                  </button>
                </li>
                <li>
                  <button className="row" onClick={() => setEditing('plan')}>
                    <b>Guardar</b>
                    <span>{cycle.plan ? money(cycle.plan.save_cents) : 'Informar'}</span>
                  </button>
                </li>
                <li>
                  {cycle.by_card ? (
                    <button className="row" onClick={() => setEditing('closing')}>
                      <span>
                        <b>Fechamento da fatura</b>
                        <small>As compras deste dia já entram no ciclo seguinte</small>
                      </span>
                      <span>{dayName(cycle.closes, now)}</span>
                    </button>
                  ) : (
                    <a className="row" href="#ajustes">
                      <span>
                        <b>O ciclo segue o mês do calendário</b>
                        <small>Informe o vencimento do cartão em Ajustes para ele seguir a fatura</small>
                      </span>
                    </a>
                  )}
                </li>
              </ul>
            </section>
            <section className="card">
              <div className="head">
                <h2>Gastos fixos</h2>
                <button className="link" onClick={() => setEditing('fixed')}>Adicionar gasto fixo</button>
              </div>
              {cycle.fixed.length ? (
                <ul className="rows">
                  {cycle.fixed.map((f) => (
                    <li key={f.id}>
                      <FixedRow fixed={f} now={now} edit={() => setEditing(f)} />
                    </li>
                  ))}
                </ul>
              ) : (
                <p className="soft">Aluguel, internet, academia: o que se repete todo mês. O valor já sai do que você pode gastar, antes mesmo de ser pago.</p>
              )}
            </section>
          </>
        )}
      </div>
      {cycle && editing && <Editor cycle={cycle} editing={editing} close={close} notify={notify} />}
    </>
  )
}

type EditorProps = { cycle: Cycle; editing: 'plan' | 'closing' | 'fixed' | Fixed; close: () => void; notify: (message: ToastMessage) => void }

function Editor({ cycle, editing, close, notify }: EditorProps) {
  if (editing === 'plan') return <BudgetDialog cycle={cycle} close={close} />
  if (editing === 'closing') return <ClosingDialog cycle={cycle} close={close} />
  return <FixedDialog cycle={cycle} fixed={editing === 'fixed' ? undefined : editing} close={close} notify={notify} />
}

function FixedRow({ fixed: f, now, edit }: { fixed: Fixed; now: string; edit: () => void }) {
  const ended = f.amount_cents === 0
  const text = (
    <>
      <span>
        <b>{f.name}</b>
        <small>
          {f.paid_cents === null ? `Dia ${f.day}${f.estimated ? ', estimado' : ''}` : `Pago em ${dayName(f.date, now)}`}
          {ended && ', encerrado'}
        </small>
      </span>
      <span>
        {money(f.paid_cents ?? f.amount_cents)}
        {f.paid_cents !== null && !ended && f.paid_cents !== f.amount_cents && <small>previsto {money(f.amount_cents)}</small>}
      </span>
    </>
  )
  return ended ? <div className="row">{text}</div> : <button className="row" onClick={edit}>{text}</button>
}
