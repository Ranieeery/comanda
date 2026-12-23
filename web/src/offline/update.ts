/** Keeps the app in the device. A new version takes over by itself, when nothing would be lost. */
export function registerServiceWorker() {
  if (!import.meta.env.PROD || !('serviceWorker' in navigator)) return
  let known = !!navigator.serviceWorker.controller // the first one is not an update
  let updated = false
  const reload = () => {
    const busy = document.querySelector('dialog[open]') || location.hash === '#importar'
    if (updated && !busy) location.reload()
  }
  navigator.serviceWorker.addEventListener('controllerchange', () => {
    updated = known
    known = true
    reload()
  })
  addEventListener('hashchange', reload)
  document.addEventListener('visibilitychange', reload)
  navigator.serviceWorker.register('/sw.js').catch(() => {}) // the app also works without it
}
