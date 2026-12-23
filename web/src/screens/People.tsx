import { useState } from 'react'

import { usePeople } from '../api/queries'
import { Eye } from '../components/Eye'
import { Failed } from '../components/Failed'
import { PeopleTiles } from '../components/PeopleTiles'
import { PersonDialog } from '../components/PersonDialog'
import type { ToastMessage } from '../components/Toast'
import { money } from '../lib/money'

export function People({ now, notify }: { now: string; notify: (message: ToastMessage) => void }) {
  const people = usePeople(now)
  const [adding, setAdding] = useState(false)
  const open = people.data?.filter((p) => !p.closed) ?? []
  const closed = people.data?.filter((p) => p.closed) ?? []
  const total = open.reduce((sum, p) => sum + Math.max(p.owed_cents, 0), 0)
  return (
    <>
      <header className="top">
        <h1>Comandas</h1>
        <Eye />
      </header>
      <div className="page">
        {people.isError && !people.data && <Failed retry={people.refetch} />}
        {people.isPending && <p className="empty soft" role="status">Carregando</p>}
        {people.data && (
          <>
            <section className="card">
              {people.data.length ? (
                <>
                  <p className="soft">Para receber até este ciclo</p>
                  <p className="num">{money(total)}</p>
                </>
              ) : (
                <p>Alguém comprou no seu cartão ou dividiu um gasto com você? Abra uma comanda e acompanhe o que a pessoa deve, parcela por parcela.</p>
              )}
              <PeopleTiles people={open} now={now} add={() => setAdding(true)} />
            </section>
            {closed.length > 0 && (
              <details className="card">
                <summary>{closed.length === 1 ? '1 comanda fechada' : `${closed.length} comandas fechadas`}</summary>
                <ul className="rows">
                  {closed.map((p) => (
                    <li key={p.id}>
                      <a className="row" href={`#comanda/${p.id}`}><b>{p.name}</b></a>
                    </li>
                  ))}
                </ul>
              </details>
            )}
          </>
        )}
      </div>
      {adding && <PersonDialog now={now} close={() => setAdding(false)} saved={(id) => (location.hash = `comanda/${id}`)} notify={notify} />}
    </>
  )
}
