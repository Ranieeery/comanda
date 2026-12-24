import { useState } from 'react'

import type { Person } from '../api/client'
import { useInvite, useMe, useShowAmounts, useUnlink } from '../api/queries'
import { dayName, today } from '../lib/dates'
import { explain } from '../lib/errors'
import { Dialog, Problem } from './Dialog'
import { Sees } from './Sees'
import type { ToastMessage } from './Toast'

type Props = { person: Person; now: string; notify: (message: ToastMessage) => void }

/** Who else sees the tab. The owner invites, and can end it at any time. */
export function LinkCard({ person, now, notify }: Props) {
  const [open, setOpen] = useState<'invite' | 'end' | null>(null)
  const { name, link } = person
  const close = () => setOpen(null)
  return (
    <section className="card">
      {!link && (
        <>
          <p className="soft">{name} usa o Comanda? Com um convite, esta comanda aparece também no outro app.</p>
          <button className="btn quiet" onClick={() => setOpen('invite')}>Convidar {name}</button>
        </>
      )}
      {link?.code && (
        <>
          <div className="head"><h2>Convite esperando {name}</h2></div>
          <p className="soft">Serve uma vez, até {until(link.until!, now)}.</p>
          <div className="two">
            <button className="btn quiet" onClick={() => setOpen('invite')}>Ver convite</button>
            <button className="btn quiet" onClick={() => setOpen('end')}>Cancelar convite</button>
          </div>
        </>
      )}
      {link?.name && (
        <>
          <div className="head">
            <h2>Ligada à conta de {link.name}</h2>
            <button className="link" onClick={() => setOpen('end')}>Desligar</button>
          </div>
          {link.hides ? <Hiding person={person} now={now} notify={notify} /> : <p className="soft">Essa pessoa vê o que está aqui. Você não vê nada do app dela.</p>}
        </>
      )}
      {open === 'invite' && <InviteDialog person={person} now={now} close={close} notify={notify} />}
      {open === 'end' && <EndDialog person={person} close={close} notify={notify} />}
    </section>
  )
}

/** Without knowing it, the owner would think that the person already saw how much it is. */
function Hiding({ person: { id, name, link }, now, notify }: Props) {
  const show = useShowAmounts()
  async function tell() {
    try {
      await show.mutateAsync({ person: id, today: now })
    } catch {
      return // shown below
    }
    notify({ text: `Agora ${name} vê o valor` })
  }
  return (
    <>
      <p>{name} prefere ver o valor só quando a fatura fechar, em {dayName(link!.shows_on!, now)}.</p>
      {show.error && <Problem text={explain(show.error, { 404: 'Ela já não está ligada.' })} />}
      <button className="btn quiet" disabled={show.isPending} onClick={() => void tell()}>Avisar o valor agora</button>
    </>
  )
}

const until = (moment: string, now: string) => dayName(today(Intl.DateTimeFormat().resolvedOptions().timeZone, new Date(moment)), now)
const spaced = (code: string) => `${code.slice(0, 4)}-${code.slice(4)}`

function InviteDialog({ person, now, close, notify }: Props & { close: () => void }) {
  const invite = useInvite()
  const [refused, setRefused] = useState(false)
  const user = useMe().data?.name
  const link = invite.data ?? person.link
  async function submit() {
    if (!link?.code) return invite.mutate(person.id)
    const address = `${location.origin}/#convite/${spaced(link.code)}`
    try {
      await navigator.clipboard.writeText(`Abri uma comanda para a gente no Comanda. Para ver no seu app: ${address}`)
    } catch {
      return setRefused(true)
    }
    notify({ text: 'Convite copiado' })
    close()
  }
  return (
    <Dialog title={link?.code ? `Convite para ${person.name}` : `Convidar ${person.name}`} busy={invite.isPending} close={close} submit={() => void submit()}>
      {link?.code ? (
        <>
          <p>Mande por onde vocês conversam. Só funciona para quem já pode entrar no Comanda.</p>
          <p className="code">{spaced(link.code)}</p>
          <p className="soft">Serve uma vez, até {until(link.until!, now)}.</p>
        </>
      ) : (
        <>
          <Sees title="A pessoa vai ver" yes={['Cada item desta comanda: nome, data e a parte dela', 'Os pagamentos, o vencimento e os próximos ciclos', `O nome da sua conta${user ? `, ${user}` : ''}`]} />
          <Sees title="A pessoa não vai ver" no={['O total de uma compra dividida e quem mais entrou nela', 'Suas outras compras, seus cartões e seu limite', 'Quanto você pode gastar e suas metas']} />
        </>
      )}
      {refused && <Problem text="O navegador não deixou copiar. Mande o código acima." />}
      {invite.error && <Problem text={explain(invite.error, { 409: 'Alguém já aceitou um convite desta comanda.', 404: 'Esta comanda foi excluída.' })} />}
      <button className="btn" disabled={invite.isPending}>{link?.code ? 'Copiar convite' : 'Criar convite'}</button>
    </Dialog>
  )
}

function EndDialog({ person, close, notify }: Omit<Props, 'now'> & { close: () => void }) {
  const unlink = useUnlink()
  const invited = !person.link?.name
  async function submit() {
    try {
      await unlink.mutateAsync(person.id)
    } catch {
      return // shown below
    }
    notify({ text: invited ? 'O convite não vale mais' : 'Comanda desligada' })
    close()
  }
  return (
    <Dialog title={invited ? 'Cancelar o convite' : 'Desligar a comanda'} busy={unlink.isPending} close={close} submit={() => !unlink.isPending && void submit()}>
      <p>{invited ? 'O código deixa de funcionar.' : `${person.link!.name} deixa de ver esta comanda agora. Aqui nada muda.`} Dá para convidar de novo.</p>
      {unlink.error && <Problem text={explain(unlink.error, { 404: 'Ela já não está ligada.' })} />}
      <button className="btn" disabled={unlink.isPending}>{invited ? 'Cancelar convite' : 'Desligar'}</button>
    </Dialog>
  )
}
