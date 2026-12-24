import { useState } from 'react'

import type { Account, Cycle, Transaction } from '../api/client'
import { useMe, useTransactions } from '../api/queries'
import { explainGap } from '../lib/check'
import { shiftMonth } from '../lib/dates'
import { money } from '../lib/money'
import { usePending } from '../offline/outbox'
import { Dialog } from './Dialog'
import { Failed } from './Failed'
import { MoneyField } from './MoneyField'

type Props = { cycle: Cycle; account: Account; cents: number; now: string; close: () => void }

/** Compares the invoice with the one of the bank, to the cent. Nothing is recorded. */
export function CheckDialog({ cycle, account, cents, now, close }: Props) {
  const [bank, setBank] = useState(0)
  const [checked, setChecked] = useState<number | null>(null)
  // Another card may have its own closing, and by now be in the next invoice.
  const card = cycle.cards.find((c) => c.account_id === account.id)
  const id = card ? card.due.slice(0, 7) : cycle.id
  const main = !card || card.closes === cycle.closes
  const from = main ? cycle.from : `${shiftMonth(card.closes.slice(0, 7), -1)}${card.closes.slice(7)}`
  const around = [useTransactions(shiftMonth(id, -1)), useTransactions(id), useTransactions(shiftMonth(id, 1))]
  const waiting = usePending(useMe().data?.id).filter((e) => e.body.account_id === account.id).length
  const failed = around.filter((q) => q.isError && !q.data)
  const looking = around.some((q) => q.isPending)
  const missing = checked === null ? null : checked - cents
  const [before, here, after] = around.map((q) => q.data?.filter((t) => t.account_id === account.id) ?? []) as [Transaction[], Transaction[], Transaction[]]
  const reasons = missing ? explainGap(missing, { before, here, after, from, closes: card?.closes ?? cycle.closes }, now) : []
  return (
    <Dialog title="Conferir a fatura" busy={false} close={close} submit={() => bank && setChecked(bank)}>
      <p>No Comanda, esta fatura soma <b>{money(cents)}</b>.</p>
      <MoneyField label="Total no app do banco" cents={bank} change={(typed) => (setBank(typed), setChecked(null))} focus />
      <div role="status" className="stack">
        {missing === 0 && <p className="in"><b>Bate, centavo por centavo.</b></p>}
        {!!missing && (
          <>
            <p className="late">
              <b>{missing > 0 ? `Faltam ${money(missing)} no Comanda.` : `Há ${money(-missing)} a mais no Comanda.`}</b>
            </p>
            {reasons.length > 0 ? (
              <ul className="rows compact">
                {reasons.map((reason) => <li key={reason} className="line"><span>{reason}</span></li>)}
              </ul>
            ) : failed.length > 0 ? (
              <Failed retry={() => failed.forEach((q) => void q.refetch())} />
            ) : (
              !looking && <p className="soft">
                Nenhum lançamento sozinho explica essa diferença. Importe a fatura deste cartão: o app reconhece o que já está lançado, mostra o que falta e vê quanto veio da fatura anterior.
              </p>
            )}
            {waiting > 0 && <p className="soft">A soma do Comanda inclui {waiting === 1 ? 'uma compra' : `${waiting} compras`} que ainda espera{waiting > 1 && 'm'} conexão.</p>}
          </>
        )}
      </div>
      <button className="btn" disabled={!bank}>Conferir</button>
      {!!missing && <a className="btn quiet" href="#importar">Importar a fatura</a>}
    </Dialog>
  )
}
