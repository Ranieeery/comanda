import { ApiError } from '../api/client'
import { useSignIn } from '../api/queries'
import { Problem } from '../components/Dialog'

export function SignIn() {
  const signIn = useSignIn()
  const missing = signIn.error instanceof ApiError && signIn.error.status === 404
  return (
    <main className="sign-in">
      <section className="slip">
        <h1 className="big">Comanda</h1>
        <p>Quanto você gastou, com o quê e em que conta.</p>
      </section>
      <button className="btn" disabled={signIn.isPending} onClick={() => signIn.mutate()}>Entrar</button>
      {signIn.error && <Problem text={missing ? 'O login ainda não está disponível neste endereço.' : 'Não consegui entrar. Tente de novo.'} />}
    </main>
  )
}
