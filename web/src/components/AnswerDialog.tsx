import { useState } from 'react'

import type { Person } from '../api/client'
import { useAccounts, useAnswerClaim } from '../api/queries'
import { shortDay } from '../lib/dates'
import { explain } from '../lib/errors'
import { money } from '../lib/money'
import { claimProblems } from './ClaimCards'
import { Dialog, Problem } from './Dialog'
import { Pick } from './Pick'
import type { ToastMessage } from './Toast'

type Props = { person: Person; now: string; close: () => void; notify: (message: ToastMessage) => void }

/** Puts in the tab a payment that someone told about: one that the statement brought, or a new one. */
export function AnswerDialog({ person, now, close, notify }: Props) {
  const [claim] = useState(person.link!.claim!) // another one may arrive while the form is open
  const accounts = useAccounts().data?.filter((a) => a.kind === 'checking') ?? []
  const [chosen, setAccount] = useState('')
  const [same, setSame] = useState(!!claim.match)
  const [missing, setMissing] = useState('')
  const answer = useAnswerClaim()
  const account = accounts.find((a) => a.id === chosen)?.id ?? accounts[0]?.id

  async function submit() {
    if (answer.isPending) return
    if (!same && !account) return setMissing('Falta a conta em que o dinheiro entrou. Para criar uma, vá em Ajustes.')
    try {
      await answer.mutateAsync({
        person: person.id, id: claim.id, received: true, description: `Pagamento de ${person.name}`,
        transaction_id: same ? claim.match!.transaction_id : null, account_id: same ? null : account!,
      })
    } catch {
      return // shown below
    }
    notify({ text: 'Pagamento na comanda' })
    close()
  }

  return (
    <Dialog title={`Recebi de ${person.name}`} busy={answer.isPending} close={close} submit={() => void submit()}>
      <p className="num">{money(claim.amount_cents)}</p>
      {claim.match && (
        <Pick
          name="Qual é o pagamento"
          value={same}
          change={setSame}
          options={[
            { value: true, label: 'Já está no extrato', note: `${claim.match.description}, ${shortDay(claim.match.date, now)}` },
            { value: false, label: 'É outro, lançar agora' },
          ]}
        />
      )}
      {!same && accounts.length > 0 && (
        <label className="field">
          <span>Caiu em</span>
          <select value={account} onChange={(e) => setAccount(e.target.value)}>
            {accounts.map((a) => <option key={a.id} value={a.id}>{a.name}</option>)}
          </select>
        </label>
      )}
      <p className="soft">{same ? 'O lançamento vira pagamento desta comanda.' : 'Se este Pix vier depois no extrato, o app reconhece.'} Não conta como renda.</p>
      {(missing || answer.error) && <Problem text={missing || explain(answer.error!, { ...claimProblems, account_id: 'Esta conta foi excluída.' })} />}
      <button className="btn" disabled={answer.isPending}>Confirmar</button>
    </Dialog>
  )
}
