import { useRef, useState } from 'react'

import type { Owed } from '../api/client'
import { useAccounts, useClaim } from '../api/queries'
import { explain } from '../lib/errors'
import { onlyHidden } from '../lib/owed'
import { Dialog, Problem } from './Dialog'
import { MoneyField } from './MoneyField'
import type { ToastMessage } from './Toast'

type Props = { tab: Owed; now: string; close: () => void; notify: (message: ToastMessage) => void }

/** Tells the owner of the tab about a payment, and records it for the user at the same time. */
export function ClaimDialog({ tab, now, close, notify }: Props) {
  const [cents, setCents] = useState(tab.claim?.amount_cents ?? Math.max(tab.owed_cents, 0))
  const accounts = useAccounts().data?.filter((a) => a.kind === 'checking') ?? []
  const [chosen, setAccount] = useState('')
  const [recording, setRecording] = useState(!tab.claim) // telling again about the same payment
  const [missing, setMissing] = useState(false)
  const claim = useClaim()
  const attempt = useRef({ content: '', id: '', pix: '' })
  const account = accounts.find((a) => a.id === chosen)?.id ?? accounts[0]?.id

  async function submit() {
    setMissing(!cents)
    if (!cents || claim.isPending) return
    const pix = recording ? account : undefined
    // The same values go with the same IDs, so that trying again does not record twice.
    const content = JSON.stringify([cents, pix])
    if (attempt.current.content !== content) attempt.current = { content, id: crypto.randomUUID(), pix: crypto.randomUUID() }
    try {
      await claim.mutateAsync({
        tab: tab.id, claim: { id: attempt.current.id, amount_cents: cents, date: now },
        // What the tab already counted does not count again.
        pix: pix === undefined ? undefined : { id: attempt.current.pix, account_id: pix, date: now, amount_cents: -cents, kind: tab.counts ? 'transfer' : 'expense', description: `Pix para ${tab.name}` },
      })
    } catch {
      return // shown below
    }
    notify({ text: `${tab.name} vai ver o aviso` })
    close()
  }

  return (
    <Dialog title="Já paguei" busy={claim.isPending} close={close} submit={() => void submit()}>
      <p>{tab.name} recebe o aviso e confirma. A comanda só muda depois disso.</p>
      <MoneyField label="Quanto" cents={cents} change={setCents} focus />
      {onlyHidden(tab) && !tab.claim && <p className="soft">O valor da comanda está oculto. Digite quanto você pagou.</p>}
      {accounts.length > 0 && (
        <label className="pick">
          <input type="checkbox" checked={recording} onChange={(e) => setRecording(e.target.checked)} />
          <span>
            Lançar o Pix no meu extrato
            <small>{tab.counts ? 'Entra como movimento entre contas, porque as compras já pesaram. Se ele já veio na importação, desmarque e troque o tipo dele.' : 'Ele pesa no que posso gastar. Se já veio na importação, desmarque.'}</small>
          </span>
        </label>
      )}
      {recording && accounts.length > 1 && (
        <label className="field">
          <span>Saiu de</span>
          <select value={account} onChange={(e) => setAccount(e.target.value)}>
            {accounts.map((a) => <option key={a.id} value={a.id}>{a.name}</option>)}
          </select>
        </label>
      )}
      {(missing || claim.error) && <Problem text={missing ? 'Digite quanto você pagou.' : explain(claim.error!, { 404: 'Esta comanda não está mais ligada.', account_id: 'Esta conta foi excluída.' })} />}
      <button className="btn" disabled={claim.isPending}>Avisar {tab.name}</button>
    </Dialog>
  )
}
