import { useEffect, useRef, useState } from 'react'

import { ApiError, type Kind, type Transaction } from '../api/client'
import {
  suggest, useAccounts, useCategories, useCycle, useDeleteTransaction, useDeliver, useGoals, usePeople, useRestoreTransaction, useUpdateTransaction,
} from '../api/queries'
import { leftAfter } from '../lib/cycle'
import { explain } from '../lib/errors'
import { amount, money, typedCents } from '../lib/money'
import { mine, onlyKnown, sharedCents, sharesOf, type Split, splitOf, splitProblem } from '../lib/shares'
import { canWait, type Delivery, discard, hold, isRefused, keep, type Pending, settled } from '../offline/outbox'
import { Dialog, Problem } from './Dialog'
import { PersonDialog } from './PersonDialog'
import { withPerson } from './ShareDialog'
import { ShareFields } from './ShareFields'
import type { ToastMessage } from './Toast'

/** Where to start, when the form is opened from a tab or a goal. */
export type Preset = { kind: 'expense' | 'repayment'; cents: number; person?: string; goal?: string }

type Props = {
  transaction?: Transaction
  preset?: Preset
  draft?: Pending // recorded without a connection, and still in this device
  quiet?: boolean // the app is locked: nothing of what was recorded shows, and the purchase waits in this device
  user: string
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
  goal_id: 'Esta meta foi excluída. Escolha outra.',
  person_id: 'Esta comanda foi excluída. Escolha outra.',
  description: 'A descrição tem algum caractere inválido.',
  total_cents: 'O valor é pequeno demais para tantas parcelas.',
  404: 'Este lançamento foi excluído em outro aparelho.',
}
const kinds: [Kind, string][] = [['expense', 'Gasto'], ['income', 'Entrada'], ['refund', 'Estorno'], ['transfer', 'Entre contas'], ['repayment', 'Pagamento de comanda']]
const places: Record<Kind, string> = { expense: 'Onde foi', income: 'De onde veio', refund: 'De onde veio', transfer: 'Descrição', repayment: 'Descrição' }

/** What the form starts with, from something recorded or still waiting. */
function initial(transaction?: Transaction, draft?: Pending) {
  if (transaction) return { ...transaction, count: 1, current: 1 }
  if (!draft) return undefined
  const empty = { fixed_id: null, goal_id: null, person_id: null, category_id: null, shares: [], kind: 'expense' as Kind, count: 1, current: 1 }
  if (draft.kind === 'transaction') return { ...empty, ...draft.body }
  return { ...empty, ...draft.body, amount_cents: draft.body.total_cents }
}

export function TransactionDialog({ transaction, preset, draft, quiet, user, now, close, saved, notify }: Props) {
  const accounts = useAccounts().data
  const categories = useCategories().data
  const cycle = useCycle(now).data
  const people = usePeople(now).data
  const goals = useGoals(now).data?.goals
  const [start] = useState(() => initial(transaction, draft))
  const [cents, setCents] = useState(Math.abs(start?.amount_cents ?? preset?.cents ?? 0))
  const [kind, setKind] = useState<Kind>(start?.kind ?? preset?.kind ?? 'expense')
  const [incoming, setIncoming] = useState((start?.amount_cents ?? 0) > 0) // only asked for a transfer
  // The text made from the name of who paid follows the name.
  const [description, setDescription] = useState(() => {
    const text = start?.description ?? ''
    return people?.some((p) => p.id === start?.person_id && text === `Pagamento de ${p.name}`) ? '' : text
  })
  const [chosenAccount, setAccount] = useState(start?.account_id)
  const [chosenCategory, setCategory] = useState(start?.category_id ?? '')
  const [chosenFixed, setFixed] = useState(start?.fixed_id ?? '')
  const [chosenGoal, setGoal] = useState(start?.goal_id ?? preset?.goal ?? '')
  const [date, setDate] = useState(start?.date ?? now)
  const [chosenCount, setCount] = useState(start?.count ?? 1)
  const [chosenCurrent, setCurrent] = useState(start?.current ?? 1)
  const [chosenSplit, setSplit] = useState<Split>(() =>
    start ? splitOf(start.shares ?? [], Math.abs(start.amount_cents)) : preset?.kind === 'expense' && preset.person ? { mode: 'other', people: [{ id: preset.person }] } : mine)
  const [payer, setPayer] = useState(start?.person_id ?? preset?.person ?? '')
  const [hint, setHint] = useState<string | null>(null) // who was last chosen for this store
  const [addingPerson, setAddingPerson] = useState(false)
  const [missing, setMissing] = useState('')

  const create = useDeliver()
  const update = useUpdateTransaction()
  const remove = useDeleteTransaction()
  const restore = useRestoreTransaction()
  const all = [create, update, remove]
  const busy = all.some((m) => m.isPending)
  const error = all.find((m) => m.error)?.error
  const [firstId] = useState(() => crypto.randomUUID())
  const stored = useRef(draft) // what the outbox has of it
  const attempt = useRef<Delivery | undefined>(draft) // the service may have it already, without this device knowing
  const open = useRef(true)
  // What was chosen by hand is not replaced by a suggestion.
  const touched = useRef(!!start)
  const touchedFixed = useRef(!!start)
  const latest = useRef('')
  useEffect(() => {
    open.current = true
    hold(draft?.body.id)
    return () => {
      open.current = false
      hold()
    }
  }, [draft])

  // What was chosen may have been deleted on another device. Until the lists arrive, trust it.
  const account = !accounts || accounts.some((a) => a.id === chosenAccount)
    ? chosenAccount
    : kind === 'repayment' // on the card, it would pay the invoice
      ? accounts.find((a) => a.kind === 'checking')?.id
      : (accounts.find((a) => a.kind === (kind === 'income' ? 'checking' : 'credit_card')) ?? accounts[0])?.id
  const category = !categories || categories.some((c) => c.id === chosenCategory) ? chosenCategory : ''
  const count = kind === 'expense' && !transaction ? chosenCount : 1
  const current = Math.min(chosenCurrent, count)
  const canUseGoal = !quiet && (kind === 'expense' || kind === 'refund')
  const goal = canUseGoal ? goals?.find((g) => g.id === chosenGoal) : undefined
  // Deleted, but still the one of this transaction. Until the list arrives, trust what was chosen.
  const goalGone = canUseGoal && !goal && !!chosenGoal && (!goals || chosenGoal === start?.goal_id)
  const paidByGoal = !!goal || goalGone
  const canBeFixed = !quiet && !paidByGoal && (kind === 'expense' || kind === 'refund') && count === 1 && !transaction?.installment
  const fixed = canBeFixed ? cycle?.fixed.find((f) => f.id === chosenFixed) : undefined
  const ended = canBeFixed && !fixed && chosenFixed === transaction?.fixed_id && !!chosenFixed // still the one of this transaction
  const split = onlyKnown(chosenSplit, people)
  const canShare = !quiet && (kind === 'expense' || kind === 'refund')
  const shares = canShare ? sharesOf(split, cents) : []
  const hinted = canShare && split.mode === 'mine' ? people?.find((p) => p.id === hint) : undefined
  const from = people?.find((p) => p.id === payer)
  const payerGone = !!people && !from
  const closes = cycle?.cards.find((c) => c.account_id === account)?.closes // another card may be in another cycle
  const left = !quiet && !start && !paidByGoal && kind === 'expense' && cycle && (!closes || closes === cycle.closes) ? leftAfter(cycle, { cents, shared: sharedCents(shares), count, current, date, fixed }) : null

  async function remember() {
    if (start || !description.trim() || !date) return
    const asked = (latest.current = `${description} ${date}`)
    const found = await suggest(description, date)
    if (asked !== latest.current) return // the answer to what was typed before
    setHint(found.person_id)
    if (found.category_id && !touched.current) setCategory(found.category_id)
    if (!touchedFixed.current) setFixed(found.fixed_id ?? '') // unlike a category, a wrong one changes the numbers
  }

  async function submit() {
    const text = description.trim() || (kind === 'repayment' && from ? `Pagamento de ${from.name}` : '')
    const wrong = !cents ? 'Digite o valor.'
      : kind === 'repayment' && (!payer || payerGone) ? 'Escolha de quem é a comanda.'
      : !text ? 'Escreva onde foi.'
      : !date ? 'Escolha a data.'
      : !account ? (kind === 'repayment' ? 'Escolha em que conta o dinheiro entrou. Para criar uma, vá em Ajustes.' : 'Escolha a conta.')
      : canShare ? splitProblem(split, cents) : ''
    setMissing(wrong)
    if (wrong || busy) return
    const positive = kind === 'transfer' ? incoming : kind !== 'expense'
    const shared = { account_id: account!, category_id: kind === 'transfer' || kind === 'repayment' ? null : category || null, date, description: text, shares, goal_id: paidByGoal ? chosenGoal : null }
    const fixed_id = fixed?.id ?? (ended ? chosenFixed : null)
    const body = { ...shared, fixed_id, person_id: kind === 'repayment' ? payer : null, kind, amount_cents: positive ? cents : -cents }
    all.forEach((m) => m.reset())
    let waits = false
    try {
      if (transaction) await update.mutateAsync({ id: transaction.id, ...body })
      else {
        const plan = { ...shared, total_cents: -cents, count, current }
        const [id, removes] = identify(count > 1 ? 'plan' : 'transaction', count > 1 ? plan : body)
        const next: Delivery = count > 1 ? { kind: 'plan', body: { id, ...plan }, removes } : { kind: 'transaction', body: { id, ...body }, removes }
        attempt.current = next
        try {
          await create.mutateAsync({ entry: next, again: !!draft })
          if (stored.current) settled(stored.current)
        } catch (reason) {
          waits = canWait(reason) // it goes when there is a connection
          if (waits || draft) { // the version before may be gone by now
            const version = { ...next, user, refused: isRefused(reason) }
            keep(version, stored.current)
            stored.current = version
            if (open.current) hold(version.body.id) // the lock of the app may have closed the form
          }
          if (!waits) throw reason
        }
      }
    } catch {
      if (!open.current) notify({ text: 'O último lançamento pode não ter sido salvo. Confira o extrato.' })
      return // otherwise shown below
    }
    notify({ text: waits ? (quiet ? 'Guardado. Vai ser enviado quando você desbloquear.' : 'Sem conexão. Guardado neste aparelho.') : transaction ? 'Alterações salvas' : count > 1 ? 'Compra lançada, com as parcelas futuras' : 'Lançado' })
    if (!open.current) return
    if (date !== transaction?.date && !waits) saved(date)
    close()
  }

  /** The same content goes with the same ID, so that repeating it does not duplicate. Another
   * one goes with a new ID, after removing what the attempt before may have left. */
  function identify(kind: Delivery['kind'], content: object): [string, Delivery['removes']] {
    const before = attempt.current
    if (!before) return [firstId, []]
    const { id, ...sent } = before.body
    const plain = (value: object) => JSON.stringify(Object.entries(value).sort(([a], [b]) => (a < b ? -1 : 1)))
    if (before.kind === kind && plain(sent) === plain(content)) return [id, before.removes]
    return [crypto.randomUUID(), [...before.removes, { kind: before.kind, id }]]
  }

  async function erase() {
    setMissing('')
    if (stored.current) {
      discard(stored.current)
      notify({ text: 'Lançamento excluído' })
      return close()
    }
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
      void restore.mutateAsync(body).catch(() => notify({ text: 'Não consegui desfazer.', undo, action: 'Tentar de novo' }))
    notify({ text: 'Lançamento excluído', undo: installment ? undefined : undo }) // it would come back outside its purchase
    if (open.current) close()
  }

  const each = Math.floor(cents / count)
  const options = kinds.filter(([value]) => value !== 'repayment' || kind === 'repayment' || (!quiet && !!people?.length))
  return (
    <>
    <Dialog title={start ? 'Editar lançamento' : 'Lançar'} busy={busy} close={close} submit={submit}>
      <label className="amount">
        R${' '}
        <input
          data-focus={start ? undefined : ''}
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
          {options.map(([value, label]) => (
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
      {kind === 'repayment' && (
        <label className="field">
          <span>De quem</span>
          <select value={from ? payer : ''} onChange={(e) => setPayer(e.target.value)}>
            {!from && <option value="">Escolha</option>}
            {people?.map((p) => (
              <option key={p.id} value={p.id}>{p.name}{p.closed && ' (fechada)'}</option>
            ))}
          </select>
        </label>
      )}
      <label className="field">
        <span>{places[kind]}</span>
        <input placeholder={kind === 'repayment' && from ? `Pagamento de ${from.name}` : undefined} maxLength={200} autoComplete="off" value={description} onChange={(e) => setDescription(e.target.value)} onBlur={() => void remember()} />
      </label>
      <div className="two">
        <label className="field">
          <span>Conta</span>
          <select value={account ?? ''} onChange={(e) => setAccount(e.target.value)}>
            {!account && <option value="">Escolha</option>}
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
      {canShare && <ShareFields split={split} change={setSplit} cents={cents} now={now} addPerson={() => setAddingPerson(true)} />}
      {hinted && (
        <button type="button" className="link hint" onClick={() => setSplit({ mode: 'other', people: [{ id: hinted.id }] })}>
          Da última vez foi para a comanda de {hinted.name}. Pôr de novo?
        </button>
      )}
      {transaction?.installment && split.mode !== 'mine' && <p className="soft">As parcelas previstas seguem a mesma divisão.</p>}
      {kind !== 'transfer' && kind !== 'repayment' && (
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
      {canUseGoal && (goalGone || !!goals?.length) && (
        <label className="field">
          <span>{kind === 'refund' ? 'Volta para uma meta?' : 'Pagar com uma meta?'}</span>
          <select value={paidByGoal ? chosenGoal : ''} onChange={(e) => setGoal(e.target.value)}>
            <option value="">Não</option>
            {goalGone && <option value={chosenGoal}>{goals ? 'Meta excluída' : 'Meta'}</option>}
            {goals?.map((g) => (
              <option key={g.id} value={g.id}>{g.name}</option>
            ))}
          </select>
        </label>
      )}
      {goal && !start && kind === 'expense' && cents > 0 && (
        <p className="after">
          <span>Depois desta compra, a meta fica com</span>
          <b className={goal.saved_cents < cents - sharedCents(shares) ? 'over' : undefined}>{money(goal.saved_cents - cents + sharedCents(shares))}</b>
        </p>
      )}
      {goal && <p className="soft">{count > 1 || transaction?.installment ? 'A meta paga a compra inteira.' : 'O dinheiro sai da meta.'} O que você pode gastar não muda.</p>}
      {left !== null && (
        <p className="after">
          <span>Depois desta compra, posso gastar</span>
          <b className={left < 0 ? 'over' : undefined}>{money(left)}</b>
        </p>
      )}
      {(missing || error) && <Problem text={missing || explain(error!, problems)} />}
      <button className="btn" disabled={busy}>{start ? 'Salvar alterações' : 'Lançar'}</button>
      {start && (
        <button type="button" className="btn quiet" disabled={busy} onClick={erase}>
          Excluir lançamento
        </button>
      )}
    </Dialog>
    {addingPerson && (
      <PersonDialog now={now} close={() => setAddingPerson(false)} saved={(person) => setSplit((s) => withPerson(s, person))} notify={notify} />
    )}
    </>
  )
}
