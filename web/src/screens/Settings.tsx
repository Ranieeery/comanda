import { type ComponentProps, useState } from 'react'

import type { Account, Category, User } from '../api/client'
import { useAccounts, useCategories, useSignOut } from '../api/queries'
import { Failed } from '../components/Failed'
import { Tile } from '../components/icons'
import { iosSteps } from '../components/InstallNote'
import { kindNames, NameDialog } from '../components/NameDialog'
import type { ToastMessage } from '../components/Toast'
import { money } from '../lib/money'
import { install, useInstall } from '../offline/install'
import { clearOutbox, useUnsent } from '../offline/outbox'
import { LockSetting } from './LockSetting'
import { Notices } from './Notices'
import { Privacy } from './Privacy'

const cardDetail = ({ due_day, limit_cents }: Account) =>
  [due_day ? `Vence dia ${due_day}` : 'Informar vencimento', limit_cents && `limite ${money(limit_cents)}`].filter(Boolean).join(', ')

type Editing = Pick<ComponentProps<typeof NameDialog>, 'kind' | 'item'>

export function Settings({ user, now, notify }: { user: User; now: string; notify: (message: ToastMessage) => void }) {
  const accounts = useAccounts()
  const categories = useCategories()
  const signOut = useSignOut()
  const waiting = useUnsent(user.id)
  const { way } = useInstall()
  const [leaving, setLeaving] = useState(false)
  const [editing, setEditing] = useState<Editing | null>(null)

  const list = (kind: Editing['kind'], items: { id: string; name: string; detail?: string; icon?: Category['icon'] }[] | undefined, query: { isError: boolean; refetch: () => unknown }) =>
    items ? (
      <ul className="rows">
        {items.map((item) => (
          <li key={item.id}>
            <button className="row" onClick={() => setEditing({ kind, item })}>
              {item.icon && <Tile category={item.icon} />}
              <span>
                <b>{item.name}</b>
                {item.detail && <small>{item.detail}</small>}
              </span>
            </button>
          </li>
        ))}
      </ul>
    ) : (
      query.isError && <Failed retry={query.refetch} />
    )

  function leave() {
    if (waiting && !leaving) return setLeaving(true)
    signOut.mutate(undefined, { onSuccess: () => clearOutbox(user.id), onError: () => notify({ text: 'Não consegui sair. Tente de novo.' }) })
  }

  return (
    <>
      <header className="top">
        <h1>Ajustes</h1>
      </header>
      <div className="page">
        <section className="card">
          <div className="head">
            <h2>Contas</h2>
            <button className="link" onClick={() => setEditing({ kind: 'account' })}>Adicionar conta</button>
          </div>
          {list('account', accounts.data?.map((a) => ({ ...a, detail: a.kind === 'credit_card' ? cardDetail(a) : kindNames[a.kind] })), accounts)}
          {accounts.data?.length === 0 && <p className="soft">Nenhuma conta ainda.</p>}
        </section>
        <section className="card">
          <div className="head">
            <h2>Plano do ciclo</h2>
            <a className="link" href="#plano">Abrir</a>
          </div>
          <p className="soft">Renda, valor a guardar, gastos fixos e fechamento da fatura.</p>
        </section>
        <section className="card">
          <div className="head">
            <h2>Categorias</h2>
            <button className="link" onClick={() => setEditing({ kind: 'category' })}>Adicionar categoria</button>
          </div>
          {list('category', categories.data, categories)}
        </section>
        <LockSetting user={user} notify={notify} />
        <Notices notify={notify} />
        {way !== 'installed' && (
          <section className="card">
            <div className="head">
              <h2>Instalar o app</h2>
              {way === 'button' && <button className="link" onClick={() => void install()}>Instalar</button>}
            </div>
            <p className="soft">
              {way === 'button' && 'Abre direto da tela inicial, sem a barra do navegador.'}
              {way === 'ios' && iosSteps}
              {way === 'elsewhere' && 'O Comanda já está instalado neste aparelho. Abra pelo ícone amarelo, na lista de apps.'}
              {way === 'refused' && 'O navegador não ofereceu a instalação direta. No menu dele, toque em Instalar.'}
              {way === 'menu' && 'No menu do navegador, procure Instalar app ou Adicionar à tela inicial.'}
            </p>
          </section>
        )}
        <Privacy user={user} now={now} notify={notify} />
        <section className="card">
          <p className="soft">Usuário: {user.name}</p>
          {leaving && waiting > 0 && (
            <p className="late" role="alert">
              {waiting === 1 ? 'Uma mudança feita sem conexão ainda não foi enviada. Se sair agora, ela se perde.' : `${waiting} mudanças feitas sem conexão ainda não foram enviadas. Se sair agora, elas se perdem.`}
            </p>
          )}
          <button className="btn quiet" disabled={signOut.isPending} onClick={leave}>{leaving && waiting > 0 ? 'Sair mesmo assim' : 'Sair'}</button>
        </section>
      </div>
      {editing && <NameDialog {...editing} close={() => setEditing(null)} notify={notify} />}
    </>
  )
}
