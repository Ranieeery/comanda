import { useCallback, useEffect, useState, useSyncExternalStore } from 'react'

import type { Transaction, User } from './api/client'
import { useAccounts, useMe } from './api/queries'
import { Failed } from './components/Failed'
import { NameDialog } from './components/NameDialog'
import { Nav, type Screen } from './components/Nav'
import { Toast, type ToastMessage } from './components/Toast'
import { TransactionDialog } from './components/TransactionDialog'
import { monthOf, today } from './lib/dates'
import { Home } from './screens/Home'
import { ImportScreen } from './screens/ImportScreen'
import { Plans } from './screens/Plans'
import { Settings } from './screens/Settings'
import { SignIn } from './screens/SignIn'
import { Statement } from './screens/Statement'

export function App() {
  const me = useMe()
  if (me.isPending) return <main aria-busy="true" />
  if (me.data === undefined) return <main><Failed retry={me.refetch} /></main>
  return me.data ? <SignedIn user={me.data} /> : <SignIn />
}

const titles: Record<Screen, string> = { inicio: 'Início', extrato: 'Extrato', parcelas: 'Parcelas', importar: 'Importar', ajustes: 'Ajustes' }

function SignedIn({ user }: { user: User }) {
  const screen = useScreen()
  const now = today(user.timezone)
  const [month, setMonth] = useState(monthOf(now))
  const [editing, setEditing] = useState<Transaction | 'new' | null>(null)
  const [toast, setToast] = useState<ToastMessage | null>(null)
  const closeToast = useCallback(() => setToast(null), [])
  const accounts = useAccounts()

  useEffect(() => {
    document.title = `${titles[screen]} | Comanda`
    scrollTo(0, 0)
  }, [screen])

  const shared = { month, setMonth, now, edit: setEditing }
  return (
    <>
      <Nav screen={screen} add={() => setEditing('new')} />
      <main tabIndex={-1}>
        {screen === 'inicio' && <Home {...shared} />}
        {screen === 'extrato' && <Statement {...shared} />}
        {screen === 'parcelas' && <Plans now={now} notify={setToast} />}
        {screen === 'importar' && <ImportScreen now={now} notify={setToast} />}
        {screen === 'ajustes' && <Settings user={user} notify={setToast} />}
      </main>
      {editing &&
        (accounts.data?.length === 0 ? (
          <NameDialog kind="account" close={() => setEditing(null)} saved={() => setEditing('new')} notify={setToast} />
        ) : (
          <TransactionDialog
            transaction={editing === 'new' ? undefined : editing}
            now={now}
            close={() => setEditing(null)}
            saved={(day) => setMonth(monthOf(day))}
            notify={setToast}
          />
        ))}
      <Toast message={toast} close={closeToast} />
    </>
  )
}

function useScreen(): Screen {
  const hash = useSyncExternalStore(
    (changed) => {
      addEventListener('hashchange', changed)
      return () => removeEventListener('hashchange', changed)
    },
    () => location.hash.slice(1),
  )
  return hash in titles ? (hash as Screen) : 'inicio'
}
