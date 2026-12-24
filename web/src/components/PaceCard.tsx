import { type PointerEvent, useState } from 'react'

import type { Cycle, Transaction } from '../api/client'
import { shiftDay, shortDay } from '../lib/dates'
import { money, roughly } from '../lib/money'
import { paceOf } from '../lib/pace'
import { Icon } from './icons'

const edge = 6.5 // px on each side of the chart, as in styles.css

/** The occasional spending against spending the same every day. */
export function PaceCard({ cycle, transactions, now }: { cycle: Cycle; transactions: Transaction[]; now: string }) {
  const [touched, setTouched] = useState<number | null>(null)
  const pace = paceOf(cycle, transactions, now)
  if (!pace) return null
  const { room, days, spent, expected } = pace
  const last = spent.length - 1
  const day = Math.min(touched ?? last, last)
  const gap = Math.round(expected(last)) - spent[last]!

  // In percentages of the box, so that the lines follow any width without measuring it.
  const top = Math.max(room, ...spent) * 1.04
  const x = (d: number) => (d / Math.max(days - 1, 1)) * 100
  const y = (cents: number) => 100 - (Math.max(cents, 0) / top) * 100
  const steps = spent.map((cents, d) => (d ? `H${x(d)}V${y(cents)}` : `M0 ${y(cents)}`)).join('')
  const follow = (event: PointerEvent<HTMLDivElement>) => {
    const box = event.currentTarget.getBoundingClientRect()
    setTouched(Math.max(0, Math.min(last, Math.round(((event.clientX - box.left - edge) / (box.width - 2 * edge)) * (days - 1)))))
  }
  const until = touched === null || day === last ? (cycle.current ? 'Até hoje' : 'No ciclo') : `Até ${shortDay(shiftDay(cycle.from, day), now)}`
  return (
    <section className="card">
      <div className="head">
        <h2>Ritmo de gastos</h2>
        <span className={`trend ${gap >= 0 ? 'good' : 'bad'}`}>
          <Icon name={gap >= 0 ? 'down' : 'up'} size={14} />
          {roughly(gap)} {gap >= 0 ? 'abaixo' : 'acima'}
        </span>
      </div>
      {/* The sentence below says the same to who does not see it. */}
      <div className="pace" aria-hidden="true" onPointerDown={follow} onPointerMove={follow} onPointerLeave={() => setTouched(null)}>
        <span className="goal" style={{ top: `${y(room)}%` }}>Esperado: {roughly(room)}</span>
        <svg viewBox="0 0 100 100" preserveAspectRatio="none">
          <path className="area" d={`${steps}V100H0Z`} />
          <path className="even" d={`M0 ${y(expected(0))}L100 ${y(room)}`} />
          <path className="real" d={steps} />
          {touched !== null && <path className="cursor" d={`M${x(day)} 0V100`} />}
        </svg>
        <i style={{ '--at': x(day) / 100, top: `${y(spent[day]!)}%` } as object} />
      </div>
      <p className="ends" aria-hidden="true">
        <span>{shortDay(cycle.from, now)}</span>
        <span>{shortDay(cycle.to, now)}</span>
      </p>
      <p className="tip">
        {until}, gastei {money(spent[day]!)} fora os fixos e as parcelas. O esperado era {roughly(expected(day))}.
      </p>
    </section>
  )
}
