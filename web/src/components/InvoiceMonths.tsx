import type { Cycle } from '../api/client'
import { cycleMonth } from '../lib/cycle'
import { monthName, shortMonth } from '../lib/dates'
import { type Invoice, isOpen } from '../lib/invoices'
import { money, shown, sign } from '../lib/money'

type Props = { invoices: Invoice[]; chosen: Invoice; choose: (id: string) => void; cycle: Cycle; now: string }

/** The instalments of each invoice. Choosing a month changes the total and what comes below it. */
export function InvoiceMonths({ invoices, chosen, choose, cycle, now }: Props) {
  const top = Math.max(...invoices.map((i) => i.total), 1)
  const name = (invoice: Invoice) => (isOpen(invoice, cycle) ? 'Parcelas da fatura atual' : nameOf(invoice))
  const nameOf = ({ id }: Invoice) => `${cycle.by_card ? 'Fatura de ' : 'Parcelas de '}${monthName(cycleMonth(id, cycle.by_card), now)}`
  const before = invoices[invoices.indexOf(chosen) - 1]
  const change = before ? chosen.total - before.total : 0
  return (
    <>
      <div className="months" aria-live="polite">
        <h2>{name(chosen)}</h2>
        <p className="num">
          <small>{sign(chosen.total)}R$</small> {shown(chosen.total)}
        </p>
        <p className="soft">
          {isOpen(chosen, cycle)
            ? 'só a sua parte, e já no total do cartão'
            : !before
              ? 'em parcelas, só a sua parte'
              : change === 0
                ? 'em parcelas, igual ao mês anterior'
                : `em parcelas, ${money(Math.abs(change))} a ${change < 0 ? 'menos' : 'mais'} que no mês anterior`}
        </p>
      </div>
      <ul className="cols">
        {invoices.map((i) => (
          <li key={i.id}>
            <button aria-pressed={i === chosen} onClick={() => choose(i.id)}>
              <span className="sr">{`${name(i)}: ${money(i.total)}`}</span>
              <i aria-hidden="true" style={{ height: `${Math.max((i.total / top) * 84, 3)}px` }} />
              <span aria-hidden="true">{shortMonth(cycleMonth(i.id, cycle.by_card))}</span>
            </button>
          </li>
        ))}
      </ul>
    </>
  )
}

type RowsProps = { items: Invoice['items']; cycle: Cycle; now: string; open: (item: Invoice['items'][number]) => void }

export function InstallmentRows({ items, cycle, now, open }: RowsProps) {
  if (!items.length) return <p className="soft">Nenhuma parcela {cycle.by_card ? 'nesta fatura' : 'neste mês'}.</p>
  return (
    <ul className="rows">
      {items.map((item) => {
        const { plan, number, own, shared_cents: shared } = item
        const end = monthName(cycleMonth(plan.installments.at(-1)!.cycle, cycle.by_card), now)
        return (
          <li key={item.transaction_id}>
            <button className="row" onClick={() => open(item)}>
              <span>
                <b>{plan.description}</b>
                <small>{number === plan.count ? `Última parcela, ${number} de ${plan.count}` : `Parcela ${number} de ${plan.count}, até ${end}`}</small>
                {shared > 0 && <small>mais {money(shared)} de outras pessoas</small>}
              </span>
              <span>{money(own)}</span>
            </button>
          </li>
        )
      })}
    </ul>
  )
}
