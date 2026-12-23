import type { Person, Share } from '../api/client'
import { money } from '../lib/money'
import { papers } from './PeopleTiles'

type Props = { people: Person[]; cents: number; shares: Share[]; payer?: string | null }

/** Whose tab has a part of a transaction. */
export function ShareTags({ people, cents, shares, payer }: Props) {
  const tag = (id: string, text: (name: string) => string) => {
    const person = people.find((p) => p.id === id)
    return person && <small key={id} className={`tag ${papers[person.color]}`}>{text(person.name)}</small>
  }
  return (
    <>
      {payer && tag(payer, (name) => `Na comanda de ${name}`)}
      {shares.map((s) => tag(s.person_id, (name) => (s.amount_cents === cents ? `Na comanda de ${name}` : `${money(s.amount_cents)} na comanda de ${name}`)))}
    </>
  )
}
