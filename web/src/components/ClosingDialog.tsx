import { useState } from 'react'

import type { Cycle } from '../api/client'
import { useSetClosing } from '../api/queries'
import { explain } from '../lib/errors'
import { Dialog, Problem } from './Dialog'

/** Corrects the day when the open invoice closes. */
export function ClosingDialog({ cycle, close }: { cycle: Cycle; close: () => void }) {
  const [closes, setCloses] = useState(cycle.closes)
  const set = useSetClosing()
  return (
    <Dialog
      title="Fechamento da fatura"
      busy={set.isPending}
      close={close}
      submit={() => closes && !set.isPending && set.mutate({ cycle: cycle.id, closes }, { onSuccess: close })}
    >
      <label className="field">
        <span>Esta fatura fecha em</span>
        <input data-focus="" type="date" value={closes} onChange={(e) => setCloses(e.target.value)} />
      </label>
      <p className="soft">As compras deste dia já entram no ciclo seguinte. O app calcula o fechamento pelo vencimento, e aprende o certo quando você importa a fatura.</p>
      {set.error && <Problem text={explain(set.error, { 409: 'Este dia fica perto demais do fechamento anterior ou do seguinte.' })} />}
      <button className="btn" disabled={set.isPending || !closes}>Salvar</button>
    </Dialog>
  )
}
