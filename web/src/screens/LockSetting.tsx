import { useEffect, useState } from 'react'

import { ApiError, type User } from '../api/client'
import { useSetLock } from '../api/queries'
import type { ToastMessage } from '../components/Toast'
import { canLock } from '../offline/lock'

/** Asks for the fingerprint, or what the device has, to open the app. */
export function LockSetting({ user, notify }: { user: User; notify: (message: ToastMessage) => void }) {
  const set = useSetLock(user)
  const [able, setAble] = useState<boolean>()
  useEffect(() => void canLock().then(setAble), [])
  const on = user.lock !== null
  return (
    <section className="block">
      <div className="head"><h2>Bloqueio do app</h2></div>
      <p className="soft">
        Pede sua digital, seu rosto ou o código do aparelho ao abrir o app e depois de 5 minutos sem uso. Ainda dá para lançar uma compra sem desbloquear.
      </p>
      {able === false && !on && <p className="soft">Este aparelho ou navegador não tem esse recurso.</p>}
      {(able || on) && (
        <button
          className="btn quiet"
          disabled={set.isPending}
          onClick={() =>
            set.mutate(!on, {
              onSuccess: () => notify({ text: on ? 'Bloqueio desligado' : 'Bloqueio ligado neste aparelho' }),
              onError: (error) => notify({ text: error instanceof ApiError && error.status === 0 ? 'Sem conexão. Tente de novo.' : on ? 'Não consegui desligar o bloqueio.' : 'O bloqueio não foi ligado.' }),
            })
          }
        >
          {on ? 'Desligar bloqueio' : 'Ligar bloqueio'}
        </button>
      )}
    </section>
  )
}
