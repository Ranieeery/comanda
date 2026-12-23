import type { Person } from '../api/client'
import { dayName } from '../lib/dates'
import { money } from '../lib/money'

export const papers = ['rosa', 'azul', 'verde'] as const

/** What to say under the amount that someone owes. */
export function tabNote({ owed_cents: owed, late_cents: late, late_since: since, next }: Person, now: string) {
  if (late > 0) return `${late === owed ? 'Venceu' : `${money(late)} venceram`} em ${dayName(since!, now)}`
  if (owed > 0) return 'Para pagar neste ciclo'
  if (owed < 0) return 'Pagou adiantado'
  return next.length ? 'Nada neste ciclo' : 'Tudo certo'
}

/** Each tab as a small slip, the late ones first. */
export function PeopleTiles({ people, now, add }: { people: Person[]; now: string; add?: () => void }) {
  const sorted = [...people].sort((a, b) => Number(b.late_cents > 0) - Number(a.late_cents > 0))
  return (
    <div className="people">
      {sorted.map((p) => (
        <a key={p.id} className={`mini ${papers[p.color]}`} href={`#comanda/${p.id}`}>
          <span>{p.name}</span>
          <b>{money(p.owed_cents)}</b>
          <span className={p.late_cents > 0 ? 'late' : undefined}>{tabNote(p, now)}</span>
        </a>
      ))}
      {add && <button className="mini open" onClick={add}>Abrir uma comanda</button>}
    </div>
  )
}
