import { useQueryClient } from '@tanstack/react-query'
import { useCallback, useEffect, useRef, useState, useSyncExternalStore } from 'react'

import { ApiError, type Transaction, type User } from './api/client'
import { cycleOf, forgetUser, isConfirmed, useAccounts, useCycle, useMe, usePush } from './api/queries'
import { CyclePicker } from './components/CyclePicker'
import { Failed } from './components/Failed'
import { InstallNote } from './components/InstallNote'
import { OfflineNote } from './components/OfflineNote'
import { NameDialog } from './components/NameDialog'
import { Nav, type Screen } from './components/Nav'
import { Toast, type ToastMessage } from './components/Toast'
import { type Preset, TransactionDialog } from './components/TransactionDialog'
import { today } from './lib/dates'
import { useHidden } from './lib/hidden'
import { useLocked, watchUse } from './offline/lock'
import { flush, type Pending, prune, useUnsent } from './offline/outbox'
import { Budget } from './screens/Budget'
import { Goals, GoalScreen } from './screens/Goals'
import { Home } from './screens/Home'
import { ImportScreen } from './screens/ImportScreen'
import { Invitation } from './screens/Invitation'
import { Invoices } from './screens/Invoices'
import { Locked } from './screens/Locked'
import { Outflows } from './screens/Outflows'
import { OwedScreen } from './screens/OwedScreen'
import { PastCycles } from './screens/PastCycles'
import { People } from './screens/People'
import { returnKey } from './screens/Privacy'
import { Settings } from './screens/Settings'
import { SignIn } from './screens/SignIn'
import { Statement } from './screens/Statement'
import { TabScreen } from './screens/TabScreen'

export function App() {
  const me = useMe()
  const locked = useLocked()
  useHidden() // every value on the screen follows it
  if (me.isPending) return <main aria-busy="true" />
  if (me.data === undefined) return <main><Failed retry={me.refetch} /></main>
  if (!me.data) return <SignIn />
  if (me.data.lock && locked) return <Locked user={me.data} />
  return <SignedIn key={me.data.id} user={me.data} readAt={me.dataUpdatedAt} />
}

const titles: Record<Screen, string> = {
  inicio: 'Início', extrato: 'Extrato', faturas: 'Faturas', importar: 'Importar', ajustes: 'Ajustes',
  plano: 'Plano do ciclo', saidas: 'O que sai da conta', ciclos: 'Ciclos anteriores',
  comandas: 'Comandas', comanda: 'Comanda', devo: 'Comanda', convite: 'Convite', metas: 'Metas', meta: 'Meta',
}

function SignedIn({ user, readAt }: { user: User; readAt: number }) {
  const [screen, id] = useScreen()
  const now = today(user.timezone)
  const [cycle, setCycle] = useState<string>() // undefined follows the current one
  const seen = useCycle(now, cycle)
  const current = useCycle(now).data?.id
  const go = (id: string) => setCycle(id === current ? undefined : id)
  const [editing, setEditing] = useState<Transaction | Preset | Pending | 'new' | null>(null)
  const [firstAccount, setFirstAccount] = useState<Preset | 'new' | null>(null) // what comes after it
  const [toast, setToast] = useState<ToastMessage | null>(null)
  const closeToast = useCallback(() => setToast(null), [])
  const accounts = useAccounts()
  useOutbox(user.id, readAt)
  useNewDay(now)
  usePush()
  useLock(!!user.lock)
  useEffect(() => { // back from the login that some actions ask for
    const back = sessionStorage.getItem(returnKey)
    sessionStorage.removeItem(returnKey)
    if (back) location.hash = back
  }, [])

  useEffect(() => {
    document.title = `${titles[screen]} | Comanda`
    scrollTo(0, 0)
  }, [screen, id])

  // Goes to where the transaction is, when it is out of the cycle on the screen.
  const show = (day: string) => {
    if (seen.data && (day < seen.data.from || day > seen.data.to)) void cycleOf(day).then(go, () => {})
  }

  // The first thing to record is an account.
  const edit = (what: Transaction | Preset | Pending | 'new') => {
    if (accounts.data?.length === 0 && (what === 'new' || 'cents' in what)) setFirstAccount(what)
    else setEditing(what)
  }

  const shared = { seen, now, edit, picker: <CyclePicker cycle={seen.data} id={cycle} go={go} now={now} /> }
  return (
    <>
      <Nav screen={screen} add={() => edit('new')} />
      <main tabIndex={-1}>
        <OfflineNote since={seen.dataUpdatedAt} timezone={user.timezone} now={now} />
        {screen === 'inicio' && <Home {...shared} notify={setToast} />}
        {screen === 'extrato' && <Statement key={id} {...shared} category={id} />}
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
        {screen === 'devo' && <OwedScreen key={id} id={id} now={now} notify={setToast} />}
        {screen === 'convite' && <Invitation key={id} code={id} now={now} notify={setToast} />}
        {screen === 'metas' && <Goals now={now} notify={setToast} />}
        {screen === 'meta' && <GoalScreen key={id} id={id} now={now} notify={setToast} spend={edit} />}
        {screen === 'faturas' && <Invoices key={id} now={now} month={id} go={go} notify={setToast} />}
        {screen === 'importar' && <ImportScreen now={now} notify={setToast} />}
        {screen === 'ajustes' && <Settings user={user} now={now} notify={setToast} />}
      </main>
      {firstAccount && (
        <NameDialog kind="account" close={() => setFirstAccount(null)} saved={() => setEditing(firstAccount)} notify={setToast} />
      )}
      {editing && (
        <TransactionDialog
          transaction={editing !== 'new' && 'id' in editing ? editing : undefined}
          preset={editing !== 'new' && 'cents' in editing ? editing : undefined}
          draft={editing !== 'new' && 'body' in editing ? editing : undefined}
          user={user.id}
          now={now}
          close={() => setEditing(null)}
          saved={show}
          notify={setToast}
        />
      )}
      {screen !== 'importar' && <InstallNote />}
      <Toast message={toast} close={closeToast} />
    </>
  )
}

/** Sends what was recorded without a connection, as soon as there seems to be one. */
function useOutbox(user: string, readAt: number) {
  const client = useQueryClient()
  const waiting = useUnsent(user)
  const send = useCallback(() => {
    if (!isConfirmed(user)) return // it goes when the service says who this is
    flush(user).then(
      async (sent) => {
        if (sent) await client.invalidateQueries()
        prune(client.getQueryState(['cycle', undefined])?.dataUpdatedAt ?? 0)
      },
      (error: unknown) => {
        if (error instanceof ApiError && error.status === 401) forgetUser()
      },
    )
  }, [client, user])
  useEffect(() => {
    const seen = () => document.visibilityState === 'visible' && send()
    send()
    addEventListener('online', send)
    document.addEventListener('visibilitychange', seen)
    const timer = waiting ? setInterval(seen, 20_000) : undefined
    return () => {
      removeEventListener('online', send)
      document.removeEventListener('visibilitychange', seen)
      clearInterval(timer)
    }
  }, [send, waiting, readAt])
}

/** Asking who this is tells the service that the app is in use. */
function useLock(on: boolean) {
  const client = useQueryClient()
  useEffect(() => (on ? watchUse(() => void client.refetchQueries({ queryKey: ['me'] })) : undefined), [client, on])
}

/** The cycle and what is late depend on the day. */
function useNewDay(now: string) {
  const client = useQueryClient()
  const day = useRef(now)
  useEffect(() => {
    if (day.current !== now) void client.invalidateQueries()
    day.current = now
  }, [client, now])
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
