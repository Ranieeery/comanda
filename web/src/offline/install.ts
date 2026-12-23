import { useSyncExternalStore } from 'react'

/** Only the browsers based on Chromium have it. */
type InstallEvent = Event & { prompt: () => Promise<unknown> }

const key = 'comanda.install' // when the person closed the invitation, or that they installed it
const month = 30 * 24 * 60 * 60 * 1000
const patience = 5000 // the browser may take a while to offer it
const phone = navigator as Navigator & { standalone?: boolean } // only on iOS
const installed = matchMedia('(display-mode: standalone)').matches || !!phone.standalone

let event: InstallEvent | undefined
let waited = false
let answer = localStorage.getItem(key)
const listeners = new Set<() => void>()
const changed = () => listeners.forEach((listener) => listener())

function remember(what: string) {
  answer = what
  try {
    localStorage.setItem(key, what)
  } catch {
    // without space, it asks again next time
  }
  changed()
}

/** The browser offers it once, maybe before the first screen, and only when it decides to. */
export function watchInstall() {
  addEventListener('beforeinstallprompt', (offer) => {
    offer.preventDefault() // the app has its own invitation
    event = offer as InstallEvent
    changed()
  })
  addEventListener('appinstalled', () => {
    event = undefined
    remember('installed')
  })
  setTimeout(() => {
    waited = true
    changed()
  }, patience)
}

/** It comes back after a month. */
export const closeInvitation = () => remember(String(Date.now()))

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

/** Without an offer, a phone can still install it by the menu of the browser. */
const inviting = () => {
  if (installed || answer === 'installed' || Date.now() - Number(answer) < month) return false
  return !!event || (matchMedia('(pointer: coarse)').matches && (way() === 'ios' || waited))
}

/** How the app can be installed here, and whether to invite. */
export const useInstall = () => ({ way: useSyncExternalStore(subscribe, way), inviting: useSyncExternalStore(subscribe, inviting) })
