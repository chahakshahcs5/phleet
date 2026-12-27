// Minimal PWA service worker: network first, static asset fallback only.
// API, agent, webhook and download routes are never cached.
self.addEventListener('install', () => self.skipWaiting())
self.addEventListener('activate', (event) => event.waitUntil(self.clients.claim()))

self.addEventListener('fetch', (event) => {
  const request = event.request
  if (request.method !== 'GET') return
  const url = new URL(request.url)
  if (url.origin !== self.location.origin) return
  if (
    url.pathname.startsWith('/api') ||
    url.pathname.startsWith('/agent') ||
    url.pathname.startsWith('/hooks') ||
    url.pathname.startsWith('/download')
  ) {
    return
  }
  event.respondWith(
    fetch(request).catch(async () => {
      const cached = await caches.match(request)
      return cached || new Response('offline', { status: 503, headers: { 'Content-Type': 'text/plain' } })
    }),
  )
})

// VAPID Web Push wake-up handler: fetches active alert count from the panel
// so sensitive alert details never travel through third-party push relays.
self.addEventListener('push', (event) => {
  event.waitUntil(
    fetch('/api/alerts/count', { credentials: 'include' })
      .then((res) => (res.ok ? res.json() : { count: 0 }))
      .then((data) => {
        const count = Number(data && data.count ? data.count : 0)
        const body = count > 0 ? `${count} active fleet alert(s). Open phleet to review.` : 'Fleet status updated.'
        return self.registration.showNotification('phleet alert', {
          body,
          icon: '/icon.svg',
          tag: 'phleet-alert',
          data: { url: '/alerts' },
        })
      })
      .catch(() =>
        self.registration.showNotification('phleet alert', {
          body: 'Open phleet to inspect a fleet alert.',
          icon: '/icon.svg',
          tag: 'phleet-alert',
          data: { url: '/alerts' },
        }),
      ),
  )
})

self.addEventListener('notificationclick', (event) => {
  event.notification.close()
  const target = (event.notification.data && event.notification.data.url) || '/'
  event.waitUntil(self.clients.openWindow(target))
})
