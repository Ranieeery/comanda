import { useState } from 'react'

import { useAcceptInvitation, useInvitation } from '../api/queries'
import { Back } from '../components/Back'
import { Problem } from '../components/Dialog'
import { CountingPick, HidingPick } from '../components/Pick'
import { Sees } from '../components/Sees'
import type { ToastMessage } from '../components/Toast'
import { explain } from '../lib/errors'

type Props = { code: string; now: string; notify: (message: ToastMessage) => void }

const unknown = 'Este convite não existe, venceu ou já foi usado. Peça outro.'
const problems = {
  404: unknown,
  code: unknown,
  409: 'Este convite é seu. Quem abre é a outra pessoa, no app dela.',
}

/** Someone wants to share a tab with the user, who arrives with the link or types the code. */
export function Invitation({ code, now, notify }: Props) {
  const [typed, setTyped] = useState('')
  const [counts, setCounts] = useState(false)
  const [hides, setHides] = useState<boolean>()
  const [missing, setMissing] = useState(false)
  const invitation = useInvitation(code)
  const accept = useAcceptInvitation()
  const name = invitation.data?.name
  async function submit() {
    setMissing(hides === undefined)
    if (hides === undefined || accept.isPending) return
    try {
      const { id } = await accept.mutateAsync({ code, counts, hides, today: now })
      notify({ text: `A comanda com ${name} agora aparece aqui` })
      location.replace(`#devo/${id}`)
    } catch {
      // shown below
    }
  }
  return (
    <>
      <Back title={name ? `Convite de ${name}` : 'Convite'} to="comandas" />
      <div className="page">
        {code && invitation.isPending && <p className="empty soft" role="status">Carregando</p>}
        {(!code || invitation.isError) && (
          <section className="card">
            {invitation.error && <Problem text={explain(invitation.error, problems)} />}
            <form
              className="plain"
              onSubmit={(event) => {
                event.preventDefault()
                const letters = typed.replace(/[^0-9a-z]/gi, '')
                if (letters) location.hash = `convite/${letters}`
              }}
            >
              <label className="field">
                <span>Código do convite</span>
                <input autoComplete="off" autoCapitalize="characters" spellCheck={false} maxLength={20} placeholder="7K2M-Q9XD" value={typed} onChange={(e) => setTyped(e.target.value)} />
              </label>
              <button className="btn">Abrir convite</button>
            </form>
          </section>
        )}
        {name && (
          <>
            <section className="card">
              <p className="lead">{name} tem uma comanda com você e quer que ela apareça aqui também.</p>
              <Sees yes={['Você vê o que está na comanda, quanto deve e até quando', 'Você avisa quando pagar', `${name} vê só o nome da sua conta, e nada do seu app`]} />
            </section>
            <section className="card">
              <div className="head"><h2>Quando ver o valor</h2></div>
              <HidingPick value={hides} change={setHides} />
              {missing && hides === undefined && <Problem text="Escolha quando quer ver o valor." />}
            </section>
            <section className="card">
              <div className="head"><h2>No meu posso gastar</h2></div>
              <CountingPick name={name} hides={hides} value={counts} change={setCounts} />
            </section>
            <p className="soft">Dá para mudar os dois depois.</p>
            {accept.error && <Problem text={explain(accept.error, { ...problems, 409: `Você já vê uma comanda de ${name}. Saia dela antes de aceitar outra.` })} />}
            <button className="btn" disabled={accept.isPending} onClick={() => void submit()}>Aceitar</button>
            <a className="btn quiet" href="#comandas">Agora não</a>
          </>
        )}
      </div>
    </>
  )
}
