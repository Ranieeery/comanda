import { useState } from 'react'

import { ApiError, type User } from '../api/client'
import { exportFile, useDeleteUser, useDevices, useEndDevice, useMethods, useSignIn } from '../api/queries'
import { Dialog, Problem } from '../components/Dialog'
import { Failed } from '../components/Failed'
import type { ToastMessage } from '../components/Toast'
import { moment } from '../lib/dates'
import { explain } from '../lib/errors'

type Props = { user: User; now: string; notify: (message: ToastMessage) => void }

/** Where the user is signed in, and what can be done with the data. */
export function Privacy({ user, now, notify }: Props) {
  const devices = useDevices()
  const end = useEndDevice()
  const [loginAgain, setLoginAgain] = useState<{ then: () => void } | null>(null)
  const [deleting, setDeleting] = useState(false)

  async function download(format: 'json' | 'csv') {
    try {
      const file = await exportFile(format)
      const link = document.createElement('a')
      link.href = URL.createObjectURL(file)
      link.download = `comanda-${now}.${format}`
      link.click()
      setTimeout(() => URL.revokeObjectURL(link.href), 60_000)
    } catch (error) {
      if (error instanceof ApiError && error.status === 403) setLoginAgain({ then: () => void download(format) })
      else notify({ text: 'Não consegui exportar. Confira a conexão.' })
    }
  }
  return (
    <>
      <section className="block">
        <div className="head"><h2>Onde você está conectado</h2></div>
        {devices.isError && !devices.data && <Failed retry={devices.refetch} />}
        <ul className="rows">
          {devices.data?.map((d) => (
            <li key={d.id} className="row">
              <span>
                <b>{d.name || 'Aparelho não identificado'}</b>
                <small>{d.current ? 'Este aparelho' : `Usado por último ${moment(new Date(d.last_seen_at), user.timezone, now)}`}</small>
              </span>
              {!d.current && (
                <button
                  className="link"
                  disabled={end.isPending}
                  onClick={() => end.mutate(d.id, { onSuccess: () => notify({ text: 'Sessão encerrada' }), onError: () => notify({ text: 'Não consegui encerrar. Tente de novo.' }) })}
                >
                  Encerrar<span className="sr"> {d.name}</span>
                </button>
              )}
            </li>
          ))}
        </ul>
      </section>
      <section className="block">
        <div className="head"><h2>Seus dados</h2></div>
        <div className="stack">
          <button className="btn quiet" onClick={() => void download('csv')}>Exportar lançamentos para planilha</button>
          <button className="btn quiet" onClick={() => void download('json')}>Exportar tudo</button>
          <button className="btn quiet" onClick={() => setDeleting(true)}>Excluir minha conta</button>
        </div>
      </section>
      {deleting && <DeleteUser user={user} close={() => setDeleting(false)} loginAgain={(then) => setLoginAgain({ then })} />}
      {loginAgain && <LoginAgain close={() => setLoginAgain(null)} done={loginAgain.then} />}
    </>
  )
}

const word = 'excluir'

function DeleteUser({ user, close, loginAgain }: { user: User; close: () => void; loginAgain: (then: () => void) => void }) {
  const [typed, setTyped] = useState('')
  const [missing, setMissing] = useState(false)
  const remove = useDeleteUser(user.id)
  function submit() {
    const wrong = typed.trim().toLowerCase() !== word
    setMissing(wrong)
    if (wrong || remove.isPending) return
    remove.mutate(undefined, { onError: (error) => error instanceof ApiError && error.status === 403 && loginAgain(submit) })
  }
  const error = remove.error instanceof ApiError && remove.error.status === 403 ? null : remove.error
  return (
    <Dialog title="Excluir minha conta" busy={remove.isPending} close={close} submit={submit}>
      <p>Apaga todos os lançamentos, contas, comandas e o seu acesso. Não dá para desfazer. Se quiser guardar uma cópia, exporte antes.</p>
      <p className="soft">As cópias de segurança cifradas ainda guardam os dados por até 90 dias, e depois somem sozinhas.</p>
      <label className="field">
        <span>Para confirmar, digite {word}</span>
        <input data-focus="" autoComplete="off" autoCapitalize="none" value={typed} onChange={(e) => setTyped(e.target.value)} />
      </label>
      {(missing || error) && <Problem text={missing ? `Digite ${word} para confirmar.` : explain(error!)} />}
      <button className="btn danger" disabled={remove.isPending}>Excluir para sempre</button>
    </Dialog>
  )
}

/** Where to come back to, after going to Google. */
export const returnKey = 'comanda.return'

function LoginAgain({ close, done }: { close: () => void; done: () => void }) {
  const methods = useMethods()
  const signIn = useSignIn()
  const local = () => signIn.mutate(undefined, { onSuccess: () => (close(), done()) })
  return (
    <Dialog title="Entre de novo para continuar" busy={signIn.isPending} close={close} submit={local}>
      <p>Isto pede um login de menos de 10 minutos. É uma proteção a mais, caso alguém encontre sua sessão aberta.</p>
      {methods.isError && !methods.data && <Failed retry={methods.refetch} />}
      {signIn.error && <Problem text={explain(signIn.error)} />}
      {methods.data?.google && (
        <a className="btn" href="/api/auth/google" onClick={() => sessionStorage.setItem(returnKey, 'ajustes')}>Entrar com Google</a>
      )}
      {methods.data?.local && <button className={methods.data.google ? 'btn quiet' : 'btn'} disabled={signIn.isPending}>Entrar de novo</button>}
    </Dialog>
  )
}
