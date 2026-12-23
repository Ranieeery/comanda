// Keeps the app itself in the device, so that it opens without a connection. The data never
// goes through here: see src/offline. The build puts the list of files and its version above.
self.addEventListener('install', (event) => {
  event.waitUntil(
    caches
      .open(version)
      .then((cache) => cache.addAll(files.map((file) => new Request(file, { cache: 'reload' }))))
      .then(() => self.skipWaiting()),
  )
})

self.addEventListener('activate', (event) => {
  event.waitUntil(
    caches
      .keys()
      .then((names) => Promise.all(names.filter((name) => name !== version).map((name) => caches.delete(name))))
      .then(() => self.clients.claim()),
  )
})

self.addEventListener('fetch', (event) => {
  const url = new URL(event.request.url)
  if (event.request.method !== 'GET' || url.origin !== location.origin || url.pathname.startsWith('/api/')) return
  const page = event.request.mode === 'navigate'
  if (page && url.pathname !== '/') return
  event.respondWith(caches.match(page ? '/' : event.request, { cacheName: version }).then((saved) => saved ?? fetch(event.request)))
})
