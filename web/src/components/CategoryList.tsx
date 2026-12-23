import { useState } from 'react'

import type { Category, Cycle, Transaction } from '../api/client'
import { shiftMonth, shortDay } from '../lib/dates'
import { money } from '../lib/money'
import { useTransactions } from '../api/queries'
import { ownCents } from '../lib/shares'
import { categoriesBefore, changeOf, isSpending, noCategory, type Slice } from '../lib/summary'
import { Icon, Tile } from './icons'

type Props = { slices: Slice[]; cycle: Cycle; transactions: Transaction[]; categories: Category[]; now: string; edit: (transaction: Transaction) => void }

const few = 6 // on the screen before asking for all
const some = 5 // transactions of a category

/** What was spent in each category, against the cycle before. Choosing one opens what is in it. */
export function CategoryList({ slices, cycle, transactions, categories, now, edit }: Props) {
  const [open, setOpen] = useState('')
  const [all, setAll] = useState(false)
  const last = useTransactions(shiftMonth(cycle.id, -1)).data
  const before = last && categoriesBefore(last, cycle, now, categories)
  const known = new Set(categories.map((c) => c.id))
  const inside = (id: string) => transactions.filter((t) => isSpending(t) && (id === noCategory ? !known.has(t.category_id ?? '') : t.category_id === id))
  return (
    <>
      {before && <p className="caption">{cycle.current ? 'Comparado com esta altura do ciclo anterior' : 'Comparado com o ciclo anterior'}</p>}
      <ul className="rows categories">
        {(all ? slices : slices.slice(0, few)).map((s) => {
          const change = before && changeOf(s.cents, before.get(s.id))
          const list = open === s.id ? inside(s.id) : []
          return (
            <li key={s.id}>
              <button className="row" aria-expanded={open === s.id} onClick={() => setOpen(open === s.id ? '' : s.id)}>
                <Tile category={s.icon} />
                <span>
                  <span className="pair"><b>{s.name}</b><b>{money(s.cents)}</b></span>
                  <span className="pair">
                    <span className="bar"><i style={{ width: `${(s.cents / slices[0]!.cents) * 100}%` }} /></span>
                    {change && (
                      <span className="change">
                        <span className={`trend ${change.tone}`}>
                          {change.tone !== 'same' && <Icon name={change.tone === 'good' ? 'down' : 'up'} size={14} />}
                          {change.text}
                        </span>
                      </span>
                    )}
                  </span>
                </span>
              </button>
              {list.length > 0 && (
                <ul className="rows inside">
                  {list.slice(0, some).map((t) => (
                    <li key={t.id}>
                      <button className="row" onClick={() => edit(t)}>
                        <span>
                          <b>{t.description}</b>
                          <small>
                            {shortDay(t.date, now)}
                            {t.installment && `, parcela ${t.installment.number} de ${t.installment.count}`}
                          </small>
                        </span>
                        <span>{money(-ownCents(t))}</span>
                      </button>
                    </li>
                  ))}
                  <li><a className="row" href={`#extrato/${s.id}`}><b>Ver no extrato</b></a></li>
                </ul>
              )}
            </li>
          )
        })}
      </ul>
      {slices.length > few && <button className="btn quiet" onClick={() => setAll(!all)}>{all ? 'Mostrar menos' : `Ver as ${slices.length} categorias`}</button>}
    </>
  )
}
