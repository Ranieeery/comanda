import { MutationCache, QueryCache, QueryClient, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'

import { monthBounds } from '../lib/dates'
import { type Account, api, ApiError, send, type Transaction, type User } from './client'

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
export const useTransactions = (month: string) =>
  useQuery({
    queryKey: ['transactions', month],
    queryFn: () => send(api.GET('/api/transactions', { params: { query: monthBounds(month) } })),
  })

/** A change that makes some of the data above stale. */
function useChange<In, Out>(stale: string[], change: (input: In) => Promise<Out>) {
  const client = useQueryClient()
  return useMutation({
    mutationFn: change,
    onSuccess: () => Promise.all(stale.map((key) => client.invalidateQueries({ queryKey: [key] }))),
    // The service may have made the change even when the answer is lost, and a refusal often
    // means that something was changed on another device.
    onError: () => void client.invalidateQueries(),
  })
}

export const useMethods = () => useQuery({ queryKey: ['methods'], queryFn: () => send(api.GET('/api/auth/methods')) })
export const useSignIn = () => useChange(['me'], () => send(api.POST('/api/auth/local')))
export const useSignOut = () => useMutation({ mutationFn: () => send(api.POST('/api/auth/logout')), onSuccess: forgetUser })

export const useCreateTransaction = () => useChange(['transactions'], (body: Transaction) => send(api.POST('/api/transactions', { body })))
export const useUpdateTransaction = () =>
  useChange(['transactions'], ({ id, ...body }: Transaction) => send(api.PUT('/api/transactions/{id}', { params: { path: { id } }, body })))
export const useDeleteTransaction = () =>
  useChange(['transactions'], (id: string) => send(api.DELETE('/api/transactions/{id}', { params: { path: { id } } })))

export const useCreateAccount = () => useChange(['accounts'], (body: Omit<Account, 'id'>) => send(api.POST('/api/accounts', { body })))
export const useRenameAccount = () =>
  useChange(['accounts'], ({ id, name }: { id: string; name: string }) => send(api.PUT('/api/accounts/{id}', { params: { path: { id } }, body: { name } })))
export const useDeleteAccount = () => useChange(['accounts'], (id: string) => send(api.DELETE('/api/accounts/{id}', { params: { path: { id } } })))

export const useCreateCategory = () => useChange(['categories'], (name: string) => send(api.POST('/api/categories', { body: { name } })))
export const useRenameCategory = () =>
  useChange(['categories'], ({ id, name }: { id: string; name: string }) => send(api.PUT('/api/categories/{id}', { params: { path: { id } }, body: { name } })))
export const useDeleteCategory = () =>
  useChange(['categories', 'transactions'], (id: string) => send(api.DELETE('/api/categories/{id}', { params: { path: { id } } })))
