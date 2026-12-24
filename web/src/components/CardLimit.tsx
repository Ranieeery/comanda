import { useState } from 'react'

import type { Account, Cycle, Transaction } from '../api/client'
import { dayName } from '../lib/dates'
import { money } from '../lib/money'
import { spentIn } from '../lib/summary'
import { CheckDialog } from './CheckDialog'
import { NameDialog } from './NameDialog'
import type { ToastMessage } from './Toast'

type Props = { cycle: Cycle; account: Account; transactions: Transaction[]; several: boolean; now: string; link?: boolean; notify: (message: ToastMessage) => void }
type Part = { id: string; name: string; cents: number; note: string; warning?: string }

/** The invoice of a card, and what takes its limit. Choosing a part shows its number above. */
export function CardLimit({ cycle, account, transactions, several, now, link, notify }: Props) {
  const [chosen, setChosen] = useState('invoice')
  const [checking, setChecking] = useState(false)
  const [editing, setEditing] = useState(false)
  const card = cycle.cards.find((c) => c.account_id === account.id)
  const { cents, shared } = spentIn(transactions, [account])
  const bill = cycle.invoices.find((i) => i.account_id === account.id)
  const invoice = card?.invoice_cents ?? bill?.cents ?? cents
  const free = card && account.due_day ? card.free_cents : null
  const parts: Part[] = [
    {
      id: 'invoice', name: cycle.current ? 'Fatura até agora' : cycle.to < now ? 'Fatura' : 'Fatura prevista', cents: invoice,
      note: [
        card && account.due_day && `Fecha em ${dayName(card.closes, now)} e vence em ${dayName(card.due, now)}.`,
        // The entries of the statement alone do not add up to it.
        !!bill?.paid_cents && `Já sem ${money(bill.paid_cents)} que você pagou adiantado.`,
        !!bill?.carried_cents && (bill.carried_cents > 0 ? `Com ${money(bill.carried_cents)} do acerto da fatura anterior.` : `Já sem ${money(-bill.carried_cents)} que sobraram da fatura anterior.`),
        shared > 0 && `Inclui ${money(shared)} de outras pessoas.`,
      ].filter(Boolean).join(' '),
    },
  ]
  if (card && free !== null) {
    if (card.closed_cents > 0) parts.push({ id: 'closed', name: 'Fatura fechada', cents: card.closed_cents, note: 'Já fechou e ainda não foi paga.' })
    parts.push({ id: 'future', name: 'Próximas faturas', cents: card.future_cents, note: 'Parcelas que já ocupam o limite.' })
    parts.push({
      id: 'free', name: 'Limite livre', cents: free, note: `De ${money(card.limit_cents!)}.`,
      warning: cycle.plan && free < cycle.left_cents ? 'No crédito, vale este' : undefined,
    })
  }
  const part = parts.find((p) => p.id === chosen) ?? parts[0]!
  return (
    <section className="card">
      <div className="head">
        <h2>{several ? account.name : 'Cartão'}</h2>
        {link && <a className="link" href="#faturas">Ver faturas</a>}
      </div>
      <div className="line" aria-live="polite">
        <p className="num">{money(part.cents)}</p>
        {part.id === 'invoice' && cycle.from <= now && invoice > 0 && (
          <button className="link" onClick={() => setChecking(true)}>Conferir<span className="sr"> a fatura{several && `, ${account.name}`}</span></button>
        )}
      </div>
      <p className="soft">{part.name}{part.note && `. ${part.note}`}</p>
      {parts.length > 1 && (
        <>
          {/* The same choices are in the list below, with their names. */}
          <div className="limit" aria-hidden="true">
            {parts.map((p) => p.cents > 0 && <span key={p.id} className={p.id} style={{ flexGrow: p.cents }} onClick={() => setChosen(p.id)} />)}
          </div>
          <ul className="parts">
            {parts.map((p) => (
              <li key={p.id}>
                <button className="row" aria-pressed={p === part} onClick={() => setChosen(p.id)}>
                  <i className={`dot ${p.id}`} />
                  <span>
                    {p.name}
                    {p.warning && <small>{p.warning}</small>}
                  </span>
                  <span>{money(p.cents)}</span>
                </button>
              </li>
            ))}
          </ul>
        </>
      )}
      {card && free === null && (
        <button className="btn quiet" onClick={() => setEditing(true)}>{account.due_day ? 'Informar limite' : 'Informar vencimento'}</button>
      )}
      {checking && <CheckDialog cycle={cycle} account={account} cents={invoice} now={now} close={() => setChecking(false)} />}
      {editing && <NameDialog kind="account" item={account} close={() => setEditing(false)} notify={notify} />}
    </section>
  )
}
