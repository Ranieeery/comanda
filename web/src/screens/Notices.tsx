import { useState } from 'react'

import { useNotices, usePush } from '../api/queries'
import { Failed } from '../components/Failed'
import type { ToastMessage } from '../components/Toast'
import { useInstall } from '../offline/install'
import { canNotify } from '../offline/push'

/** Turns the notifications of this device on and off. */
export function Notices({ notify }: { notify: (message: ToastMessage) => void }) {
  const push = usePush()
  const change = useNotices()
  const { way } = useInstall()
  const [refused, setRefused] = useState(false)
  const blocked = canNotify && Notification.permission === 'denied'
  const on = !!push.data?.on

  function toggle() {
    change.mutate(on ? null : push.data!.key, {
      onSuccess: () => {
        setRefused(Notification.permission === 'denied') // closing the question is not a refusal
        if (on) notify({ text: 'Avisos desligados' })
      },
      onError: () => notify({ text: on ? 'Não consegui desligar. Tente de novo.' : 'Não consegui ligar os avisos.' }),
    })
  }

  return (
    <section className="card">
      <div className="head"><h2>Avisos</h2></div>
      <p className="soft">
        Um dia antes de algo vencer, quando uma comanda atrasa e quando um valor oculto aparece, perto das 9h. Na hora, quando a outra pessoa de uma comanda ligada avisa alguma coisa. O aviso não mostra valores, porque aparece na tela bloqueada.
      </p>
      {!canNotify && (
        <p className="soft">{way === 'ios' ? 'No iPhone, instale o app primeiro e ligue os avisos por lá.' : 'Este navegador não recebe avisos.'}</p>
      )}
      {canNotify && push.isError && !push.data && <Failed retry={push.refetch} />}
      {(refused || blocked) && <p className="late" role={refused ? 'alert' : undefined}>O navegador bloqueou os avisos. Libere as notificações nas permissões deste site e tente de novo.</p>}
      {canNotify && push.data && (
        <button className="btn quiet" disabled={change.isPending} onClick={toggle}>
          {on ? 'Desligar neste aparelho' : 'Ligar neste aparelho'}
        </button>
      )}
    </section>
  )
}
