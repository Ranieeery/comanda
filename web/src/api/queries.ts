import { MutationCache, QueryCache, QueryClient, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useCallback, useEffect, useMemo, useRef } from 'react'

import { shiftDay } from '../lib/dates'
import { withPending } from '../lib/pending'
import { clearOutbox, deliver, type Delivery, redeliver, useMissing } from '../offline/outbox'
import { askKey, createKey, lockApp, openApp } from '../offline/lock'
import { canNotify, subscribe, subscription, unsubscribe } from '../offline/push'
import { forgetData } from '../offline/saved'
import { type Account, api, ApiError, type Category, type Cycle, type CyclePlan, type FixedInput, type GoalInput, type NewImport, type NewTransaction, send, type User } from './client'

/** Goes back to the sign-in screen, without the data of who was there. */
export function forgetUser() {
  confirmed = undefined
  queryClient.setQueryData(['me'], null)
  forgetTheRest()
  forgetData()
}
const forgetTheRest = () => queryClient.removeQueries({ predicate: (query) => !['me', 'methods'].includes(query.queryKey[0] as string) })

/** Who the service said that is signed in. What was saved in the device may be of someone else. */
let confirmed: string | undefined
export const isConfirmed = (user: string) => confirmed === user

const signedOut = (error: Error) => {
  if (error instanceof ApiError && error.status === 401) forgetUser()
  if (error instanceof ApiError && error.status === 423) lockApp()
}

// Data is read again whenever the app comes back to the screen, so that a purchase recorded on
// the phone shows up on the computer.
export const queryClient: QueryClient = new QueryClient({
  queryCache: new QueryCache({ onError: signedOut }),
  mutationCache: new MutationCache({ onError: signedOut }),
  // Without a connection, fail at once instead of waiting for it in silence.
  defaultOptions: {
    mutations: { networkMode: 'always' },
    queries: {
      networkMode: 'always',
      refetchOnReconnect: true,
      gcTime: 24 * 60 * 60 * 1000, // what was seen stays for when there is no connection
      retry: (failures, error) => failures < 2 && error instanceof ApiError && (error.status === 0 || error.status >= 500),
    },
  },
})

/** null means signed out. */
export const useMe = () =>
  useQuery({
    queryKey: ['me'],
    queryFn: () =>
      send<User>(api.GET('/api/me')).then(
        (user) => {
          const before = queryClient.getQueryData<User | null>(['me'])
          if (before && before.id !== user.id) forgetTheRest()
          confirmed = user.id
          if (user.locked) lockApp()
          return user
        },
        (error: unknown) => {
          if (error instanceof ApiError && error.status === 401) {
            forgetUser()
            return null
          }
          throw error
        },
      ),
  })

export const useAccounts = () => useQuery({ queryKey: ['accounts'], queryFn: () => send(api.GET('/api/accounts')) })
export const useCategories = () => useQuery({ queryKey: ['categories'], queryFn: () => send(api.GET('/api/categories')) })

/** The cycle that has today, or another one by its ID, with what is still waiting in this device.
 *
 * None of the keys has the day, so that tomorrow, without a connection, there is still
 * something to show. The app reads everything again when the day changes. */
export function useCycle(today: string, id?: string) {
  const query = useQuery({ queryKey: ['cycle', id], queryFn: () => send(api.GET('/api/cycle', { params: { query: { today, id } } })) })
  const pending = useMissing(useMe().data?.id, query.dataUpdatedAt)
  const data = useMemo(() => query.data && withPending(query.data, pending), [query.data, pending])
  return { ...query, data }
}
export const usePastCycles = (today: string) =>
  useQuery({ queryKey: ['past'], queryFn: () => send(api.GET('/api/cycles/past', { params: { query: { today } } })) })
/** The ID of the cycle that has a day. */
export const cycleOf = (day: string) => send(api.GET('/api/cycle', { params: { query: { today: day } } })).then((cycle) => cycle.id)

export const useTransactions = (cycle?: string) =>
  useQuery({
    queryKey: ['transactions', cycle],
    enabled: !!cycle,
    queryFn: () => send(api.GET('/api/transactions', { params: { query: { cycle } } })),
  })

/** What happened in the last year, to search in it. */
export const useLastYear = (today: string, enabled: boolean) =>
  useQuery({
    queryKey: ['search'],
    enabled,
    queryFn: () => send(api.GET('/api/transactions', { params: { query: { from: shiftDay(today, -365), to: today } } })),
  })

/** Almost everything depends on everything else: a purchase changes the cycle, the card and the
 * instalments. Only what is on the screen is read again at once.
 *
 * What `mutate` is given to do at the end is lost if the component goes away with the change, as a
 * card that was answered does. There, wait for `mutateAsync`. */
function useChange<In, Out>(change: (input: In) => Promise<Out>) {
  const client = useQueryClient()
  return useMutation({
    mutationFn: change,
    onSuccess: () => client.invalidateQueries(),
    // The service may have made the change even when the answer is lost, and a refusal often
    // means that something was changed on another device.
    onError: () => void client.invalidateQueries(),
  })
}

export const useMethods = () => useQuery({ queryKey: ['methods'], queryFn: () => send(api.GET('/api/auth/methods')) })
export const useSignIn = () => useChange(() => send(api.POST('/api/auth/local')))
/** The next person starts at the home screen. */
const leave = () => {
  unsubscribe().catch(() => {}) // the service already forgot this device
  location.hash = ''
  forgetUser()
}
export const useSignOut = () => useMutation({ mutationFn: () => send(api.POST('/api/auth/logout')), onSuccess: leave })
/** `again` is for another version of an entry that was waiting in this device. */
export const useDeliver = () => useChange(({ entry, again }: { entry: Delivery; again: boolean }) => (again ? redeliver(entry) : deliver(entry)))

/** Purchases in instalments that still have one from this cycle on. */
export const usePlans = (cycle?: Cycle) =>
  useQuery({
    queryKey: ['plans', cycle?.id, cycle?.from],
    enabled: !!cycle,
    queryFn: async () => {
      // The bank may put in an invoice what is dated some days before it opens.
      const plans = await send(api.GET('/api/plans', { params: { query: { from: shiftDay(cycle!.from, -40) } } }))
      return plans.filter((p) => p.installments.some((i) => i.cycle >= cycle!.id || i.missing))
    },
  })
export const useImports = () => useQuery({ queryKey: ['imports'], queryFn: () => send(api.GET('/api/imports')) })

/** Undoes a deletion. */
export const useRestoreTransaction = () =>
  useChange((body: NewTransaction) => send(api.POST('/api/transactions', { params: { query: { restore: true } }, body })))
export const useUpdateTransaction = () =>
  useChange(({ id, ...body }: NewTransaction) => send(api.PUT('/api/transactions/{id}', { params: { path: { id } }, body })))
export const useDeleteTransaction = () => useChange((id: string) => send(api.DELETE('/api/transactions/{id}', { params: { path: { id } } })))

export const useDeletePlan = () => useChange((id: string) => send(api.DELETE('/api/plans/{id}', { params: { path: { id } } })))
export const useEndPlan = () =>
  useChange(({ id, after }: { id: string; after: string }) =>
    send(api.DELETE('/api/plans/{id}/expected', { params: { path: { id }, query: { after } } })))

/** What was last chosen for the same store. A failure only means no suggestion. */
export const suggest = (description: string, date: string) =>
  send(api.GET('/api/suggestion', { params: { query: { description, date } } })).catch(() => ({ category_id: null, fixed_id: null, person_id: null }))

/** Sent as it is, because the file may not be UTF-8. */
const asFile = (file: File) => ({
  headers: { 'Content-Type': 'application/x-ofx' },
  body: file as unknown as string,
  bodySerializer: (body: string) => body as unknown as BodyInit,
})
export const useReviewImport = () =>
  useMutation({
    mutationFn: ({ file, account }: { file: File; account?: string }) =>
      send(
        api.POST('/api/imports/review', {
          params: { query: { account_id: account } },
          ...asFile(file),
        }),
      ),
  })
export const useForecast = () =>
  useChange(({ file, account, keep }: { file: File; account: string; keep: string[] }) =>
    send(api.POST('/api/forecast', { params: { query: { account_id: account, keep } }, ...asFile(file) })))
export const useImport = () => useChange((body: NewImport) => send(api.POST('/api/imports', { body })))
export const useUndoImport = () => useChange((id: string) => send(api.DELETE('/api/imports/{id}', { params: { path: { id } } })))

export const useCreateAccount = () => useChange((body: Pick<Account, 'kind' | 'name'>) => send(api.POST('/api/accounts', { body })))
export const useRenameAccount = () =>
  useChange(({ id, name }: { id: string; name: string }) => send(api.PUT('/api/accounts/{id}', { params: { path: { id } }, body: { name } })))
export const useSetCard = () =>
  useChange(({ id, ...body }: Pick<Account, 'id' | 'due_day' | 'limit_cents'>) =>
    send(api.PUT('/api/accounts/{id}/card', { params: { path: { id } }, body })))
export const useDeleteAccount = () => useChange((id: string) => send(api.DELETE('/api/accounts/{id}', { params: { path: { id } } })))

export const useCreateCategory = () => useChange((body: Pick<Category, 'name' | 'icon'>) => send(api.POST('/api/categories', { body })))
export const useUpdateCategory = () =>
  useChange(({ id, ...body }: Category) => send(api.PUT('/api/categories/{id}', { params: { path: { id } }, body })))
export const useDeleteCategory = () =>
  useChange((id: string) => send(api.DELETE('/api/categories/{id}', { params: { path: { id } } })))

export const useSetPlan = () =>
  useChange(({ cycle, ...body }: CyclePlan & { cycle: string }) => send(api.PUT('/api/cycles/{cycle}/plan', { params: { path: { cycle } }, body })))
export const useSetClosing = () =>
  useChange(({ cycle, closes }: { cycle: string; closes: string }) =>
    send(api.PUT('/api/cycles/{cycle}/closing', { params: { path: { cycle } }, body: { closes } })))
export const useCreateFixed = () => useChange((body: FixedInput & { id: string }) => send(api.POST('/api/fixed', { body })))
export const useUpdateFixed = () =>
  useChange(({ id, ...body }: FixedInput & { id: string }) => send(api.PUT('/api/fixed/{id}', { params: { path: { id } }, body })))
export const useEndFixed = () =>
  useChange(({ id, from }: { id: string; from: string }) => send(api.DELETE('/api/fixed/{id}', { params: { path: { id }, query: { from } } })))

/** What was saved, and what for. */
export const useGoals = (today: string) =>
  useQuery({ queryKey: ['goals'], queryFn: () => send(api.GET('/api/goals', { params: { query: { today } } })) })
export const useCreateGoal = () => useChange((body: GoalInput & { id: string }) => send(api.POST('/api/goals', { body })))
export const useUpdateGoal = () =>
  useChange(({ id, ...body }: GoalInput & { id: string }) => send(api.PUT('/api/goals/{id}', { params: { path: { id } }, body })))
export const useDeleteGoal = () => useChange((id: string) => send(api.DELETE('/api/goals/{id}', { params: { path: { id } } })))
export const useMoveGoals = () =>
  useChange((body: { id: string; today: string; moves: { goal_id: string; amount_cents: number }[] }) => send(api.POST('/api/goals/moves', { body })))
export const useLeaveWithoutGoal = () => useChange((cycle: string) => send(api.PUT('/api/goals/seen', { body: { cycle } })))

/** Everyone with a tab, and what each one owes. */
export const usePeople = (today: string) =>
  useQuery({ queryKey: ['people'], queryFn: () => send(api.GET('/api/people', { params: { query: { today } } })) })
export const useTab = (id: string, today: string) =>
  useQuery({ queryKey: ['tab', id], queryFn: () => send(api.GET('/api/people/{id}', { params: { path: { id }, query: { today } } })) })
export const useCreatePerson = (today: string) =>
  useChange((name: string) => send(api.POST('/api/people', { params: { query: { today } }, body: { name } })))
export const useUpdatePerson = (today: string) =>
  useChange(({ id, ...body }: { id: string; name: string; closed: boolean }) =>
    send(api.PUT('/api/people/{id}', { params: { path: { id }, query: { today } }, body })))
export const useDeletePerson = () => useChange((id: string) => send(api.DELETE('/api/people/{id}', { params: { path: { id } } })))

type ClaimAnswer = { id: string; received: boolean; transaction_id: string | null; account_id: string | null; description: string }

export const useInvite = () => useChange((id: string) => send(api.POST('/api/people/{id}/invitation', { params: { path: { id } } })))
export const useUnlink = () => useChange((id: string) => send(api.DELETE('/api/people/{id}/link', { params: { path: { id } } })))
export const useAnswerClaim = () =>
  useChange(({ person, ...body }: ClaimAnswer & { person: string }) => send(api.PUT('/api/people/{id}/claim', { params: { path: { id: person } }, body })))

export const useShowAmounts = () =>
  useChange(({ person, today }: { person: string; today: string }) => send(api.PUT('/api/people/{id}/shown', { params: { path: { id: person } }, body: { today } })))

/** The tabs that others have for the user. */
export const useOwed = (today: string) =>
  useQuery({ queryKey: ['owed'], queryFn: () => send(api.GET('/api/owed', { params: { query: { today } } })) })
export const useOwedTab = (id: string, today: string) =>
  useQuery({ queryKey: ['owed-tab', id], queryFn: () => send(api.GET('/api/owed/{id}', { params: { path: { id }, query: { today } } })) })
/** Who invites. Asked again each time, because it may have expired. */
export const useInvitation = (code: string) =>
  useQuery({ queryKey: ['invitation', code], enabled: !!code, gcTime: 0, queryFn: () => send(api.POST('/api/invitations/preview', { body: { code } })) })
export const useAcceptInvitation = () =>
  useChange((body: { code: string; counts: boolean; hides: boolean; today: string }) => send(api.POST('/api/invitations/accept', { body })))
export const useSetCounting = () =>
  useChange(({ id, ...body }: { id: string; counts: boolean; today: string }) => send(api.PUT('/api/owed/{id}', { params: { path: { id } }, body })))
export const useSetHiding = () =>
  useChange(({ id, hides }: { id: string; hides: boolean }) => send(api.PUT('/api/owed/{id}/hiding', { params: { path: { id } }, body: { hides } })))
export const useLeaveOwed = () => useChange((id: string) => send(api.DELETE('/api/owed/{id}', { params: { path: { id } } })))
/** Only the list is read again, so that the marks stay while the person looks at them. */
export function useSeeOwed() {
  const client = useQueryClient()
  return useMutation({
    mutationFn: (id: string) => send(api.PUT('/api/owed/{id}/seen', { params: { path: { id } } })),
    onSuccess: () => client.invalidateQueries({ queryKey: ['owed'] }),
  })
}
/** The claim goes first: if the second one fails, trying again repeats both with the same IDs. */
export const useClaim = () =>
  useChange(async ({ tab, claim, pix }: { tab: string; claim: { id: string; amount_cents: number; date: string }; pix?: NewTransaction }) => {
    await send(api.PUT('/api/owed/{id}/claim', { params: { path: { id: tab } }, body: claim }))
    if (pix) await send(api.POST('/api/transactions', { body: pix }))
  })
export const useDropClaim = () => useChange((id: string) => send(api.DELETE('/api/owed/{id}/claim', { params: { path: { id } } })))

/** The notifications of this device. The browser may have changed the address, or the person may
 * have signed in again: then the service needs to know it. */
export const usePush = () =>
  useQuery({
    queryKey: ['push'],
    enabled: canNotify,
    queryFn: async () => {
      const { key, endpoint } = await send(api.GET('/api/push'))
      const here = Notification.permission === 'granted' ? await subscription(key) : null
      if (here && here.endpoint !== endpoint) await send(api.PUT('/api/push', { body: here }))
      return { key, on: !!here }
    },
  })
/** Turns them on with the key, or off with null. Gives false when the browser does not allow it. */
export const useNotices = () =>
  useChange(async (key: string | null) => {
    if (key === null) {
      // The browser first: usePush gives to the service whatever the browser has, so in the other
      // order a screen that reads it in between would turn them on again.
      await unsubscribe()
      await send(api.DELETE('/api/push'))
      return true
    }
    const here = await subscribe(key)
    if (!here) return false
    try {
      await send(api.PUT('/api/push', { body: here }))
      await send(api.POST('/api/push/test'))
    } catch (error) {
      await unsubscribe() // the button would say that they are on
      throw error
    }
    return true
  })

/** Opens the app with the fingerprint, or what the device has. Without a connection only this
 * device checks it, and the service asks again later. */
export function useUnlock(credential: string) {
  const away = (error: unknown) => {
    if (!(error instanceof ApiError && (error.status === 0 || error.status >= 500))) throw error
    return null
  }
  // Asked for ahead, because some browsers only show the question right after a touch.
  const next = useRef<{ at: number; challenge: Promise<string | null> }>(undefined)
  const prepare = useCallback(() => {
    const challenge = send(api.POST('/api/lock/challenge')).then((asked) => asked.challenge).catch(away)
    challenge.catch(() => {}) // told when it is used
    next.current = { at: Date.now(), challenge }
    return next.current
  }, [])
  useEffect(() => void prepare(), [prepare])
  return useChange(async () => {
    const ready = next.current && Date.now() - next.current.at < 4 * 60 * 1000 ? next.current : prepare()
    next.current = undefined // it works once
    try {
      const challenge = await ready.challenge
      const answer = await askKey(credential, challenge)
      if (challenge) await send(api.POST('/api/lock/open', { body: answer })).catch(away)
    } catch (error) {
      prepare()
      throw error
    }
    openApp()
  })
}
export const useSetLock = (user: User) =>
  useChange(async (on: boolean) => {
    if (on) {
      const { challenge } = await send(api.POST('/api/lock/challenge'))
      await send(api.PUT('/api/lock', { body: await createKey(challenge, user.name) }))
      openApp()
    } else await send(api.DELETE('/api/lock'))
  })

export const useDevices = () => useQuery({ queryKey: ['devices'], queryFn: () => send(api.GET('/api/sessions')) })
export const useEndDevice = () => useChange((id: string) => send(api.DELETE('/api/sessions/{id}', { params: { path: { id } } })))
export const exportFile = (format: 'json' | 'csv') =>
  send<Blob>(api.GET('/api/export', { params: { query: { format } }, parseAs: 'blob' }) as Promise<{ data?: Blob; error?: unknown; response: Response }>)
export const useClearRecords = (id: string) =>
  useChange(async () => {
    await send(api.DELETE('/api/records'))
    clearOutbox(id) // what waits in this device was also recorded
  })
export const useDeleteUser = (id: string) =>
  useMutation({
    mutationFn: () => send(api.DELETE('/api/me')),
    onSuccess: () => {
      clearOutbox(id)
      leave()
    },
  })
