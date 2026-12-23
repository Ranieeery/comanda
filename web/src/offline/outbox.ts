import { useMemo, useSyncExternalStore } from 'react'

import { api, ApiError, type NewPlan, type NewTransaction, send } from '../api/client'

type Entry = { kind: 'transaction'; body: NewTransaction } | { kind: 'plan'; body: NewPlan }

/** What to record. An attempt with other content may have reached the service without an answer,
 * so it is removed first. */
export type Delivery = Entry & { removes: { kind: Entry['kind']; id: string }[] }

/** Something recorded without a connection, kept in this device until the service has it.
 * After that, `sent` keeps it in the numbers until they are read again. */
export type Pending = Delivery & { user: string; refused?: boolean; sent?: number }
/** Given up, but the service may have it. */
type Discarded = { kind: 'none'; removes: Delivery['removes']; user: string; sent?: undefined; refused?: undefined }
type Stored = Pending | Discarded

const key = 'comanda.outbox'
const listeners = new Set<() => void>()

const read = (): Stored[] => {
  try {
    return JSON.parse(localStorage.getItem(key) ?? '[]')
  } catch {
    return []
  }
}
function write(change: (all: Stored[]) => Stored[]) {
  localStorage.setItem(key, JSON.stringify(change(read()))) // throws when there is no space
  listeners.forEach((changed) => changed())
}
const idOf = (entry: Stored) => (entry.kind === 'none' ? entry.removes[0]!.id : entry.body.id)
const same = (a: Stored, b: Stored) => JSON.stringify(a) === JSON.stringify(b)

/** Keeps a new entry, or another version of one that is waiting. */
export const keep = (entry: Pending, replaced?: Pending) =>
  write((all) => [...all.filter((e) => idOf(e) !== entry.body.id && (!replaced || idOf(e) !== replaced.body.id)), entry])

/** The service has it, or another version of it. */
export const settled = (entry: Pending) => write((all) => all.filter((e) => idOf(e) !== entry.body.id))

/** Gives up an entry, also in the service if it got there. */
export const discard = (entry: Pending) =>
  write((all) => [
    ...all.filter((e) => idOf(e) !== entry.body.id),
    { kind: 'none', user: entry.user, removes: [{ kind: entry.kind, id: entry.body.id }, ...entry.removes] },
  ])

export const clearOutbox = (user: string) => write((all) => all.filter((e) => e.user !== user))

/** Forgets what was sent before the numbers were last read. */
export const prune = (readAt: number) => {
  if (read().some((e) => e.sent && e.sent < readAt)) write((all) => all.filter((e) => !e.sent || e.sent >= readAt))
}

function useStored(user?: string) {
  const raw = useSyncExternalStore(
    (changed) => {
      const elsewhere = (event: StorageEvent) => event.key === key && changed()
      listeners.add(changed)
      addEventListener('storage', elsewhere) // another tab
      return () => {
        listeners.delete(changed)
        removeEventListener('storage', elsewhere)
      }
    },
    () => localStorage.getItem(key),
  )
  return useMemo(() => read().filter((e) => e.user === user), [raw, user])
}

/** What the service does not have yet, oldest first. */
export function usePending(user?: string) {
  const all = useStored(user)
  return useMemo(() => all.filter((e): e is Pending => e.kind !== 'none' && !e.sent), [all])
}

/** What the numbers read at a moment do not have. */
export function useMissing(user: string | undefined, readAt: number) {
  const all = useStored(user)
  return useMemo(() => all.filter((e): e is Pending => e.kind !== 'none' && (!e.sent || e.sent > readAt)), [all, readAt])
}

/** How many changes would be lost without this device, including what was given up. */
export const useUnsent = (user: string) => useStored(user).filter((e) => !e.sent).length

const unless = (status: number) => (error: unknown) => {
  if (!(error instanceof ApiError && error.status === status)) throw error
}

export async function deliver(entry: Delivery) {
  await clean(entry.removes)
  const sent = entry.kind === 'plan' ? send(api.POST('/api/plans', { body: entry.body })) : send(api.POST('/api/transactions', { body: entry.body }))
  await sent.catch(unless(410)) // recorded, and then deleted on another device
}

async function clean(removes: Delivery['removes']) {
  for (const { kind, id } of removes) {
    const params = { path: { id } }
    await (kind === 'plan' ? send(api.DELETE('/api/plans/{id}', { params })) : send(api.DELETE('/api/transactions/{id}', { params }))).catch(unless(404))
  }
}

/** Whether it is worth trying again later: the service did not answer, or not to this session, or
 * the app is locked. */
export const canWait = (error: unknown) => error instanceof ApiError && [0, 401, 423].includes(error.status)

/** Whether the service will not take it as it is. */
export const isRefused = (error: unknown) => error instanceof ApiError && error.status >= 400 && error.status < 500 && ![401, 423, 429].includes(error.status)

let editing: string | undefined
/** While the person corrects an entry, it does not go. */
export const hold = (id?: string) => void (editing = id)

/** One at a time, among all the tabs. */
const inTurn = <T>(work: () => Promise<T>): Promise<T> => navigator.locks.request(key, work) as Promise<T>

/** Sends another version of an entry, after what is being sent now. */
export const redeliver = (entry: Delivery) => inTurn(() => deliver(entry))

let waitingForTurn = false

/** Sends what is waiting, in order. Returns how many entries the service took. */
export async function flush(user: string): Promise<number> {
  if (waitingForTurn) return 0
  waitingForTurn = true
  try {
    return await inTurn(() => sendAll(user))
  } finally {
    waitingForTurn = false
  }
}

async function sendAll(user: string) {
  let sent = 0
  for (const id of read().filter((e) => e.user === user).map(idOf)) {
    // It may have been corrected or given up while the ones before it were going.
    const entry = read().find((e) => idOf(e) === id)
    if (!entry || id === editing || entry.refused || entry.sent) continue
    const after = (change: (e: Pending) => Stored | null) =>
      write((all) => all.flatMap((e) => (!same(e, entry) ? [e] : e.kind === 'none' ? [] : (change(e) ?? []))))
    try {
      await (entry.kind === 'none' ? clean(entry.removes) : deliver(entry))
    } catch (error) {
      if (error instanceof ApiError && error.status === 401) throw error
      if (!isRefused(error) || entry.kind === 'none') return sent // later
      after((e) => ({ ...e, refused: true }))
      continue
    }
    after((e) => ({ ...e, sent: Date.now() }))
    sent++
  }
  return sent
}
