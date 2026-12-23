import { useState } from 'react'

import { useAccounts, useCategories, useLastYear, useMe, usePeople, useTransactions } from '../api/queries'
import { Eye } from '../components/Eye'
import { Failed } from '../components/Failed'
import { PendingList } from '../components/PendingList'
import { TransactionList } from '../components/TransactionList'
import { money } from '../lib/money'
import { ownCents } from '../lib/shares'
import { matching, noCategory } from '../lib/summary'
import { usePending } from '../offline/outbox'
import { type CycleScreen, Nothing } from './Home'

type Props = Omit<CycleScreen, 'notify'> & { category: string }

/** The transactions of a cycle, or of one of its categories, or what was found in the last year. */
export function Statement({ seen, picker, now, edit, category }: Props) {
  const [typed, setTyped] = useState('')
  const searching = typed.trim().length > 1
  const cycle = useTransactions(seen.data?.id)
  const year = useLastYear(now, searching)
  const transactions = searching ? year : cycle
  const accounts = useAccounts()
  const categories = useCategories()
  const people = usePeople(now).data
  const pending = usePending(useMe().data?.id)
  const failed = [seen, transactions, accounts, ...(category ? [categories] : [])].filter((q) => q.isError && !q.data)

  const names = new Map([...(categories.data ?? []), ...(accounts.data ?? []), ...(people ?? [])].map((i) => [i.id, i.name]))
  const inCategory = categories.data?.find((c) => c.id === category)?.name ?? 'Sem categoria'
  const known = (id: string | null) => !!categories.data?.some((c) => c.id === id)
  const filtered = searching || category !== ''
  const inThis = (id: string | null) => (category === noCategory ? !known(id) : id === category)
  const list = searching
    ? year.data && matching(year.data, typed, (t) => [t.category_id, t.account_id, t.person_id, ...t.shares.map((s) => s.person_id)].map((id) => names.get(id ?? '')))
    : category
      ? categories.data && cycle.data?.filter((t) => (t.kind === 'expense' || t.kind === 'refund') && inThis(t.category_id))
      : cycle.data
  const waiting = searching
    ? matching(pending.map((entry) => ({ entry, description: entry.body.description })), typed).map((e) => e.entry)
    : pending.filter((e) => !category || inThis(e.body.category_id ?? null))
  const spent = -(list ?? []).filter((t) => t.kind === 'expense' || t.kind === 'refund').reduce((sum, t) => sum + ownCents(t), 0)

  return (
    <>
      <header className="top">
        <h1>Extrato</h1>
        <div className="tools">
          <a className="link" href="#importar">Importar</a>
          <Eye />
        </div>
      </header>
      <div className="page">
        <label className="field search">
          <span className="sr">Buscar nos últimos 12 meses</span>
          <input type="search" placeholder="Buscar nos últimos 12 meses" autoComplete="off" value={typed} onChange={(e) => setTyped(e.target.value)} />
        </label>
        {!searching && picker}
        <PendingList entries={waiting} now={now} edit={edit} />
        <div className={filtered && list ? 'found' : undefined}>
          <p role="status">
            {filtered && list && (
              <>
                {!searching && <b>{inCategory}: </b>}
                {list.length === 0 ? 'nada encontrado' : `${list.length} ${list.length === 1 ? 'lançamento' : 'lançamentos'}`}
                {spent !== 0 && `, sua parte dos gastos é ${money(spent)}`}
              </>
            )}
          </p>
          {filtered && list && !searching && <a className="link" href="#extrato">Ver tudo</a>}
        </div>
        {list?.length ? (
          <section className="card" aria-label="Lançamentos"><TransactionList transactions={list} now={now} edit={edit} /></section>
        ) : list && accounts.data ? (
          !filtered && <Nothing hasAccount={accounts.data.length > 0} add={() => edit('new')} />
        ) : failed.length ? (
          <Failed retry={() => failed.forEach((q) => void q.refetch())} />
        ) : (
          <p className="empty soft" role="status">Carregando</p>
        )}
      </div>
    </>
  )
}
