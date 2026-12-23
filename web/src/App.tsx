import { useCallback, useEffect, useState, useSyncExternalStore } from 'react'

import type { Transaction, User } from './api/client'
import { cycleOf, useAccounts, useCycle, useMe } from './api/queries'
import { CyclePicker } from './components/CyclePicker'
import { Failed } from './components/Failed'
import { NameDialog } from './components/NameDialog'
import { Nav, type Screen } from './components/Nav'
import { Toast, type ToastMessage } from './components/Toast'
import { type Preset, TransactionDialog } from './components/TransactionDialog'
import { today } from './lib/dates'
import { Budget } from './screens/Budget'
import { Home } from './screens/Home'
import { ImportScreen } from './screens/ImportScreen'
import { Outflows } from './screens/Outflows'
import { PastCycles } from './screens/PastCycles'
import { People } from './screens/People'
import { Plans } from './screens/Plans'
import { Settings } from './screens/Settings'
import { SignIn } from './screens/SignIn'
import { Statement } from './screens/Statement'
import { TabScreen } from './screens/TabScreen'

export function App() {
  const me = useMe()
  if (me.isPending) return <main aria-busy="true" />
  if (me.data === undefined) return <main><Failed retry={me.refetch} /></main>
  return me.data ? <SignedIn user={me.data} /> : <SignIn />
}

const titles: Record<Screen, string> = {
  inicio: 'Início', extrato: 'Extrato', parcelas: 'Parcelas', importar: 'Importar', ajustes: 'Ajustes',
  plano: 'Plano do ciclo', saidas: 'O que sai da conta', ciclos: 'Ciclos anteriores',
  comandas: 'Comandas', comanda: 'Comanda',
}

function SignedIn({ user }: { user: User }) {
  const [screen, id] = useScreen()
  const now = today(user.timezone)
  const [cycle, setCycle] = useState<string>() // undefined follows the current one
  const seen = useCycle(now, cycle)
  const current = useCycle(now).data?.id
  const go = (id: string) => setCycle(id === current ? undefined : id)
  const [editing, setEditing] = useState<Transaction | Preset | 'new' | null>(null)
  const [firstAccount, setFirstAccount] = useState<Preset | 'new' | null>(null) // what comes after it
  const [toast, setToast] = useState<ToastMessage | null>(null)
  const closeToast = useCallback(() => setToast(null), [])
  const accounts = useAccounts()

  useEffect(() => {
    document.title = `${titles[screen]} | Comanda`
    scrollTo(0, 0)
  }, [screen, id])

  // Goes to where the transaction is, when it is out of the cycle on the screen.
  const show = (day: string) => {
    if (seen.data && (day < seen.data.from || day > seen.data.to)) void cycleOf(day).then(go, () => {})
  }

  // The first thing to record is an account.
  const edit = (what: Transaction | Preset | 'new') => {
    if (accounts.data?.length === 0 && (what === 'new' || !('id' in what))) setFirstAccount(what)
    else setEditing(what)
  }

  const shared = { seen, now, edit, picker: <CyclePicker cycle={seen.data} id={cycle} go={go} now={now} /> }
  return (
    <>
      <Nav screen={screen} add={() => edit('new')} />
      <main tabIndex={-1}>
        {screen === 'inicio' && <Home {...shared} notify={setToast} />}
        {screen === 'extrato' && <Statement {...shared} />}
        {screen === 'plano' && <Budget now={now} notify={setToast} />}
        {screen === 'saidas' && <Outflows now={now} />}
        {screen === 'ciclos' && (
          <PastCycles
            now={now}
            go={(id) => {
              go(id)
              location.hash = 'inicio'
            }}
          />
        )}
        {screen === 'comandas' && <People now={now} notify={setToast} />}
        {screen === 'comanda' && <TabScreen key={id} id={id} now={now} add={edit} notify={setToast} />}
        {screen === 'parcelas' && <Plans now={now} notify={setToast} />}
        {screen === 'importar' && <ImportScreen now={now} notify={setToast} />}
        {screen === 'ajustes' && <Settings user={user} notify={setToast} />}
      </main>
      {firstAccount && (
        <NameDialog kind="account" close={() => setFirstAccount(null)} saved={() => setEditing(firstAccount)} notify={setToast} />
      )}
      {editing && (
        <TransactionDialog
          transaction={editing !== 'new' && 'id' in editing ? editing : undefined}
          preset={editing !== 'new' && !('id' in editing) ? editing : undefined}
          now={now}
          close={() => setEditing(null)}
          saved={show}
          notify={setToast}
        />
      )}
      <Toast message={toast} close={closeToast} />
    </>
  )
}

/** The screen in the address, and what it shows: #comanda/ID. */
function useScreen(): [Screen, string] {
  const hash = useSyncExternalStore(
    (changed) => {
      addEventListener('hashchange', changed)
      return () => removeEventListener('hashchange', changed)
    },
    () => location.hash.slice(1),
  )
  const [screen = '', id = ''] = hash.split('/')
  return [Object.hasOwn(titles, screen) ? (screen as Screen) : 'inicio', id]
}
