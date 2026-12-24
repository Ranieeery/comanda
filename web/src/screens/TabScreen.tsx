import { useState } from 'react'

import { ApiError } from '../api/client'
import { useCycle, useTab } from '../api/queries'
import { Back } from '../components/Back'
import { ClaimCards } from '../components/ClaimCards'
import { Failed } from '../components/Failed'
import { LinkCard } from '../components/LinkCard'
import { papers, tabNote } from '../components/PeopleTiles'
import { PersonDialog } from '../components/PersonDialog'
import type { ToastMessage } from '../components/Toast'
import type { Preset } from '../components/TransactionDialog'
import { inCycle } from '../lib/cycle'
import { shortDay } from '../lib/dates'
import { money, shown } from '../lib/money'

type Props = { id: string; now: string; add: (preset: Preset) => void; notify: (message: ToastMessage) => void }

/** The tab of a person: what was consumed, what was paid and what is still to come. */
export function TabScreen({ id, now, add, notify }: Props) {
  const tab = useTab(id, now)
  const cycle = useCycle(now).data
  const [editing, setEditing] = useState(false)
  const gone = tab.error instanceof ApiError && tab.error.status === 404
  const person = gone ? undefined : tab.data?.person
  const owed = person?.owed_cents ?? 0
  return (
    <>
      <Back title={person ? `Comanda de ${person.name}` : 'Comanda'} to="comandas">
        {person && <button className="link" onClick={() => setEditing(true)}>Editar</button>}
      </Back>
      <div className="page">
        {gone && <p className="empty">Esta comanda não existe mais.</p>}
        {tab.isError && !gone && !tab.data && <Failed retry={tab.refetch} />}
        {tab.isPending && <p className="empty soft" role="status">Carregando</p>}
        {person && tab.data && (
          <>
            <ClaimCards people={[person]} now={now} notify={notify} />
            <section className={`slip ${papers[person.color]}`}>
              <h2>{person.closed ? 'Comanda fechada' : owed < 0 ? 'Crédito' : 'A receber'}</h2>
              <p className="big">
                <small>R$</small>
                {shown(owed)}
              </p>
              <p className={person.late_cents > 0 ? 'late' : undefined}>{tab.data.items.length ? tabNote(person, now) : 'Nada na comanda ainda'}</p>
              {tab.data.items.length > 0 && (
                <ul className="items tab">
                  {tab.data.items.map((i) => (
                    <li key={i.transaction_id}>
                      <span>{shortDay(i.date, now)}</span>
                      <span>
                        {i.payment ? 'Pagamento' : i.description}
                        {i.installment && `, parcela ${i.installment.number} de ${i.installment.count}`}
                      </span>
                      <b>{money(i.amount_cents)}</b>
                    </li>
                  ))}
                </ul>
              )}
            </section>
            <div className="two">
              <button className="btn" onClick={() => add({ kind: 'repayment', person: id, cents: Math.max(owed, 0) })}>Registrar pagamento</button>
              <button className="btn quiet" onClick={() => add({ kind: 'expense', person: id, cents: 0 })}>Pôr na comanda</button>
            </div>
            <LinkCard key={person.link?.name ?? ''} person={person} now={now} notify={notify} />
            {person.next.length > 0 && cycle && (
              <section className="card">
                <div className="head"><h2>Próximos ciclos</h2></div>
                <ul className="rows compact">
                  {person.next.map((n) => (
                    <li key={n.cycle} className="line">
                      <span className="period">{inCycle(n.cycle, cycle.by_card, now)}</span>
                      <span>{money(n.amount_cents)}</span>
                    </li>
                  ))}
                </ul>
              </section>
            )}
          </>
        )}
      </div>
      {editing && person && (
        <PersonDialog person={person} now={now} close={() => setEditing(false)} deleted={() => (location.hash = 'comandas')} notify={notify} />
      )}
    </>
  )
}
