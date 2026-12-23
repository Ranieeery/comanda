import { useEffect, useRef, useState } from 'react'

import { ApiError, type Transaction } from '../api/client'
import { useAccounts, useCategories, useCreateTransaction, useDeleteTransaction, useUpdateTransaction } from '../api/queries'
import { amount, typedCents } from '../lib/money'
import { Dialog, Problem } from './Dialog'
import type { ToastMessage } from './Toast'

type Props = {
  transaction?: Transaction
  now: string
  close: () => void
  saved: (day: string) => void
  notify: (message: ToastMessage) => void
}

const problems: Record<string, string> = {
  account_id: 'Esta conta foi excluída. Escolha outra.',
  category_id: 'Esta categoria foi excluída. Escolha outra.',
  date: 'Use uma data entre 2000 e 2099.',
  description: 'A descrição tem algum caractere inválido.',
}

function explain(error: Error) {
  if (!(error instanceof ApiError)) return 'Algo deu errado. Tente de novo.'
  if (error.status === 0) return 'Sem conexão com o servidor. Nada foi perdido, tente de novo.'
  if (error.status === 404) return 'Este lançamento foi excluído em outro aparelho.'
  if (error.status >= 500) return 'O servidor teve um problema. Tente de novo.'
  return Object.keys(error.fields).map((field) => problems[field])[0] ?? 'O servidor não aceitou. Tente de novo.'
}

export function TransactionDialog({ transaction, now, close, saved, notify }: Props) {
  const accounts = useAccounts().data
  const categories = useCategories().data
  // Chosen before sending, so that trying again after a lost answer does not duplicate.
  const [id] = useState(() => transaction?.id ?? crypto.randomUUID())
  const [cents, setCents] = useState(Math.abs(transaction?.amount_cents ?? 0))
  const [incoming, setIncoming] = useState((transaction?.amount_cents ?? 0) > 0)
  const [description, setDescription] = useState(transaction?.description ?? '')
  const [chosenAccount, setAccount] = useState(transaction?.account_id)
  const [chosenCategory, setCategory] = useState(transaction?.category_id ?? '')
  const [date, setDate] = useState(transaction?.date ?? now)
  const [missing, setMissing] = useState('')

  const create = useCreateTransaction()
  const update = useUpdateTransaction()
  const remove = useDeleteTransaction()
  const busy = create.isPending || update.isPending || remove.isPending
  const error = create.error ?? update.error ?? remove.error
  const sent = useRef(false)
  const open = useRef(true)
  useEffect(() => {
    open.current = true
    return () => void (open.current = false)
  }, [])

  // What was chosen may have been deleted on another device. Until the lists arrive, trust it.
  const account = !accounts || accounts.some((a) => a.id === chosenAccount)
    ? chosenAccount
    : (accounts.find((a) => a.kind === 'credit_card') ?? accounts[0])?.id
  const category = !categories || categories.some((c) => c.id === chosenCategory) ? chosenCategory : ''

  async function submit() {
    const wrong = !cents ? 'Digite o valor.' : !description.trim() ? 'Escreva onde foi.' : !date ? 'Escolha a data.' : !account ? 'Escolha a conta.' : ''
    setMissing(wrong)
    if (wrong || busy) return
    const body: Transaction = {
      id, account_id: account!, category_id: category || null, date, description, amount_cents: incoming ? cents : -cents,
    }
    ;[create, update, remove].forEach((m) => m.reset())
    // An attempt that seemed to fail may have been recorded. The service then keeps that first
    // version, so whatever was changed since has to be sent as an edit.
    const again = sent.current
    sent.current = true
    try {
      if (!transaction) await create.mutateAsync(body)
      if (transaction || again) await update.mutateAsync(body)
    } catch {
      if (!open.current) notify({ text: 'O último lançamento pode não ter sido salvo. Confira o extrato.' })
      return // otherwise shown below
    }
    notify({ text: transaction ? 'Alterações salvas' : 'Lançado' })
    if (!open.current) return
    saved(date)
    close()
  }

  async function erase() {
    setMissing('')
    ;[create, update, remove].forEach((m) => m.reset())
    try {
      await remove.mutateAsync(transaction!.id)
    } catch (reason) {
      if (!(reason instanceof ApiError && reason.status === 404)) return
      return close() // someone else deleted it, so there is nothing to undo here
    }
    // This form is gone by the time of the undo, so mutate would not call its callbacks.
    const undo = () =>
      void create.mutateAsync(transaction!).catch(() => notify({ text: 'Não consegui desfazer.', undo, action: 'Tentar de novo' }))
    notify({ text: 'Lançamento excluído', undo })
    if (open.current) close()
  }

  return (
    <Dialog title={transaction ? 'Editar lançamento' : 'Lançar'} busy={busy} close={close} submit={submit}>
      <label className="amount">
        R${' '}
        <input
          data-focus={transaction ? undefined : ""}
          inputMode="numeric"
          autoComplete="off"
          placeholder="0,00"
          aria-label="Valor em reais"
          value={cents ? amount(cents) : ''}
          onChange={(e) => setCents(typedCents(e.target.value))}
        />
      </label>
      <fieldset className="chips">
        <legend className="sr">Tipo</legend>
        {[false, true].map((value) => (
          <label key={String(value)}>
            <input type="radio" name="kind" checked={incoming === value} onChange={() => setIncoming(value)} />
            {value ? 'Entrada' : 'Gasto'}
          </label>
        ))}
      </fieldset>
      <label className="field">
        <span>{incoming ? 'De onde veio' : 'Onde foi'}</span>
        <input maxLength={200} autoComplete="off" value={description} onChange={(e) => setDescription(e.target.value)} />
      </label>
      <div className="two">
        <label className="field">
          <span>Conta</span>
          <select value={account} onChange={(e) => setAccount(e.target.value)}>
            {accounts?.map((a) => (
              <option key={a.id} value={a.id}>{a.name}</option>
            ))}
          </select>
        </label>
        <label className="field">
          <span>Data</span>
          <input type="date" min="2000-01-01" max="2099-12-31" value={date} onChange={(e) => setDate(e.target.value)} />
        </label>
      </div>
      <label className="field">
        <span>Categoria</span>
        <select value={category} onChange={(e) => setCategory(e.target.value)}>
          <option value="">Sem categoria</option>
          {categories?.map((c) => (
            <option key={c.id} value={c.id}>{c.name}</option>
          ))}
        </select>
      </label>
      {(missing || error) && <Problem text={missing || explain(error!)} />}
      <button className="btn" disabled={busy}>{transaction ? 'Salvar alterações' : 'Lançar'}</button>
      {transaction && (
        <button type="button" className="btn quiet" disabled={busy} onClick={erase}>
          Excluir lançamento
        </button>
      )}
    </Dialog>
  )
}
