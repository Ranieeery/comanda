import { useRef, useState } from 'react'

import { ApiError, type Cycle, type Fixed } from '../api/client'
import { useAccounts, useCategories, useCreateFixed, useEndFixed, useUpdateFixed } from '../api/queries'
import { explain } from '../lib/errors'
import { Dialog, Problem } from './Dialog'
import { MoneyField } from './MoneyField'
import type { ToastMessage } from './Toast'

type Props = { cycle: Cycle; fixed?: Fixed; close: () => void; notify: (message: ToastMessage) => void }

const problems = {
  account_id: 'Esta conta foi excluída. Escolha outra.',
  category_id: 'Esta categoria foi excluída. Escolha outra.',
  name: 'O nome tem algum caractere inválido.',
  404: 'Este gasto fixo foi excluído em outro aparelho.',
}

/** Adds, changes or ends an expense that repeats every cycle. */
export function FixedDialog({ cycle, fixed, close, notify }: Props) {
  const accounts = useAccounts().data
  const categories = useCategories().data
  const [id] = useState(() => fixed?.id ?? crypto.randomUUID())
  const [name, setName] = useState(fixed?.name ?? '')
  const [cents, setCents] = useState(fixed?.amount_cents ?? 0)
  const [estimated, setEstimated] = useState(fixed?.estimated ?? false)
  const [day, setDay] = useState(fixed?.day ?? 5)
  const [chosenAccount, setAccount] = useState(fixed?.account_id ?? undefined)
  const [chosenCategory, setCategory] = useState(fixed?.category_id ?? '')
  const [missing, setMissing] = useState('')
  const [confirming, setConfirming] = useState(false)
  const sent = useRef(!!fixed) // the service may already have it with this ID

  const create = useCreateFixed()
  const update = useUpdateFixed()
  const end = useEndFixed()
  const all = [create, update, end]
  const busy = all.some((m) => m.isPending)
  const error = all.find((m) => m.error)?.error

  // What was chosen may have been deleted on another device. Until the lists arrive, trust it.
  const account = !accounts || accounts.some((a) => a.id === chosenAccount) ? chosenAccount : (accounts.find((a) => a.kind === 'checking') ?? accounts[0])?.id
  const category = !categories || categories.some((c) => c.id === chosenCategory) ? chosenCategory : ''

  async function submit() {
    const wrong = !name.trim() ? 'Escreva o nome.' : !cents ? 'Digite o valor.' : !account ? 'Adicione uma conta em Ajustes primeiro.' : ''
    setMissing(wrong)
    if (wrong || busy) return
    const body = { id, name, amount_cents: cents, estimated, day, account_id: account!, category_id: category || null, from: cycle.id }
    all.forEach((m) => m.reset())
    try {
      if (!sent.current) {
        sent.current = true
        await create.mutateAsync(body)
      } else {
        await update.mutateAsync(body).catch((reason: unknown) => {
          // The first attempt never arrived.
          if (!fixed && reason instanceof ApiError && reason.status === 404) return create.mutateAsync(body)
          throw reason
        })
      }
    } catch {
      return // shown below
    }
    close()
  }

  async function finish() {
    setMissing('')
    if (!confirming) return setConfirming(true)
    all.forEach((m) => m.reset())
    try {
      await end.mutateAsync({ id, from: cycle.id })
    } catch (reason) {
      if (!(reason instanceof ApiError && reason.status === 404)) return
    }
    notify({ text: 'Gasto fixo encerrado' })
    close()
  }

  return (
    <Dialog title={fixed ? 'Editar gasto fixo' : 'Adicionar gasto fixo'} busy={busy} close={close} submit={() => void submit()}>
      <label className="field">
        <span>Nome</span>
        <input data-focus={fixed ? undefined : ''} maxLength={60} autoComplete="off" value={name} onChange={(e) => setName(e.target.value)} />
      </label>
      <fieldset className="chips">
        <legend className="sr">O valor muda</legend>
        {[false, true].map((value) => (
          <label key={String(value)}>
            <input type="radio" name="estimated" checked={estimated === value} onChange={() => setEstimated(value)} />
            {value ? 'Valor estimado' : 'Valor certo'}
          </label>
        ))}
      </fieldset>
      <div className="two">
        <MoneyField label={estimated ? 'Quanto costuma ser' : 'Valor'} cents={cents} change={setCents} />
        <label className="field">
          <span>Dia do mês</span>
          <select value={day} onChange={(e) => setDay(Number(e.target.value))}>
            {Array.from({ length: 31 }, (_, i) => i + 1).map((n) => (
              <option key={n}>{n}</option>
            ))}
          </select>
        </label>
      </div>
      <div className="two">
        <label className="field">
          <span>Pago com</span>
          <select value={account} onChange={(e) => setAccount(e.target.value)}>
            {accounts?.map((a) => (
              <option key={a.id} value={a.id}>{a.name}</option>
            ))}
          </select>
        </label>
        <label className="field">
          <span>Categoria</span>
          <select value={category} onChange={(e) => setCategory(e.target.value)}>
            <option value="">Sem categoria</option>
            {categories?.map((c) => (
              <option key={c.id} value={c.id}>{c.name}</option>
            ))}
          </select>
        </label>
      </div>
      <p className="soft">
        {estimated ? 'A estimativa conta até o gasto de verdade ser lançado.' : 'O valor já conta, mesmo antes de ser pago.'} Vale deste ciclo em diante.
      </p>
      {(missing || error) && <Problem text={missing || explain(error!, problems)} />}
      <button className="btn" disabled={busy}>{fixed ? 'Salvar alterações' : 'Adicionar'}</button>
      {fixed && (
        <>
          {confirming && <p className="soft">Ele deixa de contar deste ciclo em diante. Os ciclos anteriores não mudam.</p>}
          <button type="button" className="btn quiet" disabled={busy} onClick={() => void finish()}>
            {confirming ? 'Encerrar mesmo assim' : 'Encerrar gasto fixo'}
          </button>
        </>
      )}
    </Dialog>
  )
}
