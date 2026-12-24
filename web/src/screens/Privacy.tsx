import { useState } from 'react'

import { ApiError, type User } from '../api/client'
import { exportFile, useClearRecords, useDeleteUser, useDevices, useEndDevice, useMethods, useSignIn } from '../api/queries'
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
  const [erasing, setErasing] = useState<keyof typeof erasures | null>(null)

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
      <section className="card">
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
      <section className="card">
        <div className="head"><h2>Seus dados</h2></div>
        <div className="stack">
          <button className="btn quiet" onClick={() => void download('csv')}>Exportar lançamentos para planilha</button>
          <button className="btn quiet" onClick={() => void download('json')}>Exportar tudo</button>
          <button className="btn quiet" onClick={() => setErasing('records')}>{erasures.records.title}</button>
          <button className="btn quiet" onClick={() => setErasing('user')}>{erasures.user.title}</button>
        </div>
      </section>
      {erasing && <Erase what={erasing} user={user} close={() => setErasing(null)} loginAgain={(then) => setLoginAgain({ then })} notify={notify} />}
      {loginAgain && <LoginAgain close={() => setLoginAgain(null)} done={loginAgain.then} />}
    </>
  )
}

const erasures = {
  records: {
    title: 'Limpar lançamentos',
    word: 'limpar',
    text: 'Apaga todos os lançamentos, parcelas e importações, o que está nas comandas e os ciclos anteriores.',
    stays: 'Ficam as contas, as categorias, as pessoas, a renda, o valor a guardar e os gastos fixos. As metas voltam ao que tinham no começo.',
    button: 'Limpar para sempre',
  },
  user: {
    title: 'Excluir minha conta',
    word: 'excluir',
    text: 'Apaga todos os lançamentos, contas, comandas e o seu acesso.',
    stays: '',
    button: 'Excluir para sempre',
  },
}

type EraseProps = { what: keyof typeof erasures; user: User; close: () => void; loginAgain: (then: () => void) => void; notify: Props['notify'] }

/** There is no way back from any of them, so the person types what it does. */
function Erase({ what, user, close, loginAgain, notify }: EraseProps) {
  const { title, word, text, stays, button } = erasures[what]
  const [typed, setTyped] = useState('')
  const [missing, setMissing] = useState(false)
  const clear = useClearRecords(user.id)
  const deleteUser = useDeleteUser(user.id)
  const remove = what === 'user' ? deleteUser : clear
  function submit() {
    const wrong = typed.trim().toLowerCase() !== word
    setMissing(wrong)
    if (wrong || remove.isPending) return
    remove.mutate(undefined, {
      onSuccess: () => {
        if (what === 'user') return // the app is already back to the sign-in screen
        close()
        notify({ text: 'Lançamentos apagados' })
      },
      onError: (error) => error instanceof ApiError && error.status === 403 && loginAgain(submit),
    })
  }
  const error = remove.error instanceof ApiError && remove.error.status === 403 ? null : remove.error
  return (
    <Dialog title={title} busy={remove.isPending} close={close} submit={submit}>
      <p>{text} Não dá para desfazer. Se quiser guardar uma cópia, exporte antes.</p>
      {stays && <p>{stays}</p>}
      <p className="soft">As cópias de segurança cifradas ainda guardam os dados por até 90 dias, e depois somem sozinhas.</p>
      <label className="field">
        <span>Para confirmar, digite {word}</span>
        <input data-focus="" autoComplete="off" autoCapitalize="none" value={typed} onChange={(e) => setTyped(e.target.value)} />
      </label>
      {(missing || error) && <Problem text={missing ? `Digite ${word} para confirmar.` : explain(error!)} />}
      <button className="btn danger" disabled={remove.isPending}>{button}</button>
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
