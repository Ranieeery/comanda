import { useRef, useState } from 'react'

import { ApiError, type Goal, type Goals } from '../api/client'
import { useCreateGoal, useDeleteGoal, useUpdateGoal } from '../api/queries'
import { cycleMonth } from '../lib/cycle'
import { monthName, shiftMonth } from '../lib/dates'
import { explain } from '../lib/errors'
import { cyclesUntil, perCycle } from '../lib/goals'
import { money } from '../lib/money'
import { Dialog, Problem } from './Dialog'
import { IconField } from './IconField'
import { MoneyField } from './MoneyField'
import type { ToastMessage } from './Toast'

type Props = { goals: Goals; goal?: Goal; now: string; close: () => void; saved?: (id: string) => void; notify: (message: ToastMessage) => void }

const problems = { name: 'O nome tem algum caractere inválido.', 404: 'Esta meta foi excluída em outro aparelho.' }

/** Creates, changes or deletes a goal. None of them moves money without saying so. */
export function GoalDialog({ goals, goal, now, close, saved, notify }: Props) {
  const [id] = useState(() => goal?.id ?? crypto.randomUUID())
  const [name, setName] = useState(goal?.name ?? '')
  const [icon, setIcon] = useState<Goal['icon']>(goal?.icon ?? 'money')
  const [target, setTarget] = useState(goal?.target_cents ?? 0)
  const [start, setStart] = useState(goal?.start_cents ?? 0)
  const [due, setDue] = useState(goal?.due ?? '')
  const [missing, setMissing] = useState('')
  const [confirming, setConfirming] = useState(false)
  const sent = useRef(!!goal) // the service may already have it with this ID
  const create = useCreateGoal()
  const update = useUpdateGoal()
  const remove = useDeleteGoal()
  const all = [create, update, remove]
  const busy = all.some((m) => m.isPending)
  const error = all.find((m) => m.error)?.error

  const first = cycleMonth(goals.cycle, goals.by_card)
  const months = Array.from({ length: 60 }, (_, i) => shiftMonth(first, i))
  if (goal?.due && !months.includes(goal.due)) months.unshift(goal.due)
  // Without what this goal already received, because the person is choosing where it starts.
  const need = Math.max(target - start - (goal ? goal.saved_cents + goal.used_cents - goal.start_cents : 0), 0)

  async function submit() {
    const wrong = !name.trim() ? 'Dê um nome para a meta.' : !target ? 'Digite quanto custa.' : ''
    setMissing(wrong)
    if (wrong || busy) return
    const body = { id, name, icon, target_cents: target, due: due || null, start_cents: start }
    all.forEach((m) => m.reset())
    try {
      if (!sent.current) {
        sent.current = true
        await create.mutateAsync(body)
      } else {
        await update.mutateAsync(body).catch((reason: unknown) => {
          // The first attempt never arrived.
          if (!goal && reason instanceof ApiError && reason.status === 404) return create.mutateAsync(body)
          throw reason
        })
      }
    } catch {
      return // shown below
    }
    notify({ text: goal ? 'Alterações salvas' : 'Meta criada' })
    close()
    saved?.(id)
  }

  async function erase() {
    setMissing('')
    if (!confirming) return setConfirming(true)
    all.forEach((m) => m.reset())
    try {
      await remove.mutateAsync(id)
    } catch (reason) {
      if (!(reason instanceof ApiError && reason.status === 404)) return
    }
    notify({ text: 'Meta excluída' })
    location.hash = 'metas'
    close()
  }

  return (
    <Dialog title={goal ? 'Editar meta' : 'Criar uma meta'} busy={busy} close={close} submit={() => void submit()}>
      <label className="field">
        <span>Nome</span>
        <input data-focus={goal ? undefined : ''} maxLength={60} autoComplete="off" value={name} onChange={(e) => setName(e.target.value)} />
      </label>
      <div className="two">
        <MoneyField label="Quanto custa" cents={target} change={setTarget} />
        <MoneyField label={goal ? 'Tinha no começo' : 'Já tenho'} cents={start} change={setStart} />
      </div>
      <label className="field">
        <span>Até quando</span>
        <select value={due} onChange={(e) => setDue(e.target.value)}>
          <option value="">Sem prazo</option>
          {months.map((m) => (
            <option key={m} value={m}>{monthName(m, now)}</option>
          ))}
        </select>
      </label>
      <IconField icon={icon} change={setIcon} />
      <p className="soft">
        {due && need > 0 && cyclesUntil(due, goals) > 0
          ? `Para chegar em ${monthName(due, now)}, são ${money(perCycle(need, cyclesUntil(due, goals)))} por ciclo. É só uma referência: quem põe o dinheiro é você.`
          : 'A meta não separa nenhum dinheiro sozinha. Você põe quando quiser.'}
      </p>
      {(missing || error) && <Problem text={missing || explain(error!, problems)} />}
      <button className="btn" disabled={busy}>{goal ? 'Salvar alterações' : 'Criar meta'}</button>
      {goal && (
        <>
          {confirming && (
            <p className="soft">
              {goal.saved_cents > 0 ? `${money(goal.saved_cents)} voltam para sem meta.` : 'Ela não tem dinheiro guardado.'} O extrato e o que você pode gastar não mudam.
            </p>
          )}
          <button type="button" className="btn quiet" disabled={busy} onClick={() => void erase()}>
            {confirming ? 'Excluir mesmo assim' : 'Excluir meta'}
          </button>
        </>
      )}
    </Dialog>
  )
}
