import { Fragment, type ReactNode, useState } from 'react'

import type { Account, Card, Cycle, Transaction } from '../api/client'
import { useAccounts, useCategories, type useCycle, useMe, usePeople, usePlans, useTransactions } from '../api/queries'
import { BudgetDialog } from '../components/BudgetDialog'
import { CheckDialog } from '../components/CheckDialog'
import { Failed } from '../components/Failed'
import { NameDialog } from '../components/NameDialog'
import { Icon } from '../components/icons'
import { InstallmentRows, InvoiceMonths } from '../components/InvoiceMonths'
import { InstallNote } from '../components/InstallNote'
import { PendingList } from '../components/PendingList'
import { PeopleTiles } from '../components/PeopleTiles'
import { Slip } from '../components/Slip'
import type { ToastMessage } from '../components/Toast'
import { TransactionList } from '../components/TransactionList'
import { dayName } from '../lib/dates'
import { invoicesOf } from '../lib/invoices'
import { money } from '../lib/money'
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
  const plans = usePlans(cycle)
  const pending = usePending(useMe().data?.id)
  const people = usePeople(now).data?.filter((p) => !p.closed) ?? []
  const [chosen, setChosen] = useState({ cycle: '', month: '' }) // another cycle starts again from its own invoice
  const month = chosen.cycle === cycle?.id ? chosen.month : ''
  const invoices = cycle && plans.data?.length ? invoicesOf(plans.data, cycle).slice(0, 6) : []
  const invoice = invoices.find((i) => i.id === month) ?? invoices[0]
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
            <Paid cycle={cycle} accounts={accounts.data} transactions={transactions.data} now={now} edit={setEditing} />
            {cycle.current && accounts.data.length > 0 && <More cycle={cycle} now={now} />}
          </div>
          <div className="more">
            {cycle.current && <PendingList entries={pending} now={now} edit={edit} />}
            {cycle.current && people.length > 0 && (
              <section className="block">
                <div className="head">
                  <h2>Comandas</h2>
                  <a className="link" href="#comandas">Ver todas</a>
                </div>
                <PeopleTiles people={people} now={now} />
              </section>
            )}
            {invoice && (
              <section className="block">
                <div className="head">
                  <h2>Parcelas por {cycle.by_card ? 'fatura' : 'mês'}</h2>
                  <a className="link" href={cycle.to < now ? '#parcelas' : `#parcelas/${invoice.id}`}>Ver todas</a>
                </div>
                <InvoiceMonths invoices={invoices} chosen={invoice} choose={(month) => setChosen({ cycle: cycle.id, month })} cycle={cycle} now={now} />
                <InstallmentRows items={invoice.items.slice(0, 3)} cycle={cycle} now={now} open={() => (location.hash = `parcelas/${invoice.id}`)} />
              </section>
            )}
            {slices.length > 0 && (
              <section className="block">
                <div className="head">
                  <h2>Por categoria</h2>
                </div>
                <ul className="items plain">
                  {slices.map((s) => {
                    const row = (
                      <>
                        <span>{s.name}</span>
                        <span className="bar">
                          <i style={{ width: `${(s.cents / total) * 100}%` }} />
                        </span>
                        <b>{money(s.cents)}</b>
                      </>
                    )
                    return <li key={s.name}>{s.id ? <a href={`#extrato/${s.id}`}>{row}</a> : row}</li>
                  })}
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
      {!!accounts.data?.length && <InstallNote />}
      {cycle && editing === 'plan' && <BudgetDialog cycle={cycle} close={() => setEditing(null)} />}
      {editing && editing !== 'plan' && <NameDialog kind="account" item={editing} close={() => setEditing(null)} notify={notify} />}
    </>
  )
}

type PaidProps = { cycle: Cycle; accounts: Account[]; transactions: Transaction[]; now: string; edit: (account: Account) => void }

/** How much of the cycle is in the invoice, how much left the accounts, and the free limit. */
function Paid({ cycle, accounts, transactions, now, edit }: PaidProps) {
  const cards = accounts.filter((a) => a.kind === 'credit_card')
  const [checking, setChecking] = useState<Account | null>(null)
  const invoice = (account: Account) => cycle.cards.find((c) => c.account_id === account.id)?.invoice_cents ?? spentIn(transactions, [account]).cents
  const direct = spentIn(transactions, accounts.filter((a) => a.kind !== 'credit_card'))
  const name = cycle.current ? 'Fatura até agora' : cycle.to < now ? 'Fatura' : 'Fatura prevista'
  return (
    <div className="paid">
      {cards.map((account) => {
        const card = cycle.cards.find((c) => c.account_id === account.id)
        const { shared } = spentIn(transactions, [account])
        const notes = [
          card && account.due_day && `fecha em ${dayName(card.closes, now)}`,
          shared > 0 && `inclui ${money(shared)} de outras pessoas`,
        ].filter(Boolean)
        return (
          <Fragment key={account.id}>
            <div className="card-row">
              <p>
                {name}{cards.length > 1 && `, ${account.name}`}
                {notes.length > 0 && <small>{notes.join(', ')}</small>}
              </p>
              <p>
                <b>{money(invoice(account))}</b>
                {(cycle.current || cycle.to < now) && invoice(account) > 0 && (
                  <button className="link" onClick={() => setChecking(account)}>Conferir<span className="sr"> a fatura{cards.length > 1 && `, ${account.name}`}</span></button>
                )}
              </p>
            </div>
            {card && <FreeLimit card={card} cycle={cycle} account={account} several={cards.length > 1} edit={edit} />}
          </Fragment>
        )
      })}
      {direct.cents !== 0 && (
        <div className="card-row">
          <p>
            Pix, débito e boletos
            <small>{direct.shared > 0 ? `direto da conta, inclui ${money(direct.shared)} de outras pessoas` : 'direto da conta'}</small>
          </p>
          <b>{money(direct.cents)}</b>
        </div>
      )}
      {checking && <CheckDialog cycle={cycle} account={checking} cents={invoice(checking)} now={now} close={() => setChecking(null)} />}
    </div>
  )
}

type FreeLimitProps = { card: Card; cycle: Cycle; account: Account; several: boolean; edit: (account: Account) => void }

/** For a purchase on credit, it may be less than what can still be spent. */
function FreeLimit({ card, cycle, account, several, edit }: FreeLimitProps) {
  const free = card.free_cents
  return (
    <div className="card-row">
      <p>
        Limite livre{several && `, ${account.name}`}
        {free !== null && <small>de {money(card.limit_cents!)}</small>}
      </p>
      {free === null || !account.due_day ? (
        <button className="link" onClick={() => edit(account)}>{account.due_day ? 'Informar limite' : 'Informar vencimento'}</button>
      ) : (
        <p>
          <b>{money(free)}</b>
          {cycle.plan && free < cycle.left_cents && <small>no crédito, vale este</small>}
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
