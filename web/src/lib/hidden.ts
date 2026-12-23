import { useSyncExternalStore } from 'react'

const key = 'comanda.hidden'
const watchers = new Set<() => void>()
let hidden = false

/** The choice stays in this device, also after closing the app. */
export function restoreHidden() {
  hidden = localStorage.getItem(key) === 'yes'
}

export function setHidden(value: boolean) {
  hidden = value
  if (value) localStorage.setItem(key, 'yes')
  else localStorage.removeItem(key)
  watchers.forEach((changed) => changed())
}

export const isHidden = () => hidden

export const useHidden = () =>
  useSyncExternalStore((changed) => {
    watchers.add(changed)
    return () => watchers.delete(changed)
  }, isHidden)
