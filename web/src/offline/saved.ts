import { dehydrate, hydrate, type QueryClient } from '@tanstack/react-query'

const key = 'comanda.data'
const month = 30 * 24 * 60 * 60 * 1000
const nothing = 'null' // unlike removing the key, which means that the person left

/** Shows the last data at once, while the service wakes up or there is no connection. The
 * screens then read it again. */
export function restoreData(client: QueryClient) {
  try {
    const saved = JSON.parse(localStorage.getItem(key) ?? nothing)
    if (saved?.api !== __API__) return // of a version with other fields
    saved.state.queries = saved.state.queries.filter((q: { state: { dataUpdatedAt: number } }) => q.state.dataUpdatedAt > Date.now() - month)
    hydrate(client, saved.state)
  } catch {
    localStorage.setItem(key, nothing)
  }
}

/** forget runs when the person leaves in another tab, which cannot write the data back. */
export function keepData(client: QueryClient, forget: () => void) {
  let timer: ReturnType<typeof setTimeout> | undefined
  const save = () => {
    clearTimeout(timer)
    timer = undefined
    if (!client.getQueryData(['me'])) return // forgetData already removed it
    const state = dehydrate(client, {
      shouldDehydrateMutation: () => false,
      shouldDehydrateQuery: (q) => q.state.data !== undefined && !['methods', 'search', 'invitation'].includes(q.queryKey[0] as string),
    })
    try {
      localStorage.setItem(key, JSON.stringify({ api: __API__, state }))
    } catch {
      localStorage.setItem(key, nothing) // no space left
    }
  }
  client.getQueryCache().subscribe(() => (timer ??= setTimeout(save, 1000)))
  addEventListener('pagehide', save)
  addEventListener('storage', (event) => {
    if (event.key === key && event.newValue === null) forget()
  })
}

export const forgetData = () => localStorage.removeItem(key)
