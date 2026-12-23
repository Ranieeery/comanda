import { type ComponentProps, useState } from 'react'

import type { Account, User } from '../api/client'
import { useAccounts, useCategories, useSignOut } from '../api/queries'
import { Failed } from '../components/Failed'
import { kindNames, NameDialog } from '../components/NameDialog'
import type { ToastMessage } from '../components/Toast'
import { money } from '../lib/money'

const cardDetail = ({ due_day, limit_cents }: Account) =>
  [due_day ? `Vence dia ${due_day}` : 'Informar vencimento', limit_cents && `limite ${money(limit_cents)}`].filter(Boolean).join(', ')

type Editing = Pick<ComponentProps<typeof NameDialog>, 'kind' | 'item'>

export function Settings({ user, notify }: { user: User; notify: (message: ToastMessage) => void }) {
  const accounts = useAccounts()
  const categories = useCategories()
  const signOut = useSignOut()
  const [editing, setEditing] = useState<Editing | null>(null)

  const list = (kind: Editing['kind'], items: { id: string; name: string; detail?: string }[] | undefined, query: { isError: boolean; refetch: () => unknown }) =>
    items ? (
      <ul className="rows">
        {items.map((item) => (
          <li key={item.id}>
            <button className="row" onClick={() => setEditing({ kind, item })}>
              <b>{item.name}</b>
              {item.detail && <span className="soft">{item.detail}</span>}
            </button>
          </li>
        ))}
      </ul>
    ) : (
      query.isError && <Failed retry={query.refetch} />
    )

  return (
    <>
      <header className="top">
        <h1>Ajustes</h1>
      </header>
      <div className="page">
        <section>
          <div className="head">
            <h2>Contas</h2>
            <button className="link" onClick={() => setEditing({ kind: 'account' })}>Adicionar conta</button>
          </div>
          {list('account', accounts.data?.map((a) => ({ ...a, detail: a.kind === 'credit_card' ? cardDetail(a) : kindNames[a.kind] })), accounts)}
          {accounts.data?.length === 0 && <p className="soft">Nenhuma conta ainda.</p>}
        </section>
        <section className="block">
          <div className="head">
            <h2>Plano do ciclo</h2>
            <a className="link" href="#plano">Abrir</a>
          </div>
          <p className="soft">Renda, valor a guardar, gastos fixos e fechamento da fatura.</p>
        </section>
        <section className="block">
          <div className="head">
            <h2>Categorias</h2>
            <button className="link" onClick={() => setEditing({ kind: 'category' })}>Adicionar categoria</button>
          </div>
          {list('category', categories.data, categories)}
        </section>
        <section className="block">
          <p className="soft">Usuário: {user.name}</p>
          <button className="btn quiet" disabled={signOut.isPending} onClick={() => signOut.mutate(undefined, { onError: () => notify({ text: 'Não consegui sair. Tente de novo.' }) })}>
            Sair
          </button>
        </section>
      </div>
      {editing && <NameDialog {...editing} close={() => setEditing(null)} notify={notify} />}
    </>
  )
}
