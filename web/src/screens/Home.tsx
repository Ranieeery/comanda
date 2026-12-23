import { type ReactNode, useState } from 'react'

import type { Account, Card, Cycle, Transaction } from '../api/client'
import { useAccounts, useCategories, type useCycle, usePeople, usePlans, useTransactions } from '../api/queries'
import { BudgetDialog } from '../components/BudgetDialog'
import { Failed } from '../components/Failed'
import { NameDialog } from '../components/NameDialog'
import { Icon } from '../components/icons'
import { PeopleTiles } from '../components/PeopleTiles'
import { PlanColumns } from '../components/PlanColumns'
import { Slip } from '../components/Slip'
import type { ToastMessage } from '../components/Toast'
import { TransactionList } from '../components/TransactionList'
import { dayName } from '../lib/dates'
import { money } from '../lib/money'
import { byCategory } from '../lib/summary'

export type CycleScreen = {
  seen: ReturnType<typeof useCycle> // the cycle chosen in the picker
  picker: ReactNode
  now: string
  edit: (transaction: Transaction | 'new') => void
  notify: (message: ToastMessage) => void
}

export function Home({ seen, picker, now, edit, notify }: CycleScreen) {
  const cycle = seen.data
  const transactions = useTransactions(cycle?.id)
  const categories = useCategories()
  const accounts = useAccounts()
  const plans = usePlans(cycle)
  const people = usePeople(now).data?.filter((p) => !p.closed) ?? []
  const [editing, setEditing] = useState<'plan' | Account | null>(null)
  const failed = [seen, transactions, categories, accounts].filter((q) => q.isError && !q.data)
  const latest = transactions.data?.filter((t) => !cycle?.current || t.date <= now).slice(0, 6) ?? []
  const slices = byCategory(transactions.data ?? [], categories.data ?? [])
  const total = slices.reduce((sum, s) => sum + s.cents, 0)

  return (
    <>
      <header className="top">
        <h1 className="sr">Início</h1>
        {picker}
        <a className="icon narrow" href="#ajustes" aria-label="Ajustes">
          <Icon name="settings" />
        </a>
      </header>
      {failed.length > 0 && <Failed retry={() => failed.forEach((q) => void q.refetch())} />}
      {!failed.length && !(cycle && transactions.data && categories.data && accounts.data) && <p className="empty soft" role="status">Carregando</p>}
      {cycle && transactions.data && categories.data && accounts.data && (
        <div className="home">
          <div>
            <Slip cycle={cycle} now={now} />
            {cycle.current && !cycle.plan && accounts.data.length > 0 && (
              <button className="btn" onClick={() => setEditing('plan')}>Calcular quanto posso gastar</button>
            )}
            {cycle.cards.map((card) => (
              <CardRow
                key={card.account_id}
                card={card}
                cycle={cycle}
                now={now}
                edit={(account) => setEditing(account)}
                account={accounts.data.find((a) => a.id === card.account_id)}
              />
            ))}
            {cycle.current && accounts.data.length > 0 && <More cycle={cycle} now={now} />}
          </div>
          <div className="more">
            {cycle.current && people.length > 0 && (
              <section className="block">
                <div className="head">
                  <h2>Comandas</h2>
                  <a className="link" href="#comandas">Ver todas</a>
                </div>
                <PeopleTiles people={people} now={now} />
              </section>
            )}
            {plans.data && plans.data.length > 0 && (
              <section className="block">
                <div className="head">
                  <h2>Parcelas por {cycle.by_card ? 'fatura' : 'mês'} (R$)</h2>
                  <a className="link" href="#parcelas">Ver compras</a>
                </div>
                <PlanColumns plans={plans.data} cycle={cycle} now={now} />
              </section>
            )}
            {slices.length > 0 && (
              <section className="block">
                <div className="head">
                  <h2>Por categoria</h2>
                </div>
                <ul className="items plain">
                  {slices.map((s) => (
                    <li key={s.name}>
                      <span>{s.name}</span>
                      <span className="bar">
                        <i style={{ width: `${(s.cents / total) * 100}%` }} />
                      </span>
                      <b>{money(s.cents)}</b>
                    </li>
                  ))}
                </ul>
              </section>
            )}
            <section className="block">
              <div className="head">
                <h2>{cycle.current ? 'Últimos lançamentos' : 'Lançamentos'}</h2>
                {latest.length > 0 && <a className="link" href="#extrato">Ver extrato</a>}
              </div>
              {latest.length ? <TransactionList transactions={latest} now={now} edit={edit} /> : <Nothing hasAccount={accounts.data.length > 0} add={() => edit('new')} />}
            </section>
          </div>
        </div>
      )}
      {cycle && editing === 'plan' && <BudgetDialog cycle={cycle} close={() => setEditing(null)} />}
      {editing && editing !== 'plan' && <NameDialog kind="account" item={editing} close={() => setEditing(null)} notify={notify} />}
    </>
  )
}

type CardRowProps = { card: Card; cycle: Cycle; now: string; account?: Account; edit: (account: Account) => void }

/** The free limit, which for a purchase on credit may be less than what can still be spent. */
function CardRow({ card, cycle, now, account, edit }: CardRowProps) {
  const free = card.free_cents
  const ask = !account?.due_day ? 'Informar vencimento' : 'Informar limite'
  return (
    <div className="card-row">
      <p>
        {cycle.cards.length > 1 ? card.name : free === null ? 'Cartão' : 'Limite livre no cartão'}
        <small>
          Fatura até agora: {money(card.invoice_cents)}
          {account?.due_day && `, fecha em ${dayName(card.closes, now)}`}
        </small>
      </p>
      {free === null || !account?.due_day ? (
        account && <button className="link" onClick={() => edit(account)}>{ask}</button>
      ) : (
        <p>
          <b>{money(free)}</b>
          <small>{cycle.plan && free < cycle.left_cents ? 'no crédito, vale este' : `de ${money(card.limit_cents!)}`}</small>
        </p>
      )}
    </div>
  )
}

function More({ cycle, now }: { cycle: Cycle; now: string }) {
  const next = cycle.outflows.find((o) => o.date >= now)
  return (
    <ul className="rows links">
      <li>
        <a className="row" href="#saidas">
          <span>
            <b>O que sai da conta</b>
            {next && <small>{next.name}, {dayName(next.date, now)}</small>}
          </span>
          {next && <span>{money(next.amount_cents)}</span>}
        </a>
      </li>
      <li>
        <a className="row" href="#plano">
          <span>
            <b>Plano do ciclo</b>
            <small>Renda, valor a guardar e gastos fixos</small>
          </span>
        </a>
      </li>
      {cycle.plan && (
        <li>
          <a className="row" href="#ciclos">
            <b>Ciclos anteriores</b>
          </a>
        </li>
      )}
    </ul>
  )
}

export const Nothing = ({ hasAccount, add }: { hasAccount: boolean; add: () => void }) => (
  <div className="empty">
    <p>{hasAccount ? 'Nada lançado neste ciclo.' : 'Para começar, adicione o cartão ou a conta que você usa.'}</p>
    <button className="btn quiet" onClick={add}>
      {hasAccount ? 'Lançar um gasto' : 'Adicionar conta'}
    </button>
  </div>
)
