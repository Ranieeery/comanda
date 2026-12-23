import { useEffect, useRef, useState } from 'react'

import { ApiError, type Kind, type NewTransaction, type Transaction } from '../api/client'
import {
  suggest, useAccounts, useCategories, useCreatePlan, useCreateTransaction, useCycle, useDeletePlan, useDeleteTransaction, useUpdateTransaction,
} from '../api/queries'
import { leftAfter } from '../lib/cycle'
import { explain } from '../lib/errors'
import { amount, money, typedCents } from '../lib/money'
import { Dialog, Problem } from './Dialog'
import type { ToastMessage } from './Toast'

type Props = {
  transaction?: Transaction
  now: string
  close: () => void
  saved: (day: string) => void
  notify: (message: ToastMessage) => void
}

const problems = {
  account_id: 'Esta conta foi excluída. Escolha outra.',
  category_id: 'Esta categoria foi excluída. Escolha outra.',
  date: 'Use uma data entre 2000 e 2099.',
  fixed_id: 'Este gasto fixo foi excluído. Escolha outro.',
  description: 'A descrição tem algum caractere inválido.',
  total_cents: 'O valor é pequeno demais para tantas parcelas.',
  404: 'Este lançamento foi excluído em outro aparelho.',
}
const kinds: [Kind, string][] = [['expense', 'Gasto'], ['income', 'Entrada'], ['refund', 'Estorno'], ['transfer', 'Entre contas']]
const places: Record<Kind, string> = { expense: 'Onde foi', income: 'De onde veio', refund: 'De onde veio', transfer: 'Descrição' }

const gone = (error: unknown) => {
  if (!(error instanceof ApiError && error.status === 404)) throw error
}

export function TransactionDialog({ transaction, now, close, saved, notify }: Props) {
  const accounts = useAccounts().data
  const categories = useCategories().data
  const cycle = useCycle(now).data
  // Chosen before sending, so that trying again after a lost answer does not duplicate.
  const [id] = useState(() => transaction?.id ?? crypto.randomUUID())
  const [cents, setCents] = useState(Math.abs(transaction?.amount_cents ?? 0))
  const [kind, setKind] = useState<Kind>(transaction?.kind ?? 'expense')
  const [incoming, setIncoming] = useState((transaction?.amount_cents ?? 0) > 0) // only asked for a transfer
  const [description, setDescription] = useState(transaction?.description ?? '')
  const [chosenAccount, setAccount] = useState(transaction?.account_id)
  const [chosenCategory, setCategory] = useState(transaction?.category_id ?? '')
  const [chosenFixed, setFixed] = useState(transaction?.fixed_id ?? '')
  const [date, setDate] = useState(transaction?.date ?? now)
  const [chosenCount, setCount] = useState(1)
  const [chosenCurrent, setCurrent] = useState(1)
  const [missing, setMissing] = useState('')

  const create = useCreateTransaction()
  const update = useUpdateTransaction()
  const remove = useDeleteTransaction()
  const createPlan = useCreatePlan()
  const removePlan = useDeletePlan()
  const all = [create, update, remove, createPlan, removePlan]
  const busy = all.some((m) => m.isPending)
  const error = all.find((m) => m.error)?.error
  const sent = useRef(new Set<'transaction' | 'plan'>()) // what the service may already have with this ID
  const open = useRef(true)
  // What was chosen by hand is not replaced by a suggestion.
  const touched = useRef(!!transaction)
  const touchedFixed = useRef(!!transaction)
  const latest = useRef('')
  useEffect(() => {
    open.current = true
    return () => void (open.current = false)
  }, [])

  // What was chosen may have been deleted on another device. Until the lists arrive, trust it.
  const account = !accounts || accounts.some((a) => a.id === chosenAccount)
    ? chosenAccount
    : (accounts.find((a) => a.kind === (kind === 'income' ? 'checking' : 'credit_card')) ?? accounts[0])?.id
  const category = !categories || categories.some((c) => c.id === chosenCategory) ? chosenCategory : ''
  const count = kind === 'expense' && !transaction ? chosenCount : 1
  const current = Math.min(chosenCurrent, count)
  const canBeFixed = (kind === 'expense' || kind === 'refund') && count === 1 && !transaction?.installment
  const fixed = canBeFixed ? cycle?.fixed.find((f) => f.id === chosenFixed) : undefined
  const ended = canBeFixed && !fixed && chosenFixed === transaction?.fixed_id && !!chosenFixed // still the one of this transaction
  const closes = cycle?.cards.find((c) => c.account_id === account)?.closes // another card may be in another cycle
  const left = !transaction && kind === 'expense' && cycle && (!closes || closes === cycle.closes) ? leftAfter(cycle, { cents, count, current, date, fixed }) : null

  async function remember() {
    if ((touched.current && touchedFixed.current) || !description.trim() || !date) return
    const asked = (latest.current = `${description} ${date}`)
    const found = await suggest(description, date)
    if (asked !== latest.current) return // the answer to what was typed before
    if (found.category_id && !touched.current) setCategory(found.category_id)
    if (!touchedFixed.current) setFixed(found.fixed_id ?? '') // unlike a category, a wrong one changes the numbers
  }

  async function submit() {
    const wrong = !cents ? 'Digite o valor.' : !description.trim() ? 'Escreva onde foi.' : !date ? 'Escolha a data.' : !account ? 'Escolha a conta.' : ''
    setMissing(wrong)
    if (wrong || busy) return
    const positive = kind === 'transfer' ? incoming : kind !== 'expense'
    const shared = { id, account_id: account!, category_id: kind === 'transfer' ? null : category || null, date, description }
    const fixed_id = fixed?.id ?? (ended ? chosenFixed : null)
    const body: NewTransaction = { ...shared, fixed_id, kind, amount_cents: positive ? cents : -cents }
    all.forEach((m) => m.reset())
    // An attempt that seemed to fail may have been recorded. The service then keeps that first
    // version, so it goes away before the current one is sent.
    try {
      if (transaction) await update.mutateAsync(body)
      else {
        if (sent.current.has('plan')) await removePlan.mutateAsync(id).catch(gone)
        sent.current.delete('plan')
        if (sent.current.has('transaction')) await remove.mutateAsync(id).catch(gone)
        sent.current.delete('transaction')
        sent.current.add(count > 1 ? 'plan' : 'transaction')
        if (count > 1) await createPlan.mutateAsync({ ...shared, total_cents: -cents, count, current })
        else await create.mutateAsync(body)
      }
    } catch {
      if (!open.current) notify({ text: 'O último lançamento pode não ter sido salvo. Confira o extrato.' })
      return // otherwise shown below
    }
    notify({ text: transaction ? 'Alterações salvas' : count > 1 ? 'Compra lançada, com as parcelas futuras' : 'Lançado' })
    if (!open.current) return
    if (date !== transaction?.date) saved(date)
    close()
  }

  async function erase() {
    setMissing('')
    all.forEach((m) => m.reset())
    try {
      await remove.mutateAsync(transaction!.id)
    } catch (reason) {
      if (!(reason instanceof ApiError && reason.status === 404)) return
      return close() // someone else deleted it, so there is nothing to undo here
    }
    // This form is gone by the time of the undo, so mutate would not call its callbacks.
    const { installment, expected: _, ...body } = transaction!
    const undo = () =>
      void create.mutateAsync(body).catch(() => notify({ text: 'Não consegui desfazer.', undo, action: 'Tentar de novo' }))
    notify({ text: 'Lançamento excluído', undo: installment ? undefined : undo }) // it would come back outside its purchase
    if (open.current) close()
  }

  const each = Math.floor(cents / count)
  return (
    <Dialog title={transaction ? 'Editar lançamento' : 'Lançar'} busy={busy} close={close} submit={submit}>
      <label className="amount">
        R${' '}
        <input
          data-focus={transaction ? undefined : ''}
          inputMode="numeric"
          autoComplete="off"
          placeholder="0,00"
          aria-label="Valor em reais"
          value={cents ? amount(cents) : ''}
          onChange={(e) => setCents(typedCents(e.target.value))}
        />
      </label>
      {transaction?.installment && (
        <p className="soft">
          Parcela {transaction.installment.number} de {transaction.installment.count}
          {transaction.expected && ', prevista'}
        </p>
      )}
      {!transaction?.installment && (
        <fieldset className="chips">
          <legend className="sr">Tipo</legend>
          {kinds.map(([value, label]) => (
            <label key={value}>
              <input type="radio" name="kind" checked={kind === value} onChange={() => setKind(value)} />
              {label}
            </label>
          ))}
        </fieldset>
      )}
      {kind === 'transfer' && (
        <fieldset className="chips">
          <legend className="sr">Direção</legend>
          {[false, true].map((value) => (
            <label key={String(value)}>
              <input type="radio" name="incoming" checked={incoming === value} onChange={() => setIncoming(value)} />
              {value ? 'Entrou nesta conta' : 'Saiu desta conta'}
            </label>
          ))}
        </fieldset>
      )}
      <label className="field">
        <span>{places[kind]}</span>
        <input maxLength={200} autoComplete="off" value={description} onChange={(e) => setDescription(e.target.value)} onBlur={() => void remember()} />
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
          <span>{current > 1 ? 'Data desta parcela' : 'Data'}</span>
          <input type="date" min="2000-01-01" max="2099-12-31" value={date} onChange={(e) => setDate(e.target.value)} />
        </label>
      </div>
      {kind === 'expense' && !transaction && (
        <div className="two">
          <label className="field">
            <span>Parcelas</span>
            <select value={count} onChange={(e) => setCount(Number(e.target.value))}>
              <option value={1}>À vista</option>
              {Array.from({ length: 47 }, (_, i) => i + 2).map((n) => (
                <option key={n} value={n}>{n} vezes</option>
              ))}
            </select>
          </label>
          {count > 1 && (
            <label className="field">
              <span>Está em qual</span>
              <select value={current} onChange={(e) => setCurrent(Number(e.target.value))}>
                {Array.from({ length: count }, (_, i) => i + 1).map((n) => (
                  <option key={n} value={n}>{n === 1 ? 'Primeira' : `Parcela ${n}`}</option>
                ))}
              </select>
            </label>
          )}
        </div>
      )}
      {count > 1 && cents > 0 && <p className="soft">O valor é o total da compra. Cada parcela fica em {money(each)}.</p>}
      {kind !== 'transfer' && (
        <label className="field">
          <span>Categoria</span>
          <select
            value={category}
            onChange={(e) => {
              touched.current = true
              setCategory(e.target.value)
            }}
          >
            <option value="">Sem categoria</option>
            {categories?.map((c) => (
              <option key={c.id} value={c.id}>{c.name}</option>
            ))}
          </select>
        </label>
      )}
      {canBeFixed && (ended || (cycle && cycle.fixed.length > 0)) && (
        <label className="field">
          <span>É um gasto fixo?</span>
          <select
            value={fixed || ended ? chosenFixed : ''}
            onChange={(e) => {
              touchedFixed.current = true
              setFixed(e.target.value)
              const category = cycle?.fixed.find((f) => f.id === e.target.value)?.category_id
              if (category && !touched.current) setCategory(category)
            }}
          >
            <option value="">Não</option>
            {ended && <option value={chosenFixed}>Gasto fixo encerrado</option>}
            {cycle?.fixed.map((f) => (
              <option key={f.id} value={f.id}>{f.name}</option>
            ))}
          </select>
        </label>
      )}
      {left !== null && (
        <p className="after">
          <span>Depois desta compra, posso gastar</span>
          <b className={left < 0 ? 'over' : undefined}>{money(left)}</b>
        </p>
      )}
      {(missing || error) && <Problem text={missing || explain(error!, problems)} />}
      <button className="btn" disabled={busy}>{transaction ? 'Salvar alterações' : 'Lançar'}</button>
      {transaction && (
        <button type="button" className="btn quiet" disabled={busy} onClick={erase}>
          Excluir lançamento
        </button>
      )}
    </Dialog>
  )
}
