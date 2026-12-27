// Service worker: uygulama kapalıyken de çalışır. Bildirimi gösterir ve internet yokken arayüzü açar.
// Takvim verisine dokunmaz; onun çevrimdışı kopyasını sayfa tutar (offline.ts).
const SHELL = 'takvim-shell'
const EXTRAS = ['/manifest.webmanifest', '/icon.svg', '/icon-192.png', '/apple-touch-icon.png']
const SLOW_MS = 5000

self.addEventListener('install', (event) => {
  self.skipWaiting()
  event.waitUntil(fetch('/', { cache: 'no-cache' }).then(async (page) => page.ok && saveShell(await page.text())))
})
self.addEventListener('activate', (event) => event.waitUntil(self.clients.claim()))

/** Sayfayı ve kullandığı dosyaları saklar, eski sürümün dosyalarını atar. */
async function saveShell(html) {
  const cache = await caches.open(SHELL)
  const paths = (text) => [...text.matchAll(/\/assets\/[\w.-]+/g)].map((m) => m[0])
  const keep = async (path) => {
    if (!(await cache.match(path))) await cache.add(path)
  }
  const files = new Set([...paths(html), ...EXTRAS])
  await Promise.all([...files].map(keep))
  for (const path of [...files].filter((f) => f.endsWith('.css'))) {
    for (const font of paths(await (await cache.match(path)).text())) files.add(font)
  }
  await Promise.all([...files].map(keep))
  // Sayfa en son yazılır: dosyalarından biri inmediyse eski sürüm bütün kalır.
  await cache.put('/', new Response(html, { headers: { 'Content-Type': 'text/html; charset=utf-8' } }))
  for (const request of await cache.keys()) {
    const { pathname } = new URL(request.url)
    if (pathname !== '/' && !files.has(pathname)) await cache.delete(request)
  }
}

self.addEventListener('fetch', (event) => {
  const { request } = event
  const { origin, pathname } = new URL(request.url)
  if (request.method !== 'GET' || origin !== self.location.origin) return
  if (request.mode === 'navigate' && pathname === '/') event.respondWith(openPage(event))
  else if (pathname.startsWith('/assets/')) event.respondWith(fromCache(request))
  else if (EXTRAS.includes(pathname)) event.respondWith(fetch(request).catch(() => fromCache(request)))
})

async function fromCache(request) {
  return (await caches.match(request, { cacheName: SHELL })) ?? fetch(request)
}

/** Önce sunucu denenir; ulaşılamıyorsa, hata veriyorsa veya çok yavaşsa saklanan sayfa açılır. */
async function openPage(event) {
  const saved = await caches.match('/', { cacheName: SHELL })
  try {
    const page = await fetch(event.request, saved && { signal: AbortSignal.timeout(SLOW_MS) })
    if (page.ok) {
      const copy = page.clone()
      event.waitUntil(copy.text().then(saveShell).catch(() => {}))
    }
    return page.ok || !saved ? page : saved
  } catch (error) {
    if (saved) return saved
    throw error
  }
}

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
