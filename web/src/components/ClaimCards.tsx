import { useState } from 'react'

import type { Person } from '../api/client'
import { useAnswerClaim } from '../api/queries'
import { explain } from '../lib/errors'
import { money } from '../lib/money'
import { AnswerDialog } from './AnswerDialog'
import { Problem } from './Dialog'
import type { ToastMessage } from './Toast'

type Props = { people: Person[]; now: string; notify: (message: ToastMessage) => void }

/** The payments that someone says were made. Nothing enters the tab before the answer. */
export function ClaimCards({ people, now, notify }: Props) {
  const [answering, setAnswering] = useState<Person | null>(null)
  const waiting = people.filter((p) => p.link?.claim && !p.link.claim.refused)
  return (
    <>
      {waiting.map((p) => <ClaimCard key={p.id} person={p} received={() => setAnswering(p)} notify={notify} />)}
      {answering && <AnswerDialog person={answering} now={now} close={() => setAnswering(null)} notify={notify} />}
    </>
  )
}

function ClaimCard({ person, received, notify }: { person: Person; received: () => void; notify: Props['notify'] }) {
  const answer = useAnswerClaim()
  const claim = person.link!.claim!
  async function refuse() {
    try {
      await answer.mutateAsync({ person: person.id, id: claim.id, received: false, account_id: null, transaction_id: null, description: '' })
    } catch {
      return // shown below
    }
    notify({ text: `${person.name} vai ver que você não encontrou` })
  }
  return (
    <section className="card">
      <div className="head"><h2>{person.name} avisou que pagou</h2></div>
      <p className="num">{money(claim.amount_cents)}</p>
      <p className="soft">Nada muda na comanda até você confirmar.</p>
      {answer.error && <Problem text={explain(answer.error, claimProblems)} />}
      <div className="two">
        <button className="btn" onClick={received}>Recebi</button>
        <button className="btn quiet" disabled={answer.isPending} onClick={() => void refuse()}>Não recebi</button>
      </div>
    </section>
  )
}

export const claimProblems = { 409: 'Este aviso mudou desde que você abriu a tela. Confira de novo.', 404: 'Esta comanda não está mais ligada.' }
