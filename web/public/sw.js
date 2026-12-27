// Service worker: uygulama kapalıyken de çalışır, bildirimi gösterir ve dokunulunca öğeyi açar.
self.addEventListener('install', () => self.skipWaiting())
self.addEventListener('activate', (event) => event.waitUntil(self.clients.claim()))

self.addEventListener('push', (event) => {
  const { title, body, tag, id, occurrence } = event.data.json()
  // renotify: aynı öğenin sonraki hatırlatması eskisinin yerine geçer ama yine ses çıkarır.
  event.waitUntil(self.registration.showNotification(title, { body, tag, renotify: true, lang: 'tr', icon: '/icon-192.png', data: { id, occurrence } }))
})

self.addEventListener('notificationclick', (event) => {
  event.notification.close()
  event.waitUntil(open(event.notification.data ?? {}))
})

async function open({ id, occurrence = '' }) {
  const [page] = await self.clients.matchAll({ type: 'window' })
  if (page) {
    if (id) page.postMessage({ open: { id, occurrence } })
    return page.focus()
  }
  return self.clients.openWindow(id ? `/?${new URLSearchParams({ item: id, occurrence })}` : '/')
}
