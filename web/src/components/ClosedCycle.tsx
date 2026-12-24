import { useState } from 'react'

import type { Goals } from '../api/client'
import { useLeaveWithoutGoal } from '../api/queries'
import { asks, room } from '../lib/goals'
import { money } from '../lib/money'
import { MoveDialog } from './MoveDialog'
import type { ToastMessage } from './Toast'

type Props = { goals: Goals; now: string; notify: (message: ToastMessage) => void }

/** Asks what to do with what was saved when a cycle ends. It never decides by itself. */
export function ClosedCycle({ goals, now, notify }: Props) {
  const [moving, setMoving] = useState<'in' | 'out' | null>(null)
  const leave = useLeaveWithoutGoal()
  const { free_cents: free, closed } = goals
  const dialog = moving && <MoveDialog goals={goals} out={moving === 'out'} now={now} close={() => setMoving(null)} notify={notify} />
  // The form outlives the card, which goes away as soon as the money moves.
  return <>{asks(goals) && card()}{dialog}</>

  function card() {
    if (free < 0) {
      const covered = goals.goals.some((g) => g.saved_cents > 0)
      return (
        <section className="card">
          <div className="head"><h2>Guardado sem meta</h2></div>
          <p className="num">Faltam {money(-free)}</p>
          <p className="soft">
            Você gastou mais do que tinha guardado sem meta. Nenhuma meta foi mexida.
            {!covered && ' O que você guardar nos próximos ciclos cobre isso.'}
          </p>
          {covered && <button className="btn" onClick={() => setMoving('out')}>Escolher de qual meta tirar</button>}
        </section>
      )
    }
    const { save_cents: planned, left_cents: left, cycle } = closed!
    const saved = planned + left
    const canPut = free > 0 && goals.goals.some((g) => room(g) > 0)
    return (
      <section className="card">
        <div className="head"><h2>O ciclo fechou</h2></div>
        <p className="num">{saved < 0 ? `Saíram ${money(-saved)}` : `${money(saved)} guardados`}</p>
        <p className="soft">
          {left > 0 ? `${money(planned)} do plano e ${money(left)} que sobraram.` : left < 0 ? `Eram ${money(planned)}, mas você passou ${money(-left)}.` : 'Tudo o que você planejou.'}
          {saved > 0 && ' Está sem meta até você escolher.'}
        </p>
        {canPut && <button className="btn" onClick={() => setMoving('in')}>Pôr nas metas</button>}
        <button
          className="btn quiet"
          disabled={leave.isPending}
          onClick={() => leave.mutate(cycle, { onError: () => notify({ text: 'Não consegui salvar. Confira a conexão.' }) })}
        >
          {canPut ? 'Deixar sem meta' : 'Entendi'}
        </button>
      </section>
    )
  }
}
