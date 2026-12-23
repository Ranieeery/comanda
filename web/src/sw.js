// Keeps the app itself in the device, so that it opens without a connection. The data never
// goes through here: see src/offline. The build puts the list of files and its version above.
const name = `comanda-${version}`
const mine = /^(comanda-|[0-9a-f]{16}$)/ // the second is how the first versions named it
const keep = () => caches.open(name).then((cache) => cache.addAll(files.map((file) => new Request(file, { cache: 'reload' }))))

self.addEventListener('install', (event) => event.waitUntil(keep().then(() => self.skipWaiting())))

self.addEventListener('activate', (event) => {
  event.waitUntil(
    caches
      .keys()
      // Only its own: an ad blocker also keeps something here, and empties everything if that goes.
      .then((names) => Promise.all(names.filter((other) => other !== name && mine.test(other)).map((other) => caches.delete(other))))
      .then(() => self.clients.claim()),
  )
})

self.addEventListener('fetch', (event) => {
  const url = new URL(event.request.url)
  if (event.request.method !== 'GET' || url.origin !== location.origin || url.pathname.startsWith('/api/')) return
  const page = event.request.mode === 'navigate'
  if (page && url.pathname !== '/') return
  event.respondWith(
    caches.match(page ? '/' : event.request, { cacheName: name }).then((saved) => {
      if (saved) return saved
      if (page) event.waitUntil(keep().catch(() => {})) // the browser, or an ad blocker, emptied it
      return fetch(event.request)
    }),
  )
})

self.addEventListener('push', (event) => {
  const { title, body, tag, url } = event.data.json()
  event.waitUntil(self.registration.showNotification(title, { body, tag, icon: '/icon-192.png', lang: 'pt-BR', data: url }))
})

self.addEventListener('notificationclick', (event) => {
  event.notification.close()
  const url = event.notification.data
  event.waitUntil(
    self.clients.matchAll({ type: 'window' }).then(async ([open]) => {
      if (!open) return self.clients.openWindow(url)
      await open.focus()
      return open.navigate(url)
    }),
  )
})
