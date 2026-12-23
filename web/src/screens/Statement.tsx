import { useAccounts, useTransactions } from '../api/queries'
import { Failed } from '../components/Failed'
import { TransactionList } from '../components/TransactionList'
import { type CycleScreen, Nothing } from './Home'

export function Statement({ seen, picker, now, edit }: Omit<CycleScreen, 'notify'>) {
  const transactions = useTransactions(seen.data?.id)
  const accounts = useAccounts()
  const failed = [seen, transactions, accounts].filter((q) => q.isError && !q.data)
  return (
    <>
      <header className="top">
        <h1>Extrato</h1>
        <a className="link" href="#importar">Importar</a>
      </header>
      <div className="page">
        {picker}
        {transactions.data?.length ? (
          <TransactionList transactions={transactions.data} now={now} edit={edit} />
        ) : transactions.data && accounts.data ? (
          <Nothing hasAccount={accounts.data.length > 0} add={() => edit('new')} />
        ) : failed.length ? (
          <Failed retry={() => failed.forEach((q) => void q.refetch())} />
        ) : (
          <p className="empty soft" role="status">Carregando</p>
        )}
      </div>
    </>
  )
}
