import { type ReactNode, useState } from 'react'

import type { Forecast } from '../api/client'
import { useForecast } from '../api/queries'
import { Problem } from '../components/Dialog'
import type { ToastMessage } from '../components/Toast'
import { monthName } from '../lib/dates'
import { money } from '../lib/money'

type Item = Forecast['items'][number]
type Props = { forecast: Forecast; file: File; account: string; now: string; notify: (message: ToastMessage) => void; done: () => void }

/** An invoice that did not open yet: the bank already knows which instalments come in it. */
export function ForecastReview({ forecast, file, account, now, notify, done }: Props) {
  const save = useForecast()
  const [keep, setKeep] = useState<string[]>([])
  const { items, same, others } = forecast
  const month = monthName(forecast.cycle, now)
  // Dividing leaves some cents, which are not worth a line each.
  const cents = items.filter((i) => i.cents !== null && i.was_cents !== null && Math.abs(i.cents - i.was_cents) <= i.installment.count)
  const changed = items.filter((i) => i.cents !== null && i.was_cents !== null && !cents.includes(i))
  const gone = items.filter((i) => i.cents === null)
  const fresh = items.filter((i) => i.was_cents === null)

  const submit = () =>
    save.mutate({ file, account, keep }, {
      onSuccess: () => {
        notify({ text: 'Previsão atualizada' })
        done()
        location.hash = `faturas/${forecast.cycle}`
      },
    })
  const list = (title: string, all: Item[], value: (item: Item) => string, more?: (item: Item) => ReactNode) =>
    all.length > 0 && (
      <section className="card">
        <div className="head"><h2>{title}</h2></div>
        <ul className="rows">
          {all.map((item, i) => (
            <li key={item.transaction_id ?? i} className="row">
              <span>
                <b>{item.description}</b>
                <small>Parcela {item.installment.number} de {item.installment.count}</small>
                {more?.(item)}
              </span>
              <span>{value(item)}</span>
            </li>
          ))}
        </ul>
      </section>
    )
  return (
    <>
      <section className="card">
        <p className="lead">
          A fatura de {month} ainda não abriu. Por enquanto, o banco prevê <b>{money(-forecast.total_cents)}</b> em parcelas.
        </p>
        <p className="soft">
          {[
            same > 0 && (same === 1 ? '1 parcela já está igual' : `${same} parcelas já estão iguais`),
            cents.length > 0 && (cents.length === 1 ? '1 muda só alguns centavos' : `${cents.length} mudam só alguns centavos`),
          ].filter(Boolean).join(', ') || 'Nada aqui era igual ao do banco'}.
          {others > 0 && ` ${others === 1 ? '1 lançamento que não é parcela fica' : `${others} lançamentos que não são parcelas ficam`} para quando ela abrir.`}
        </p>
      </section>
      {list('Mudam de valor', changed, (i) => money(-i.cents!), (i) => <small>Aqui estava {money(-i.was_cents!)}</small>)}
      {list('O banco não vai cobrar', gone, (i) => money(-i.was_cents!), (i) => {
        const id = i.transaction_id!
        const stays = keep.includes(id)
        return (
          <button className="link" onClick={() => setKeep(stays ? keep.filter((k) => k !== id) : [...keep, id])}>
            {stays ? 'Tirar da previsão' : 'Manter mesmo assim'}<span className="sr"> {i.description}</span>
          </button>
        )
      })}
      {list('Novas', fresh, (i) => money(-i.cents!))}
      <div className="actions">
        {save.error && <Problem text="Não consegui atualizar, e nada mudou. Tente de novo." />}
        {items.length > 0 ? (
          <button className="btn" disabled={save.isPending} onClick={submit}>{save.isPending ? 'Atualizando' : 'Atualizar a previsão'}</button>
        ) : (
          <p>A previsão daqui já é igual à do banco.</p>
        )}
        <button className="btn quiet" disabled={save.isPending} onClick={done}>{items.length > 0 ? 'Cancelar' : 'Escolher outro arquivo'}</button>
      </div>
    </>
  )
}
