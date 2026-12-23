import { useSyncExternalStore } from 'react'

let offline = false
const listeners = new Set<() => void>()

/** Only the answers of the service tell. A phone may be on a network that leads nowhere. */
export function setOffline(now: boolean) {
  if (offline === now) return
  offline = now
  listeners.forEach((changed) => changed())
}

export const useOffline = () =>
  useSyncExternalStore((changed) => {
    listeners.add(changed)
    return () => listeners.delete(changed)
  }, () => offline)
