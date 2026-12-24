import { useEffect, useState } from 'react'

import { ApiError, type Owed, type OwedTab } from '../api/client'
import { useDropClaim, useLeaveOwed, useNotices, useOwedTab, usePush, useSeeOwed, useSetCounting, useSetHiding } from '../api/queries'
import { Back } from '../components/Back'
import { ClaimDialog } from '../components/ClaimDialog'
import { Dialog, Problem } from '../components/Dialog'
import { Failed } from '../components/Failed'
import { Icon } from '../components/icons'
import { owedNote, papers } from '../components/PeopleTiles'
import { CountingPick, HidingPick } from '../components/Pick'
import { RefusedClaim } from '../components/RefusedClaim'
import type { ToastMessage } from '../components/Toast'
import { inCycle } from '../lib/cycle'
import { dayName, shortDay } from '../lib/dates'
import { explain } from '../lib/errors'
import { dots, money, shown, unknown } from '../lib/money'
import { check, onlyHidden, owedMoney } from '../lib/owed'

type Props = { id: string; now: string; notify: (message: ToastMessage) => void }

/** A tab that someone else has for the user. It only shows: what is in it is decided by the owner. */
export function OwedScreen({ id, now, notify }: Props) {
  const query = useOwedTab(id, now)
  const see = useSeeOwed().mutate
  const [open, setOpen] = useState<'pay' | 'leave' | 'show' | null>(null)
  const gone = query.error instanceof ApiError && query.error.status === 404
  const data = gone ? undefined : query.data
  const news = data?.tab.news
  // The marks stay on this screen, and go away the next time.
  useEffect(() => void (news && see(id)), [news, see, id])
  const tab = data?.tab
  return (
    <>
      <Back title={tab ? `Comanda com ${tab.name}` : 'Comanda'} to="comandas" />
      <div className="page">
        {gone && <p className="empty">Esta comanda não está mais ligada ao seu app.</p>}
        {query.isError && !gone && !query.data && <Failed retry={query.refetch} />}
        {query.isPending && <p className="empty soft" role="status">Carregando</p>}
        {data && tab && (
          <>
            <RefusedClaim tab={tab} now={now} notify={notify} />
            {tab.hides === null && <Asking tab={tab} />}
            <Slip data={data} now={now} notify={notify} show={() => setOpen('show')} />
            {tab.hidden && tab.hides && <NoticesOff notify={notify} />}
            {tab.claim && !tab.claim.refused && <Waiting tab={tab} notify={notify} />}
            {!tab.claim && (tab.owed_cents > 0 || tab.hidden || tab.next.length > 0) && <button className="btn" onClick={() => setOpen('pay')}>Já paguei</button>}
            <Counting tab={tab} now={now} notify={notify} />
            {tab.next.length > 0 && (
              <section className="card">
                <div className="head"><h2>Próximos ciclos</h2></div>
                <ul className="rows compact">
                  {tab.next.map((n) => (
                    <li key={n.cycle} className="line">
                      <span className="period">{inCycle(n.cycle, true, now)}</span>
                      <span>{n.amount_cents === null ? unknown : money(n.amount_cents)}</span>
                    </li>
                  ))}
                </ul>
              </section>
            )}
            <section className="card tight">
              <button className="row" onClick={() => setOpen('leave')}><b>Sair desta comanda</b></button>
            </section>
            {open === 'pay' && <ClaimDialog tab={tab} now={now} close={() => setOpen(null)} notify={notify} />}
            {open === 'show' && <Show tab={tab} close={() => setOpen(null)} />}
            {open === 'leave' && <Leave tab={tab} close={() => setOpen(null)} notify={notify} />}
          </>
        )}
      </div>
    </>
  )
}

type SlipProps = { data: OwedTab; now: string; notify: Props['notify']; show: () => void }

function Slip({ data: { tab, items }, now, notify, show }: SlipProps) {
  const [open, setOpen] = useState(false)
  const set = useSetHiding()
  const secret = onlyHidden(tab)
  const hide = () => set.mutate({ id: tab.id, hides: true }, {
    onSuccess: () => notify({ text: 'O valor só aparece quando a fatura fechar' }),
    onError: () => notify({ text: 'Não consegui ocultar. Tente de novo.' }),
  })
  const { bought, refunded, paid } = check(items)
  const owed = tab.owed_cents
  const sum: [string, number][] = [['Compras', bought], ['Pagamentos', -paid]]
  if (refunded) sum.splice(1, 0, ['Estornos', -refunded])
  return (
    <section className={`slip ${papers[tab.color]}`}>
      <div className="head">
        <h2>{tab.closed ? 'Comanda fechada' : owed < 0 && !secret ? 'Paguei adiantado' : 'Para pagar'}</h2>
        {tab.hides !== null && (
          <button className="icon" aria-pressed={tab.hides} aria-label="Ocultar o valor até a fatura fechar" disabled={set.isPending} onClick={tab.hides ? show : hide}>
            <Icon name={tab.hides ? 'hidden' : 'eye'} />
          </button>
        )}
      </div>
      <p className="big">
        <small>R$</small>
        {secret ? dots : shown(owed)}
      </p>
      {secret ? (
        <p>O valor aparece em {dayName(tab.shows_on!, now)}, quando a fatura fechar</p>
      ) : (
        <p className={tab.late_cents > 0 ? 'late' : undefined}>{items.length ? owedNote(tab, now) : 'Nada na comanda ainda'}</p>
      )}
      {tab.hidden && !secret && <p>Tem compra nova, com o valor oculto até {dayName(tab.shows_on!, now)}</p>}
      {items.length > 0 && (
        <>
          {!secret && (
            <button className="toggle" aria-expanded={open} onClick={() => setOpen(!open)}>
              {open ? 'Fechar a conta' : 'Conferir a conta'}
              <Icon name={open ? 'up' : 'down'} size={18} />
            </button>
          )}
          {open && !secret && (
            <ul className="sum">
              {sum.map(([name, cents]) => <li key={name}><span>{name}</span><b>{money(cents)}</b></li>)}
              <li><b>{owed < 0 ? 'Crédito' : 'Falta pagar'}</b><b>{money(Math.abs(owed))}</b></li>
            </ul>
          )}
          <ul className="items tab">
            {items.map((i, n) => (
              <li key={n}>
                <span>{shortDay(i.date, now)}</span>
                <span>
                  {i.payment ? 'Pagamento' : i.description}
                  {i.installment && `, parcela ${i.installment.number} de ${i.installment.count}`}
                  {i.new && <small className="new">Novo</small>}
                </span>
                <b>{i.amount_cents === null ? unknown : money(i.amount_cents)}</b>
              </li>
            ))}
          </ul>
        </>
      )}
    </section>
  )
}

/** The tab was linked before the app had this choice. */
function Asking({ tab }: { tab: Owed }) {
  const set = useSetHiding()
  return (
    <section className="card">
      <div className="head"><h2>Quando ver o valor</h2></div>
      <HidingPick value={set.isPending ? set.variables.hides : undefined} change={(hides) => !set.isPending && set.mutate({ id: tab.id, hides })} />
      {set.error && <Problem text={explain(set.error)} />}
    </section>
  )
}

/** There is no way back from seeing it, so a touch by accident must not be enough. */
function Show({ tab, close }: { tab: Owed; close: () => void }) {
  const set = useSetHiding()
  async function submit() {
    try {
      await set.mutateAsync({ id: tab.id, hides: false })
    } catch {
      return // shown below
    }
    close()
  }
  return (
    <Dialog title="Ver o valor agora" busy={set.isPending} close={close} submit={() => !set.isPending && void submit()}>
      <p>Os valores desta comanda aparecem agora, e os das próximas compras também.</p>
      {set.error && <Problem text={explain(set.error, { 404: 'Ela já não está ligada.' })} />}
      <button className="btn" disabled={set.isPending}>Ver o valor</button>
    </Dialog>
  )
}

/** Without them, the person only finds the amount by opening the app. */
function NoticesOff({ notify }: { notify: Props['notify'] }) {
  const push = usePush()
  const change = useNotices()
  if (!push.data || push.data.on || Notification.permission === 'denied') return null
  const { key } = push.data
  return (
    <section className="card">
      <p>Quer saber quando o valor aparecer? Os avisos estão desligados neste aparelho.</p>
      <button className="btn quiet" disabled={change.isPending} onClick={() => change.mutate(key, { onError: () => notify({ text: 'Não consegui ligar os avisos.' }) })}>Ligar avisos</button>
    </section>
  )
}

function Waiting({ tab, notify }: { tab: Owed; notify: Props['notify'] }) {
  const drop = useDropClaim()
  async function submit() {
    try {
      await drop.mutateAsync(tab.id)
    } catch {
      return // shown below
    }
    notify({ text: 'Aviso apagado' })
  }
  return (
    <section className="card">
      <div className="head">
        <h2>Esperando {tab.name} confirmar</h2>
        <button className="link" disabled={drop.isPending} onClick={() => void submit()}>Apagar aviso</button>
      </div>
      <p className="num">{money(tab.claim!.amount_cents)}</p>
      {drop.error && <Problem text={explain(drop.error)} />}
    </section>
  )
}

function Counting({ tab, now, notify }: { tab: Owed; now: string; notify: Props['notify'] }) {
  const set = useSetCounting()
  // What was chosen shows at once, and goes back if it could not be recorded. The state of the
  // mutation arrives a moment later, and until then the choice would jump back.
  const [chosen, setChosen] = useState<boolean>()
  const change = (counts: boolean) => {
    if (chosen !== undefined) return
    setChosen(counts)
    set.mutate({ id: tab.id, counts, today: now }, {
      onSuccess: () => notify({ text: counts ? 'As compras deste ciclo já contam' : 'Agora só o Pix pesa' }),
      onSettled: () => setChosen(undefined),
    })
  }
  return (
    <section className="card">
      <div className="head"><h2>No meu posso gastar</h2></div>
      <CountingPick name={tab.name} hides={tab.hides !== false} value={chosen ?? tab.counts} change={change} />
      {set.error && <Problem text={explain(set.error)} />}
    </section>
  )
}

function Leave({ tab, close, notify }: { tab: Owed; close: () => void; notify: Props['notify'] }) {
  const leave = useLeaveOwed()
  async function submit() {
    try {
      await leave.mutateAsync(tab.id)
    } catch {
      return // shown below
    }
    notify({ text: 'Você saiu da comanda' })
    location.hash = 'comandas'
  }
  return (
    <Dialog title="Sair desta comanda" busy={leave.isPending} close={close} submit={() => !leave.isPending && void submit()}>
      <p>Ela some do seu app. Para {tab.name}, a comanda continua como está.{tab.counts && ' O que já contou no que você pode gastar continua contando.'}</p>
      {leave.error && <Problem text={explain(leave.error, { 404: 'Ela já não está ligada.' })} />}
      <button className="btn" disabled={leave.isPending}>Sair</button>
    </Dialog>
  )
}
