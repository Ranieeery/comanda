import { usePeople } from '../api/queries'
import { shortDay } from '../lib/dates'
import { money } from '../lib/money'
import type { Pending } from '../offline/outbox'
import { ShareTags } from './ShareTags'

type Props = { entries: Pending[]; now: string; edit: (entry: Pending) => void }

/** What was recorded without a connection and the service does not have yet. */
export function PendingList({ entries, now, edit }: Props) {
  const people = usePeople(now).data ?? []
  if (!entries.length) return null
  return (
    <section className="waiting">
      <div className="head"><h2>Esperando conexão</h2></div>
      <ul className="rows">
        {entries.map((entry) => {
          const { body } = entry
          const cents = entry.kind === 'plan' ? entry.body.total_cents : entry.body.amount_cents
          const count = entry.kind === 'plan' ? entry.body.count : 1
          return (
            <li key={body.id}>
              <button className="row" onClick={() => edit(entry)}>
                <span>
                  <b>{body.description}</b>
                  {entry.refused ? (
                    <small className="late">O servidor recusou. Toque para corrigir.</small>
                  ) : (
                    <small>{shortDay(body.date, now)}, guardado só neste aparelho</small>
                  )}
                  <ShareTags people={people} cents={Math.abs(cents)} shares={body.shares ?? []} payer={entry.kind === 'plan' ? null : entry.body.person_id} />
                </span>
                <span className={cents > 0 ? 'in' : undefined}>
                  {cents > 0 && '+'}
                  {money(Math.abs(cents))}
                  {count > 1 && <small>em {count} vezes</small>}
                </span>
              </button>
            </li>
          )
        })}
      </ul>
    </section>
  )
}
