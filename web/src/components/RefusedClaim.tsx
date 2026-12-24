import { useState } from 'react'

import type { Owed } from '../api/client'
import { useDropClaim } from '../api/queries'
import { explain } from '../lib/errors'
import { money } from '../lib/money'
import { ClaimDialog } from './ClaimDialog'
import { Problem } from './Dialog'
import type { ToastMessage } from './Toast'

type Props = { tab: Owed; now: string; notify: (message: ToastMessage) => void }

/** The owner of the tab looked for a payment, and it was not there. */
export function RefusedClaim({ tab, now, notify }: Props) {
  const [again, setAgain] = useState(false)
  const drop = useDropClaim()
  const refused = tab.claim?.refused
  return (
    <>
      {refused && (
        <section className="card">
          <div className="head"><h2>{tab.name} não encontrou o pagamento</h2></div>
          <p className="num">{money(tab.claim!.amount_cents)}</p>
          <p className="soft">Confira o Pix antes de avisar de novo.</p>
          {drop.error && <Problem text={explain(drop.error)} />}
          <div className="two">
            <button className="btn" onClick={() => setAgain(true)}>Avisar de novo</button>
            <button className="btn quiet" disabled={drop.isPending} onClick={() => drop.mutate(tab.id, { onSuccess: () => notify({ text: 'Aviso apagado' }) })}>Apagar aviso</button>
          </div>
        </section>
      )}
      {again && <ClaimDialog tab={tab} now={now} close={() => setAgain(false)} notify={notify} />}
    </>
  )
}
