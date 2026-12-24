import { type ReactNode, useState } from 'react'

import type { Account, Cycle, Transaction } from '../api/client'
import { useAccounts, useCategories, type useCycle, useGoals, useMe, useOwed, usePeople, usePlans, useTransactions } from '../api/queries'
import { BudgetDialog } from '../components/BudgetDialog'
import { CardLimit } from '../components/CardLimit'
import { CategoryList } from '../components/CategoryList'
import { ClaimCards } from '../components/ClaimCards'
import { ClosedCycle } from '../components/ClosedCycle'
import { Eye } from '../components/Eye'
import { Failed } from '../components/Failed'
import { GoalRows } from '../components/GoalRows'
import { Icon, Tile } from '../components/icons'
import { InstallmentRows, InvoiceMonths } from '../components/InvoiceMonths'
import { missingIn } from '../components/MissingList'
import { PaceCard } from '../components/PaceCard'
import { PendingList } from '../components/PendingList'
import { owedNote, PeopleTiles } from '../components/PeopleTiles'
import { RefusedClaim } from '../components/RefusedClaim'
import { Slip } from '../components/Slip'
import type { ToastMessage } from '../components/Toast'
import { TransactionList } from '../components/TransactionList'
import { dayName } from '../lib/dates'
import { savedIn } from '../lib/goals'
import { firstOf, invoicesOf } from '../lib/invoices'
import { money } from '../lib/money'
import { owedMoney } from '../lib/owed'
import { byCategory, spentIn } from '../lib/summary'
import { type Pending, usePending } from '../offline/outbox'

export type CycleScreen = {
  seen: ReturnType<typeof useCycle> // the cycle chosen in the picker
  picker: ReactNode
  now: string
  edit: (transaction: Transaction | Pending | 'new') => void
  notify: (message: ToastMessage) => void
}

export function Home({ seen, picker, now, edit, notify }: CycleScreen) {
  const cycle = seen.data
  const transactions = useTransactions(cycle?.id)
  const categories = useCategories()
  const accounts = useAccounts()
  const pending = usePending(useMe().data?.id)
  const goals = useGoals(now).data
  const people = usePeople(now).data ?? []
  const owed = useOwed(now).data ?? []
  const toPay = owed.filter((t) => t.owed_cents > 0 || t.hidden)
  const [planning, setPlanning] = useState(false)
  const missing = missingIn(usePlans(cycle).data ?? []).length
  const failed = [seen, transactions, categories, accounts].filter((q) => q.isError && !q.data)
  const latest = transactions.data?.filter((t) => !cycle?.current || t.date <= now).slice(0, 6) ?? []
  const cards = accounts.data?.filter((a) => a.kind === 'credit_card') ?? []
  return (
    <>
      <header className="top">
        <h1 className="sr">Início</h1>
        {picker}
        <div className="tools">
          <Eye />
          <a className="icon narrow" href="#ajustes" aria-label="Ajustes">
            <Icon name="settings" />
          </a>
        </div>
      </header>
      {failed.length > 0 && <Failed retry={() => failed.forEach((q) => void q.refetch())} />}
      {!failed.length && !(cycle && transactions.data && categories.data && accounts.data) && <p className="empty soft" role="status">Carregando</p>}
      {cycle && transactions.data && categories.data && accounts.data && (
        <div className="home">
          <div className="column">
            <Slip cycle={cycle} now={now} hides={owed.some((t) => t.counts && (t.hidden || (cycle.from > now && t.hides !== false)))} />
            {cycle.current && !cycle.plan && accounts.data.length > 0 && (
              <button className="btn" onClick={() => setPlanning(true)}>Calcular quanto posso gastar</button>
            )}
            {cycle.current && goals && <ClosedCycle goals={goals} now={now} notify={notify} />}
            {cycle.current && <ClaimCards people={people} now={now} notify={notify} />}
            {cycle.current && owed.map((t) => <RefusedClaim key={t.id} tab={t} now={now} notify={notify} />)}
            {cycle.current && missing > 0 && (
              <div className="card tight">
                <a className="row" href="#faturas">
                  <span>
                    <b>{missing === 1 ? '1 parcela não veio na fatura' : `${missing} parcelas não vieram na fatura`}</b>
                    <small>Veja se foi cancelada ou antecipada</small>
                  </span>
                  <span className="link">Ver</span>
                </a>
              </div>
            )}
            {cycle.current && <PendingList entries={pending} now={now} edit={edit} />}
            <PaceCard key={cycle.id} cycle={cycle} transactions={transactions.data} now={now} />
            {cards.map((account) => (
              <CardLimit key={account.id} cycle={cycle} account={account} transactions={transactions.data} several={cards.length > 1} now={now} link notify={notify} />
            ))}
            {cycle.current && toPay.length > 0 && (
              <section className="card">
                <div className="head"><h2>Para pagar</h2></div>
                <ul className="rows">
                  {toPay.map((t) => (
                    <li key={t.id}>
                      <a className="row" href={`#devo/${t.id}`}>
                        <span>
                          <b>{t.name}</b>
                          <small className={t.late_cents > 0 ? 'late' : undefined}>{t.claim && !t.claim.refused ? 'Esperando confirmar' : owedNote(t, now)}</small>
                        </span>
                        <span>{owedMoney(t)}</span>
                      </a>
                    </li>
                  ))}
                </ul>
              </section>
            )}
            {cycle.current && goals && goals.goals.length > 0 && (
              <section className="card">
                <div className="head">
                  <h2>Metas</h2>
                  <a className="link" href="#metas">Ver metas</a>
                </div>
                <p className="num">{money(savedIn(goals))}</p>
                <p className="caption">Guardados até agora</p>
                <GoalRows goals={goals.goals.slice(0, 3)} />
              </section>
            )}
            <More cycle={cycle} accounts={accounts.data} transactions={transactions.data} now={now} invite={goals?.goals.length === 0} />
          </div>
          <div className="column">
            <Subjects key={cycle.id} cycle={cycle} transactions={transactions.data} now={now} edit={edit} />
            <section className="card">
              <div className="head">
                <h2>{cycle.current ? 'Últimos lançamentos' : 'Lançamentos'}</h2>
                {latest.length > 0 && <a className="link" href="#extrato">Ver extrato</a>}
              </div>
              {latest.length ? <TransactionList transactions={latest} now={now} edit={edit} /> : <Nothing hasAccount={accounts.data.length > 0} add={() => edit('new')} />}
            </section>
          </div>
        </div>
      )}
      {cycle && planning && <BudgetDialog cycle={cycle} close={() => setPlanning(false)} />}
    </>
  )
}

const subjects = { categories: 'Categorias', plans: 'Parcelas', people: 'Comandas' }
type Subject = keyof typeof subjects

/** Three ways of looking at the cycle, in one card. Those without anything to show stay out. */
function Subjects({ cycle, transactions, now, edit }: { cycle: Cycle; transactions: Transaction[]; now: string; edit: (transaction: Transaction) => void }) {
  const categories = useCategories().data ?? []
  const plans = usePlans(cycle).data
  const people = usePeople(now).data?.filter((p) => !p.closed) ?? []
  const [chosen, setChosen] = useState<Subject>('categories')
  const [month, setMonth] = useState('')
  const slices = byCategory(transactions, categories)
  const invoices = plans?.length ? invoicesOf(plans, cycle).slice(0, 6) : []
  const invoice = invoices.find((i) => i.id === month) ?? firstOf(invoices, cycle)
  const has: Record<Subject, boolean> = { categories: slices.length > 0, plans: !!invoice, people: cycle.current && people.length > 0 }
  const options = (Object.keys(subjects) as Subject[]).filter((s) => has[s])
  const seen = has[chosen] ? chosen : options[0]
  if (!seen) return null
  return (
    <section className="card">
      {options.length === 1 ? (
        <div className="head"><h2>{subjects[seen]}</h2></div>
      ) : (
        <div className="switch" role="group" aria-label="O que ver">
          {options.map((s) => (
            <button key={s} aria-pressed={s === seen} onClick={() => setChosen(s)}>{subjects[s]}</button>
          ))}
        </div>
      )}
      {seen === 'categories' && <CategoryList slices={slices} cycle={cycle} transactions={transactions} categories={categories} now={now} edit={edit} />}
      {seen === 'plans' && invoice && (
        <>
          <InvoiceMonths invoices={invoices} chosen={invoice} choose={setMonth} cycle={cycle} now={now} />
          <InstallmentRows items={invoice.items.slice(0, 3)} cycle={cycle} now={now} open={() => (location.hash = `faturas/${invoice.id}`)} />
          <a className="btn quiet" href={cycle.to < now ? '#faturas' : `#faturas/${invoice.id}`}>Ver todas as parcelas</a>
        </>
      )}
      {seen === 'people' && (
        <>
          <PeopleTiles people={people} now={now} />
          <a className="btn quiet" href="#comandas">Ver as comandas</a>
        </>
      )}
    </section>
  )
}

/** What left the accounts without passing by a card, and where the rest is. */
function More({ cycle, accounts, transactions, now, invite }: { cycle: Cycle; accounts: Account[]; transactions: Transaction[]; now: string; invite: boolean }) {
  const next = cycle.outflows.find((o) => o.date >= now)
  const direct = spentIn(transactions, accounts.filter((a) => a.kind !== 'credit_card'))
  const links = cycle.current && accounts.length > 0
  if (!links && direct.cents === 0) return null
  return (
    <section className="card tight" aria-label="Contas e plano">
      <ul className="rows">
        {direct.cents !== 0 && (
          <li className="row">
            <Tile icon="bank" />
            <span>
              <b>Pix, débito e boletos</b>
              <small>{direct.shared > 0 ? `Direto da conta, inclui ${money(direct.shared)} de outras pessoas` : 'Direto da conta'}</small>
            </span>
            <span>{money(direct.cents)}</span>
          </li>
        )}
        {links && (
          <>
            <li>
              <a className="row" href="#saidas">
                <Tile icon="calendar" />
                <span>
                  <b>O que sai da conta</b>
                  {next && <small>{next.name}, {dayName(next.date, now)}</small>}
                </span>
                {next && <span>{money(next.amount_cents)}</span>}
              </a>
            </li>
            <li>
              <a className="row" href="#plano">
                <Tile icon="settings" />
                <span>
                  <b>Plano do ciclo</b>
                  <small>Renda, valor a guardar e gastos fixos</small>
                </span>
              </a>
            </li>
            {cycle.plan && invite && (
              <li>
                <a className="row" href="#metas">
                  <Tile icon="target" />
                  <span>
                    <b>Metas</b>
                    <small>Junte para alguma coisa com o que você guarda</small>
                  </span>
                </a>
              </li>
            )}
            {cycle.plan && (
              <li>
                <a className="row" href="#ciclos">
                  <Tile icon="history" />
                  <span><b>Ciclos anteriores</b></span>
                </a>
              </li>
            )}
          </>
        )}
      </ul>
    </section>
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
