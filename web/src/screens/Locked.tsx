import { useQueryClient } from '@tanstack/react-query'
import { useCallback, useEffect, useRef, useState } from 'react'

import type { Account, User } from '../api/client'
import { useUnlock } from '../api/queries'
import { Problem } from '../components/Dialog'
import { Toast, type ToastMessage } from '../components/Toast'
import { TransactionDialog } from '../components/TransactionDialog'
import { today } from '../lib/dates'

const nothing = () => {}

/** All that the app shows until the person unlocks it. A purchase can still be recorded. */
export function Locked({ user }: { user: User }) {
  const unlock = useUnlock(user.lock!)
  const [recording, setRecording] = useState(false)
  const [toast, setToast] = useState<ToastMessage | null>(null)
  const closeToast = useCallback(() => setToast(null), [])
  const [tried, setTried] = useState(false) // by hand. Some browsers refuse the first one, that nobody asked for
  const hasAccount = !!useQueryClient().getQueryData<Account[]>(['accounts'])?.length

  const asked = useRef(false)
  const ask = unlock.mutate
  useEffect(() => {
    document.title = 'Comanda'
    const first = () => {
      if (asked.current || document.visibilityState !== 'visible') return
      asked.current = true
      ask()
    }
    first()
    document.addEventListener('visibilitychange', first)
    return () => document.removeEventListener('visibilitychange', first)
  }, [ask])

  return (
    <main className="sign-in">
      <section className="slip">
        <h1 className="big">Comanda</h1>
        <p>Desbloqueie para ver seus números.</p>
      </section>
      <button
        className="btn"
        disabled={unlock.isPending}
        onClick={() => {
          setTried(true)
          ask()
        }}
      >
        Desbloquear
      </button>
      {hasAccount && <button className="btn quiet" onClick={() => setRecording(true)}>Lançar sem desbloquear</button>}
      {tried && unlock.error && <Problem text="Não consegui confirmar que é você. Tente de novo." />}
      <details>
        <summary>Não consigo desbloquear</summary>
        <p className="soft">
          Em outro aparelho, abra Ajustes e encerre a sessão deste. Ou apague os dados deste site no navegador e entre de novo. O que está no servidor não se perde, só as compras
          ainda não enviadas.
        </p>
      </details>
      {recording && <TransactionDialog quiet user={user.id} now={today(user.timezone)} close={() => setRecording(false)} saved={nothing} notify={setToast} />}
      <Toast message={toast} close={closeToast} />
    </main>
  )
}
