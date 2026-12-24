import { Fragment } from 'react'

import type { Transaction } from '../api/client'
import { useAccounts, useCategories, useGoals, usePeople } from '../api/queries'
import { dayTitle } from '../lib/dates'
import { listed } from '../lib/money'
import { Tile } from './icons'
import { ShareTags } from './ShareTags'

type Props = { transactions: Transaction[]; now: string; edit: (transaction: Transaction) => void }

/** Grouped by day, in the order given by the service: newest first. */
export function TransactionList({ transactions, now, edit }: Props) {
  const accounts = new Map(useAccounts().data?.map((a) => [a.id, a.name]))
  const categories = new Map(useCategories().data?.map((c) => [c.id, c]))
  const people = usePeople(now).data ?? []
  const goals = new Map(useGoals(now).data?.goals.map((g) => [g.id, g.name]))
  return (
    <ul className="rows">
      {transactions.map((t, i) => (
        <Fragment key={t.id}>
          {t.date !== transactions[i - 1]?.date && <li className="day">{dayTitle(t.date, now)}</li>}
          <li>
            <button className="row" onClick={() => edit(t)}>
              <Tile icon={t.kind === 'transfer' ? 'swap' : t.kind === 'repayment' ? 'tab' : undefined} category={categories.get(t.category_id ?? '')?.icon} />
              <span>
                <b>{t.description}</b>
                <small>
                  {t.kind === 'transfer' ? 'Entre contas' : t.kind === 'repayment' ? 'Pagamento de comanda' : (categories.get(t.category_id ?? '')?.name ?? 'Sem categoria')}
                  {t.installment && `, parcela ${t.installment.number} de ${t.installment.count}`}
                </small>
                {t.goal_id && <small>{t.amount_cents < 0 ? 'Pago com' : 'De volta para'} {goals.has(t.goal_id) ? `a meta ${goals.get(t.goal_id)}` : 'uma meta'}</small>}
                <ShareTags people={people} cents={Math.abs(t.amount_cents)} shares={t.shares} payer={t.person_id} />
              </span>
              <span className={t.amount_cents > 0 && t.kind !== 'transfer' ? 'in' : undefined}>
                {listed(t.amount_cents)}
                <small>{t.expected ? 'Prevista' : accounts.get(t.account_id)}</small>
              </span>
            </button>
          </li>
        </Fragment>
      ))}
    </ul>
  )
}
