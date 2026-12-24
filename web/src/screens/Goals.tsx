import { useState } from 'react'

import { type Goal, type Goals as All } from '../api/client'
import { useGoals } from '../api/queries'
import { Back } from '../components/Back'
import { ClosedCycle } from '../components/ClosedCycle'
import { Failed } from '../components/Failed'
import { GoalChart } from '../components/GoalChart'
import { GoalDialog } from '../components/GoalDialog'
import { GoalRows } from '../components/GoalRows'
import { Icon } from '../components/icons'
import { MoveDialog } from '../components/MoveDialog'
import type { ToastMessage } from '../components/Toast'
import type { Preset } from '../components/TransactionDialog'
import { cycleMonth } from '../lib/cycle'
import { monthName, shortDay } from '../lib/dates'
import { asks, lacking, percent, planOf, room, savedIn } from '../lib/goals'
import { listed, money } from '../lib/money'

type Props = { now: string; notify: (message: ToastMessage) => void }

/** What the person is saving for, and what was saved without a goal. */
export function Goals({ now, notify }: Props) {
  const query = useGoals(now)
  const goals = query.data
  const [open, setOpen] = useState<'new' | 'in' | null>(null)
  return (
    <>
      <Back title="Metas" />
      <div className="page">
        {query.isError && !goals && <Failed retry={query.refetch} />}
        {query.isPending && <p className="empty soft" role="status">Carregando</p>}
        {goals && !goals.goals.length && (
          <div className="empty">
            <p>Juntando para alguma coisa? Crie uma meta, e no fim de cada ciclo você escolhe quanto do que guardou vai para ela.</p>
            <button className="btn" onClick={() => setOpen('new')}>Criar uma meta</button>
          </div>
        )}
        {goals && goals.goals.length > 0 && (
          <>
            <ClosedCycle goals={goals} now={now} notify={notify} />
            <section className="card">
              <div className="head"><h2>Guardado até agora</h2></div>
              <p className="num">{money(savedIn(goals))}</p>
              <GoalRows goals={goals.goals} details={(g) => <Details goal={g} goals={goals} now={now} />} />
              <button className="btn quiet" onClick={() => setOpen('new')}>Criar uma meta</button>
            </section>
            {!asks(goals) && (
              <section className="card">
                <div className="head"><h2>Sem meta</h2></div>
                <p className="num">{money(goals.free_cents)}</p>
                <p className="soft">O que você guarda em cada ciclo chega aqui, com a sobra. Só vai para uma meta quando você confirma.</p>
                {goals.free_cents > 0 && goals.goals.some((g) => room(g) > 0) && <button className="btn" onClick={() => setOpen('in')}>Pôr nas metas</button>}
              </section>
            )}
          </>
        )}
      </div>
      {goals && open === 'new' && <GoalDialog goals={goals} now={now} close={() => setOpen(null)} saved={(id) => (location.hash = `meta/${id}`)} notify={notify} />}
      {goals && open === 'in' && <MoveDialog goals={goals} now={now} close={() => setOpen(null)} notify={notify} />}
    </>
  )
}

function Details({ goal, goals, now }: { goal: Goal; goals: All; now: string }) {
  const lack = lacking(goal)
  return (
    <>
      <small>{lack ? `Faltam ${money(lack)}` : 'Pronta para usar'}</small>
      <span className="pair">
        <small>{goal.due ? `Até ${monthName(goal.due, now)}` : 'Sem prazo'}</small>
        <State goal={goal} goals={goals} />
      </span>
    </>
  )
}

function State({ goal, goals }: { goal: Goal; goals: All }) {
  const plan = planOf(goal, goals)
  const [text, tone] = !lacking(goal) ? ['Completa', 'good'] : plan?.late ? ['Prazo passou', 'same'] : plan && !plan.next ? ['No ritmo do prazo', 'good'] : []
  if (!text) return null
  return (
    <span className={`trend ${tone}`}>
      {tone === 'good' && <Icon name="check" size={14} />}
      {text}
    </span>
  )
}

/** One goal: how far it is, what was put in it and what it paid. */
export function GoalScreen({ id, now, notify, spend }: Props & { id: string; spend: (preset: Preset) => void }) {
  const query = useGoals(now)
  const goals = query.data
  const goal = goals?.goals.find((g) => g.id === id)
  const [open, setOpen] = useState<'edit' | 'in' | 'out' | null>(null)
  const close = () => setOpen(null)
  return (
    <>
      <Back title={goal?.name ?? 'Meta'} to="metas">
        {goal && <button className="link" onClick={() => setOpen('edit')}>Editar</button>}
      </Back>
      <div className="page">
        {query.isError && !goals && <Failed retry={query.refetch} />}
        {query.isPending && <p className="empty soft" role="status">Carregando</p>}
        {goals && !goal && !query.isFetching && <p className="empty">Esta meta não existe mais.</p>}
        {goals && goal && (
          <>
            <section className="card">
              <div className="head wrap">
                <p className="num">{money(goal.saved_cents)}</p>
                <State goal={goal} goals={goals} />
              </div>
              <p className="soft">
                {goal.saved_cents < 0 ? 'Ela pagou mais do que tinha. ' : goal.used_cents > 0 ? `Guardados, e mais ${money(goal.used_cents)} já usados. ` : 'Guardados. '}
                {lacking(goal) ? `Faltam ${money(lacking(goal))} para ${money(goal.target_cents)}.` : `A meta de ${money(goal.target_cents)} está completa.`}
                <span className="sr"> {percent(goal)}% do caminho.</span>
              </p>
              <GoalChart goal={goal} goals={goals} now={now} />
              <Pace goal={goal} goals={goals} now={now} />
            </section>
            <div className="two">
              {room(goal) > 0 && <button className="btn" disabled={goals.free_cents <= 0} onClick={() => setOpen('in')}>Pôr dinheiro</button>}
              <button className="btn quiet" onClick={() => spend({ kind: 'expense', cents: 0, goal: id })}>Usar</button>
            </div>
            {room(goal) > 0 && goals.free_cents <= 0 && <p className="soft">Não há dinheiro sem meta agora. O que você guardar neste ciclo chega quando ele fechar.</p>}
            <History goal={goal} goals={goals} now={now} />
            {goal.saved_cents > 0 && (
              <section className="card tight">
                <button className="row" onClick={() => setOpen('out')}><b>Devolver para sem meta</b></button>
              </section>
            )}
            {open === 'edit' && <GoalDialog goals={goals} goal={goal} now={now} close={close} notify={notify} />}
            {(open === 'in' || open === 'out') && <MoveDialog goals={goals} only={goal} out={open === 'out'} now={now} close={close} notify={notify} />}
          </>
        )}
      </div>
    </>
  )
}

function Pace({ goal, goals, now }: { goal: Goal; goals: All; now: string }) {
  const plan = planOf(goal, goals)
  if (!plan || plan.late) return null
  return (
    <p className="tip">
      Para chegar em {monthName(goal.due!, now)}, são {money(plan.each)} por ciclo.{' '}
      {!plan.next ? 'Neste você já pôs.' : plan.put > 0 ? `Faltam ${money(plan.next)} neste.` : 'Neste você ainda não pôs nada.'}
    </p>
  )
}

function History({ goal, goals, now }: { goal: Goal; goals: All; now: string }) {
  const put = goal.cycles.filter((c) => c.amount_cents !== 0).toReversed()
  const empty = !goal.uses.length && !put.length && !goal.start_cents
  return (
    <section className="card">
      <div className="head"><h2>O que entrou e saiu</h2></div>
      {empty && <p className="soft">Nada ainda.</p>}
      <ul className="rows">
        {goal.uses.map((u, i) => (
          <li key={i} className="row">
            <span>
              <b>{u.description}</b>
              <small>{u.amount_cents < 0 ? 'Voltou para a meta' : 'Pago com a meta'}, {shortDay(u.date, now)}</small>
            </span>
            <span>{money(-u.amount_cents)}</span>
          </li>
        ))}
        {put.map((c) => (
          <li key={c.cycle} className="row">
            <span>Ciclo de {monthName(cycleMonth(c.cycle, goals.by_card), now)}</span>
            <span>{c.amount_cents > 0 ? listed(c.amount_cents) : money(c.amount_cents)}</span>
          </li>
        ))}
        {goal.start_cents > 0 && (
          <li className="row">
            <span>No começo</span>
            <span>{listed(goal.start_cents)}</span>
          </li>
        )}
      </ul>
    </section>
  )
}
