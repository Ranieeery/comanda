const often = 10 * 60 * 1000

/** Keeps the app in the device. A new version takes over by itself, when nothing would be lost. */
export function registerServiceWorker() {
  if (!import.meta.env.PROD || !('serviceWorker' in navigator)) return
  let known = !!navigator.serviceWorker.controller // the first one is not an update
  let updated = false
  const reload = () => {
    const typing = document.activeElement instanceof HTMLInputElement && document.activeElement.value !== ''
    const busy = document.querySelector('dialog[open]') || location.hash === '#importar' || typing
    if (updated && !busy) location.reload()
  }
  navigator.serviceWorker.addEventListener('controllerchange', () => {
    updated = known
    known = true
    reload()
  })
  addEventListener('hashchange', reload)

  // An installed app may stay open for days, and the browser only looks for a new version when a
  // page loads.
  let looked = Date.now()
  document.addEventListener('visibilitychange', () => {
    reload()
    if (document.visibilityState === 'hidden' || Date.now() - looked < often) return
    looked = Date.now()
    navigator.serviceWorker.getRegistration().then((found) => found?.update()).catch(() => {}) // without a connection
  })
  navigator.serviceWorker.register('/sw.js').catch(() => {}) // the app also works without it
}
