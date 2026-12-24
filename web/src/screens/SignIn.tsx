import { useEffect, useState } from 'react'

import { useMethods, useSignIn } from '../api/queries'
import { Problem } from '../components/Dialog'
import { Failed } from '../components/Failed'
import { returnKey } from './Privacy'

/** Why the login with Google came back without a session. */
const refusals: Record<string, string> = {
  denied: 'Este e-mail não está na lista de quem pode entrar. Tente com outra conta.',
  expired: 'O login demorou demais ou foi aberto em outra janela. Tente de novo.',
  cancelled: 'O login com Google foi cancelado.',
  failed: 'O Google não confirmou o login. Tente de novo.',
}

/** The login with Google comes back to the start, and the invitation is in the address. */
const keepInvitation = () => {
  if (location.hash.startsWith('#convite/')) sessionStorage.setItem(returnKey, location.hash.slice(1))
}

export function SignIn() {
  const methods = useMethods()
  const signIn = useSignIn()
  const [refusal] = useState(() => {
    const reason = new URLSearchParams(location.search).get('login') ?? ''
    return Object.hasOwn(refusals, reason) ? refusals[reason] : undefined
  })
  useEffect(() => {
    if (location.search) history.replaceState(null, '', location.pathname + location.hash)
  }, [])

  const problem = signIn.error ? 'Não consegui entrar. Tente de novo.' : refusal
  return (
    <main className="sign-in">
      <section className="slip">
        <h1 className="big">Comanda</h1>
        <p>Quanto ainda dá para gastar até a fatura fechar.</p>
      </section>
      {methods.isError && !methods.data && <Failed retry={methods.refetch} />}
      {methods.data?.google && <a className="btn" href="/api/auth/google" onClick={keepInvitation}>Entrar com Google</a>}
      {methods.data?.local && (
        <button className={methods.data.google ? 'btn quiet' : 'btn'} disabled={signIn.isPending} onClick={() => signIn.mutate()}>
          {methods.data.google ? 'Entrar sem senha, só nesta máquina' : 'Entrar'}
        </button>
      )}
      {methods.data && !methods.data.google && !methods.data.local && <Problem text="Nenhum login foi configurado neste endereço." />}
      {problem && <Problem text={problem} />}
    </main>
  )
}
