import type { Owed, Person } from '../api/client'
import { dayName } from '../lib/dates'
import { money } from '../lib/money'
import { onlyHidden, owedMoney } from '../lib/owed'

export const papers = ['rosa', 'azul', 'verde'] as const

/** What to say under the amount that someone owes. */
export const tabNote = (person: Person, now: string) => note(person, now, 'Vence em')
/** The same, for who has to pay. */
export const owedNote = (tab: Owed, now: string) => (onlyHidden(tab) ? `Aparece em ${dayName(tab.shows_on!, now)}` : note(tab, now, 'Pague até'))

function note({ owed_cents: owed, late_cents: late, late_since: since, due, next }: Pick<Person, 'owed_cents' | 'late_cents' | 'late_since' | 'due'> & { next: unknown[] }, now: string, verb: string) {
  if (late > 0) return `${late === owed ? 'Venceu' : `${money(late)} venceram`} em ${dayName(since!, now)}`
  if (owed > 0 && due) return `${verb} ${dayName(due, now)}`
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

/** The tabs that others have for the user. */
export const OwedTiles = ({ tabs, now }: { tabs: Owed[]; now: string }) => (
  <div className="people">
    {tabs.map((t) => (
      <a key={t.id} className={`mini ${papers[t.color]}`} href={`#devo/${t.id}`}>
        <span>{t.name}</span>
        <b>{owedMoney(t)}</b>
        <span className={t.late_cents > 0 ? 'late' : undefined}>{t.news ? 'Tem coisa nova' : t.claim && !t.claim.refused ? 'Esperando confirmar' : owedNote(t, now)}</span>
      </a>
    ))}
  </div>
)
