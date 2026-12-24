import { useRef, useState } from 'react'

import type { Goal, Goals } from '../api/client'
import { useMoveGoals } from '../api/queries'
import { explain } from '../lib/errors'
import { planOf, room } from '../lib/goals'
import { money } from '../lib/money'
import { Dialog, Problem } from './Dialog'
import { Tile } from './icons'
import { MoneyField } from './MoneyField'
import type { ToastMessage } from './Toast'

type Props = { goals: Goals; out?: boolean; only?: Goal; now: string; close: () => void; notify: (message: ToastMessage) => void }

const problems = { 409: 'Os valores mudaram desde que você abriu esta tela. Confira de novo.', goal_id: 'Uma destas metas foi excluída.' }

/** Puts money in the goals, or takes it back. Nothing moves before the confirmation. */
export function MoveDialog({ goals, out = false, only, now, close, notify }: Props) {
  const [typed, setTyped] = useState<Record<string, number>>({})
  const [missing, setMissing] = useState('')
  const move = useMoveGoals()
  const attempt = useRef({ content: '', id: '' })
  const most = (g: Goal) => (out ? g.saved_cents : room(g))
  const list = goals.goals.filter((g) => (!only || g.id === only.id) && most(g) > 0)
  const total = list.reduce((sum, g) => sum + (typed[g.id] ?? 0), 0)
  const rest = goals.free_cents + (out ? total : -total)

  async function submit() {
    const over = list.find((g) => (typed[g.id] ?? 0) > most(g))
    const wrong = !total ? (list.length > 1 ? 'Digite um valor em pelo menos uma meta.' : 'Digite o valor.')
      : over ? `${over.name}: o máximo é ${money(most(over))}.`
      : !out && rest < 0 ? `Passa em ${money(-rest)} do que está sem meta.` : ''
    setMissing(wrong)
    if (wrong || move.isPending) return
    const moves = list.filter((g) => typed[g.id]).map((g) => ({ goal_id: g.id, amount_cents: out ? -typed[g.id]! : typed[g.id]! }))
    // The same values go with the same ID, so that trying again does not move twice.
    const content = JSON.stringify(moves)
    if (attempt.current.content !== content) attempt.current = { content, id: crypto.randomUUID() }
    try {
      await move.mutateAsync({ id: attempt.current.id, today: now, moves })
    } catch {
      return // shown below
    }
    notify({ text: !out ? `${money(total)} ${moves.length > 1 ? 'nas metas' : 'na meta'}` : rest < 0 ? `${money(total)} saíram` : `${money(total)} de volta para sem meta` })
    close()
  }

  return (
    <Dialog title={only ? (out ? 'Devolver para sem meta' : 'Pôr dinheiro') : out ? 'Tirar das metas' : 'Pôr nas metas'} busy={move.isPending} close={close} submit={() => void submit()}>
      <p>{goals.free_cents < 0 ? `Faltam ${money(-goals.free_cents)}.` : `Você tem ${money(goals.free_cents)} sem meta.`}</p>
      {list.map((g, i) => {
        const next = out ? 0 : planOf(g, goals)?.next ?? 0
        const fill = Math.min(next, goals.free_cents)
        const change = (cents: number) => setTyped({ ...typed, [g.id]: cents })
        return (
          <div key={g.id} className="part">
            <Tile category={g.icon} />
            <MoneyField label={g.name} cents={typed[g.id] ?? 0} change={change} focus={i === 0} />
            {fill > 0 && fill === next ? (
              <button type="button" className="link" onClick={() => change(fill)}>
                Pôr {money(fill)} para o prazo<span className="sr"> de {g.name}</span>
              </button>
            ) : (
              <small>{out ? 'Tem' : 'Faltam'} {money(most(g))}</small>
            )}
          </div>
        )
      })}
      <p className="pair" aria-live="polite"><span>{rest < 0 && out ? 'Ainda faltam' : 'Fica sem meta'}</span><b>{money(rest < 0 && out ? -rest : rest)}</b></p>
      {(missing || move.error) && <Problem text={missing || explain(move.error!, problems)} />}
      <button className="btn" disabled={move.isPending}>Confirmar</button>
    </Dialog>
  )
}
