import { useSyncExternalStore } from 'react'

/** Only the browsers based on Chromium have it. */
type InstallEvent = Event & { prompt: () => Promise<unknown> }

const key = 'comanda.install' // the person already answered, in this device
const phone = navigator as Navigator & { standalone?: boolean } // only on iOS
const installed = matchMedia('(display-mode: standalone)').matches || !!phone.standalone

let event: InstallEvent | undefined
let answered = localStorage.getItem(key) !== null
const listeners = new Set<() => void>()
const changed = () => listeners.forEach((listener) => listener())

/** The browser offers it once, maybe before the first screen, and only when it decides to. */
export function watchInstall() {
  addEventListener('beforeinstallprompt', (offer) => {
    offer.preventDefault() // the app has its own invitation
    event = offer as InstallEvent
    changed()
  })
  addEventListener('appinstalled', closeInvitation)
}

export function closeInvitation() {
  answered = true
  try {
    localStorage.setItem(key, 'answered')
  } catch {
    // without space, it asks again next time
  }
  changed()
}

export function install() {
  const offer = event
  event = undefined // it works only once
  closeInvitation()
  void offer?.prompt().catch(() => {})
}

type Way = 'installed' | 'button' | 'ios' | 'menu'
const way = (): Way => (installed ? 'installed' : event ? 'button' : phone.standalone === false && phone.maxTouchPoints > 0 ? 'ios' : 'menu')

const subscribe = (listener: () => void) => {
  listeners.add(listener)
  return () => listeners.delete(listener)
}

/** How the app can be installed here, and whether it is still worth inviting. */
export const useInstall = () => ({
  way: useSyncExternalStore(subscribe, way),
  answered: useSyncExternalStore(subscribe, () => answered),
})
