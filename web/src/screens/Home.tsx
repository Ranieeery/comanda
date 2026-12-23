import type { Transaction } from '../api/client'
import { useAccounts, useCategories, usePlans, useTransactions } from '../api/queries'
import { Failed } from '../components/Failed'
import { MonthPicker } from '../components/MonthPicker'
import { PlanColumns } from '../components/PlanColumns'
import { TransactionList } from '../components/TransactionList'
import { monthName, monthOf } from '../lib/dates'
import { amount, money } from '../lib/money'
import { summarize } from '../lib/summary'

export type MonthScreen = {
  month: string
  setMonth: (month: string) => void
  now: string
  edit: (transaction: Transaction | 'new') => void
}

/** Until the card cycle exists, the slip shows what was spent in the calendar month. */
export function Home({ month, setMonth, now, edit }: MonthScreen) {
  const transactions = useTransactions(month)
  const categories = useCategories()
  const accounts = useAccounts()
  const plans = usePlans(monthOf(now))
  const failed = [transactions, categories, accounts].filter((q) => q.isError && !q.data)
  const { spent, received, slices } = summarize(transactions.data ?? [], categories.data ?? [])
  const total = slices.reduce((sum, s) => sum + s.cents, 0) // more than spent, if a refund has no category
  const latest = transactions.data?.filter((t) => t.date <= now).slice(0, 6) ?? []
  const ready = transactions.data && categories.data && accounts.data

  return (
    <>
      <header className="top">
        <h1 className="sr">Início</h1>
        <MonthPicker month={month} setMonth={setMonth} now={now} />
      </header>
      {failed.length > 0 && <Failed retry={() => failed.forEach((q) => void q.refetch())} />}
      {!failed.length && !ready && <p className="empty soft" role="status">Carregando</p>}
      {ready && (
        <div className="home">
          <div>
            <section className="slip">
              <h2>Gastos de {monthName(month, now)}</h2>
              <p className="big">
                <small>{spent < 0 && '−'}R$</small>
                {amount(spent)}
              </p>
              <p>{received ? `Entraram ${money(received)}` : 'Nenhuma entrada lançada'}</p>
              {slices.length > 0 && (
                <ul className="items">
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
              )}
            </section>
          </div>
          <div className="more">
          {plans.data && plans.data.length > 0 && (
            <section className="block">
              <div className="head">
                <h2>Parcelas por mês, em reais</h2>
                <a className="link" href="#parcelas">Ver compras</a>
              </div>
              <PlanColumns plans={plans.data} month={monthOf(now)} />
            </section>
          )}
          <section className="block">
            <div className="head">
              <h2>Últimos lançamentos</h2>
              {latest.length > 0 && <a className="link" href="#extrato">Ver extrato</a>}
            </div>
            {latest.length ? (
              <TransactionList transactions={latest} now={now} edit={edit} />
            ) : (
              <Nothing hasAccount={accounts.data.length > 0} month={monthName(month, now)} add={() => edit('new')} />
            )}
          </section>
          </div>
        </div>
      )}
    </>
  )
}

export const Nothing = ({ hasAccount, month, add }: { hasAccount: boolean; month: string; add: () => void }) => (
  <div className="empty">
    <p>{hasAccount ? `Nada lançado em ${month}.` : 'Para começar, adicione o cartão ou a conta que você usa.'}</p>
    <button className="btn quiet" onClick={add}>
      {hasAccount ? 'Lançar um gasto' : 'Adicionar conta'}
    </button>
  </div>
)
