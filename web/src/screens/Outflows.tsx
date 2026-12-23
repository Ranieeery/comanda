import { Fragment } from 'react'

import type { Outflow } from '../api/client'
import { useCycle } from '../api/queries'
import { Back } from '../components/Back'
import { Failed } from '../components/Failed'
import { dayTitle } from '../lib/dates'
import { money } from '../lib/money'

const describe = ({ kind, final }: Outflow) =>
  ({
    fixed: final ? 'Gasto fixo' : 'Gasto fixo, valor estimado',
    invoice: final ? 'Fatura fechada' : 'Fatura, pelo que já está nela',
    installment: 'Parcela',
  })[kind]

/** What leaves the bank accounts, and when. */
export function Outflows({ now }: { now: string }) {
  const query = useCycle(now)
  const outflows = query.data?.outflows
  return (
    <>
      <Back title="O que sai da conta" />
      <div className="page">
        {query.isError && !outflows && <Failed retry={query.refetch} />}
        {query.isPending && <p className="empty soft" role="status">Carregando</p>}
        {outflows?.length === 0 && (
          <div className="empty">
            <p>Nada previsto até o fim do próximo ciclo. Faturas, parcelas e gastos fixos aparecem aqui.</p>
            <a className="btn quiet" href="#plano">Adicionar gastos fixos</a>
          </div>
        )}
        {outflows && outflows.length > 0 && (
          <>
            <p className="lead">
              Até o fim do próximo ciclo, devem sair <b>{money(outflows.reduce((sum, o) => sum + o.amount_cents, 0))}</b> das suas contas. O que você paga
              com o cartão sai junto com a fatura.
            </p>
            <ul className="card rows">
              {outflows.map((o, i) => (
                <Fragment key={i}>
                  {o.date !== outflows[i - 1]?.date && <li className="day">{dayTitle(o.date, now)}</li>}
                  <li className="row">
                    <span>
                      <b>{o.name}</b>
                      <small>{describe(o)}</small>
                      {o.date < now && <small className="late">Já passou do dia e não foi lançado</small>}
                    </span>
                    <span>{money(o.amount_cents)}</span>
                  </li>
                </Fragment>
              ))}
            </ul>
          </>
        )}
      </div>
    </>
  )
}
