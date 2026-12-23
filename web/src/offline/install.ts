import { useSyncExternalStore } from 'react'

/** Only the browsers based on Chromium have it. */
type InstallEvent = Event & { prompt: () => Promise<unknown> }

const key = 'comanda.invite' // when the person closed the invitation, or that they installed it
const month = 30 * 24 * 60 * 60 * 1000
const phone = navigator as Navigator & {
  standalone?: boolean // only on iOS
  getInstalledRelatedApps?: () => Promise<unknown[]> // only on Chromium, and the manifest names this same app
}
const installed = matchMedia('(display-mode: standalone)').matches || !!phone.standalone

let event: InstallEvent | undefined
let elsewhere = false // installed in this device, but open in the browser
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

/** Some ad blockers, such as AdGuard, take the manifest out of every page to avoid the banners of
 * other sites. Without it the browser does not see an app here, and installs a page with its bar. */
function keepManifest() {
  if (document.querySelector('link[rel=manifest]')) return
  document.head.append(Object.assign(document.createElement('link'), { rel: 'manifest', href: '/manifest.webmanifest' }))
}

/** The browser offers it once, maybe before the first screen, and only when it decides to. */
export function watchInstall() {
  keepManifest()
  addEventListener('beforeinstallprompt', (offer) => {
    offer.preventDefault() // the app has its own invitation
    event = offer as InstallEvent
    changed()
  })
  addEventListener('appinstalled', () => {
    event = undefined
    elsewhere = true
    remember('installed')
  })
  phone.getInstalledRelatedApps?.().then(
    (apps) => {
      elsewhere ||= apps.length > 0
      changed()
    },
    () => {}, // it only helps to explain
  )
}

/** It comes back after a month. */
export const closeInvitation = () => remember(String(Date.now()))

/** Shows the question of the browser. Gives false when there is none to show. */
export async function install() {
  const offer = event
  if (!offer) return false
  event = undefined // it works only once
  closeInvitation()
  return offer.prompt().then(() => true, () => false)
}

/** `elsewhere` has to be opened by its icon. `refused` is a browser that installs it with a button,
 * but did not offer it. */
type Way = 'installed' | 'elsewhere' | 'button' | 'refused' | 'ios' | 'menu'
function way(): Way {
  if (installed) return 'installed'
  if (event) return 'button'
  if (elsewhere) return 'elsewhere'
  if (phone.standalone === false && phone.maxTouchPoints > 0) return 'ios'
  return 'onbeforeinstallprompt' in window ? 'refused' : 'menu'
}

const subscribe = (listener: () => void) => {
  listeners.add(listener)
  return () => listeners.delete(listener)
}

/** When the browser has a button, only with it ready: the menu would be a worse answer. */
const inviting = () => {
  if (installed || Date.now() - Number(answer) < month) return false
  if (answer === 'installed') return !!event // the browser only offers it again after it was removed
  return !!event || (matchMedia('(pointer: coarse)').matches && ['ios', 'menu'].includes(way()))
}

/** How the app can be installed here, and whether to invite. */
export const useInstall = () => ({ way: useSyncExternalStore(subscribe, way), inviting: useSyncExternalStore(subscribe, inviting) })
