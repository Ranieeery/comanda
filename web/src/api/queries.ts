import { MutationCache, QueryCache, QueryClient, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'

import { shiftDay } from '../lib/dates'
import { type Account, api, ApiError, type Cycle, type CyclePlan, type FixedInput, type NewImport, type NewPlan, type NewTransaction, send, type User } from './client'

/** Goes back to the sign-in screen, without the data of who was there. */
function forgetUser() {
  queryClient.setQueryData(['me'], null)
  queryClient.removeQueries({ predicate: (query) => !['me', 'methods'].includes(query.queryKey[0] as string) })
}

const signedOut = (error: Error) => {
  if (error instanceof ApiError && error.status === 401) forgetUser()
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
      retry: (failures, error) => failures < 2 && error instanceof ApiError && (error.status === 0 || error.status >= 500),
    },
  },
})

/** null means signed out. */
export const useMe = () =>
  useQuery({
    queryKey: ['me'],
    queryFn: () =>
      send<User>(api.GET('/api/me')).catch((error: unknown) => {
        if (error instanceof ApiError && error.status === 401) return null
        throw error
      }),
  })

export const useAccounts = () => useQuery({ queryKey: ['accounts'], queryFn: () => send(api.GET('/api/accounts')) })
export const useCategories = () => useQuery({ queryKey: ['categories'], queryFn: () => send(api.GET('/api/categories')) })

/** The cycle that has today, or another one by its ID. */
export const useCycle = (today: string, id?: string) =>
  useQuery({ queryKey: ['cycle', today, id], queryFn: () => send(api.GET('/api/cycle', { params: { query: { today, id } } })) })
export const usePastCycles = (today: string) =>
  useQuery({ queryKey: ['past', today], queryFn: () => send(api.GET('/api/cycles/past', { params: { query: { today } } })) })
/** The ID of the cycle that has a day. */
export const cycleOf = (day: string) => send(api.GET('/api/cycle', { params: { query: { today: day } } })).then((cycle) => cycle.id)

export const useTransactions = (cycle?: string) =>
  useQuery({
    queryKey: ['transactions', cycle],
    enabled: !!cycle,
    queryFn: () => send(api.GET('/api/transactions', { params: { query: { cycle } } })),
  })

/** Almost everything depends on everything else: a purchase changes the cycle, the card and the
 * instalments. Only what is on the screen is read again at once. */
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
export const useSignOut = () => useMutation({ mutationFn: () => send(api.POST('/api/auth/logout')), onSuccess: forgetUser })

/** Purchases in instalments that still have one from this cycle on. */
export const usePlans = (cycle?: Cycle) =>
  useQuery({
    queryKey: ['plans', cycle?.id, cycle?.from],
    enabled: !!cycle,
    queryFn: async () => {
      // The bank may put in an invoice what is dated some days before it opens.
      const plans = await send(api.GET('/api/plans', { params: { query: { from: shiftDay(cycle!.from, -40) } } }))
      return plans.filter((p) => p.installments.some((i) => i.cycle >= cycle!.id))
    },
  })
export const useImports = () => useQuery({ queryKey: ['imports'], queryFn: () => send(api.GET('/api/imports')) })

export const useCreateTransaction = () => useChange((body: NewTransaction) => send(api.POST('/api/transactions', { body })))
export const useUpdateTransaction = () =>
  useChange(({ id, ...body }: NewTransaction) => send(api.PUT('/api/transactions/{id}', { params: { path: { id } }, body })))
export const useDeleteTransaction = () => useChange((id: string) => send(api.DELETE('/api/transactions/{id}', { params: { path: { id } } })))

export const useCreatePlan = () => useChange((body: NewPlan) => send(api.POST('/api/plans', { body })))
export const useDeletePlan = () => useChange((id: string) => send(api.DELETE('/api/plans/{id}', { params: { path: { id } } })))
export const useEndPlan = () =>
  useChange(({ id, after }: { id: string; after: string }) =>
    send(api.DELETE('/api/plans/{id}/expected', { params: { path: { id }, query: { after } } })))

/** What was last chosen for the same store. A failure only means no suggestion. */
export const suggest = (description: string, date: string) =>
  send(api.GET('/api/suggestion', { params: { query: { description, date } } })).catch(() => ({ category_id: null, fixed_id: null, person_id: null }))

export const useReviewImport = () =>
  useMutation({
    mutationFn: ({ file, account }: { file: File; account?: string }) =>
      send(
        api.POST('/api/imports/review', {
          params: { query: { account_id: account } },
          headers: { 'Content-Type': 'application/x-ofx' },
          body: file as unknown as string, // sent as it is, because the file may not be UTF-8
          bodySerializer: (body) => body as unknown as BodyInit,
        }),
      ),
  })
export const useImport = () => useChange((body: NewImport) => send(api.POST('/api/imports', { body })))
export const useUndoImport = () => useChange((id: string) => send(api.DELETE('/api/imports/{id}', { params: { path: { id } } })))

export const useCreateAccount = () => useChange((body: Pick<Account, 'kind' | 'name'>) => send(api.POST('/api/accounts', { body })))
export const useRenameAccount = () =>
  useChange(({ id, name }: { id: string; name: string }) => send(api.PUT('/api/accounts/{id}', { params: { path: { id } }, body: { name } })))
export const useSetCard = () =>
  useChange(({ id, ...body }: Pick<Account, 'id' | 'due_day' | 'limit_cents'>) =>
    send(api.PUT('/api/accounts/{id}/card', { params: { path: { id } }, body })))
export const useDeleteAccount = () => useChange((id: string) => send(api.DELETE('/api/accounts/{id}', { params: { path: { id } } })))

export const useCreateCategory = () => useChange((name: string) => send(api.POST('/api/categories', { body: { name } })))
export const useRenameCategory = () =>
  useChange(({ id, name }: { id: string; name: string }) => send(api.PUT('/api/categories/{id}', { params: { path: { id } }, body: { name } })))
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

/** Everyone with a tab, and what each one owes. */
export const usePeople = (today: string) =>
  useQuery({ queryKey: ['people', today], queryFn: () => send(api.GET('/api/people', { params: { query: { today } } })) })
export const useTab = (id: string, today: string) =>
  useQuery({ queryKey: ['tab', id, today], queryFn: () => send(api.GET('/api/people/{id}', { params: { path: { id }, query: { today } } })) })
export const useCreatePerson = (today: string) =>
  useChange((name: string) => send(api.POST('/api/people', { params: { query: { today } }, body: { name } })))
export const useUpdatePerson = (today: string) =>
  useChange(({ id, ...body }: { id: string; name: string; closed: boolean }) =>
    send(api.PUT('/api/people/{id}', { params: { path: { id }, query: { today } }, body })))
export const useDeletePerson = () => useChange((id: string) => send(api.DELETE('/api/people/{id}', { params: { path: { id } } })))
