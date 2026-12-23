import { useAccounts, useTransactions } from '../api/queries'
import { Failed } from '../components/Failed'
import { MonthPicker } from '../components/MonthPicker'
import { TransactionList } from '../components/TransactionList'
import { monthName } from '../lib/dates'
import { type MonthScreen, Nothing } from './Home'

export function Statement({ month, setMonth, now, edit }: MonthScreen) {
  const transactions = useTransactions(month)
  const accounts = useAccounts()
  return (
    <>
      <header className="top">
        <h1>Extrato</h1>
        <a className="link" href="#importar">Importar</a>
      </header>
      <div className="page">
        <MonthPicker month={month} setMonth={setMonth} now={now} />
        {transactions.data?.length ? (
          <TransactionList transactions={transactions.data} now={now} edit={edit} />
        ) : transactions.data && accounts.data ? (
          <Nothing hasAccount={accounts.data.length > 0} month={monthName(month, now)} add={() => edit('new')} />
        ) : transactions.isError || accounts.isError ? (
          <Failed retry={() => Promise.all([transactions.refetch(), accounts.refetch()])} />
        ) : (
          <p className="empty soft" role="status">Carregando</p>
        )}
      </div>
    </>
  )
}
