import { expect, type Page } from '@playwright/test'
import { nowLocal } from '../src/time.ts'
import { add, api, reload, test } from './helpers.ts'

const today = nowLocal().slice(0, 10)

const openDialog = async (page: Page) => {
  await page.locator('.menu summary').click()
  await page.getByRole('button', { name: 'Bildirimler' }).click()
}

test('bildirimler açılır, sunucuya kaydolur ve kapatılır', async ({ page, context }) => {
  // Gerçek abonelik Google'a bağlanırdı; tarayıcının verdiği abonelik taklit edilir.
  await page.addInitScript(() => {
    let current: unknown = null
    const make = async (key: string) => {
      const pair = (await crypto.subtle.generateKey({ name: 'ECDH', namedCurve: 'P-256' }, true, ['deriveBits'])) as CryptoKeyPair
      const p256dh = await crypto.subtle.exportKey('raw', pair.publicKey)
      const raw = Uint8Array.from(atob(key.replaceAll('-', '+').replaceAll('_', '/')), (c) => c.charCodeAt(0))
      return {
        endpoint: 'https://fcm.googleapis.com/fcm/send/test',
        options: { applicationServerKey: raw.buffer },
        getKey: (name: string) => (name === 'auth' ? new Uint8Array(16).buffer : p256dh),
        unsubscribe: async () => ((current = null), true),
      }
    }
    PushManager.prototype.getSubscription = async () => current as PushSubscription
    PushManager.prototype.subscribe = async (o) => (current = await make(o!.applicationServerKey as string)) as PushSubscription
  })
  await context.grantPermissions(['notifications'])
  await reload(page)
  await openDialog(page)
  const dialog = page.getByRole('dialog')
  await expect(dialog).toContainText('Hatırlatmalar bu cihaza gelmiyor.')
  const saved = page.waitForResponse((r) => r.url().endsWith('/api/push') && r.request().method() === 'POST')
  await dialog.getByRole('button', { name: 'Bildirimleri aç' }).click()
  expect((await saved).status()).toBe(204)
  await expect(dialog).toContainText('Hatırlatmalar bu cihaza geliyor.')
  await expect(dialog.getByRole('button', { name: 'Deneme bildirimi gönder' })).toBeVisible()
  const removed = page.waitForResponse((r) => r.url().endsWith('/api/push') && r.request().method() === 'DELETE')
  await dialog.getByRole('button', { name: 'Bildirimleri kapat' }).click()
  expect((await removed).status()).toBe(204)
  await expect(dialog).toContainText('gelmiyor')
})

test('gelen bildirim gösterilir, dokununca öğe seçilir', async ({ page, context, baseURL }) => {
  const id = await add(page, { title: 'Diş hekimi', start: `${today}T14:00`, duration: 60 })
  await context.grantPermissions(['notifications'])
  await reload(page)
  await page.evaluate(() => navigator.serviceWorker.ready.then(() => undefined))

  // Gerçek bildirim masaüstüne düşer ve oradan kapatılabilir; gösterme çağrısı service worker'ın içinde yakalanır.
  const worker = context.serviceWorkers().find((w) => w.url().endsWith('/sw.js')) ?? (await context.waitForEvent('serviceworker'))
  type Shown = { title: string; body: string; closed: boolean; data: unknown }
  type Scope = { shown?: Shown; registration: { showNotification: unknown }; dispatchEvent: (e: Event) => void }
  await worker.evaluate(() => {
    const scope = self as unknown as Scope
    scope.registration.showNotification = async (title: string, options: { body: string; data: unknown }) => {
      scope.shown = { title, body: options.body, data: options.data, closed: false }
    }
  })
  const shown = () => worker.evaluate(() => (self as unknown as Scope).shown)

  const cdp = await context.newCDPSession(page)
  const registration = new Promise<string>((resolve) =>
    cdp.on('ServiceWorker.workerVersionUpdated', ({ versions }) => {
      const active = versions.find((v) => v.status === 'activated')
      if (active) resolve(active.registrationId)
    }),
  )
  await cdp.send('ServiceWorker.enable')
  await cdp.send('ServiceWorker.deliverPushMessage', {
    origin: baseURL!,
    registrationId: await registration,
    data: JSON.stringify({ title: 'Diş hekimi', body: 'Bugün 14:00', tag: `${id}/`, id, occurrence: '' }),
  })
  await expect.poll(shown).toMatchObject({ title: 'Diş hekimi', body: 'Bugün 14:00', data: { id, occurrence: '' } })

  await worker.evaluate(() => {
    const scope = self as unknown as Scope
    const notification = { data: scope.shown!.data, close: () => (scope.shown!.closed = true) }
    scope.dispatchEvent(Object.assign(new Event('notificationclick'), { notification, waitUntil: (work: Promise<unknown>) => work.catch(() => {}) }))
  })
  await expect(page.getByRole('toolbar', { name: 'Diş hekimi' })).toBeVisible()
  expect(await shown()).toMatchObject({ closed: true })
})

test('uygulama kapalıyken bildirimden açılış öğeye gider ve adresi temizler', async ({ page }) => {
  const id = await add(page, { title: 'Ders', start: `${today}T10:00`, recurrence: { freq: 'daily', interval: 1 } })
  await page.goto(`/?item=${id}&occurrence=${today}`)
  await expect(page.getByRole('toolbar', { name: 'Ders' })).toBeVisible()
  expect(new URL(page.url()).search).toBe('')

  await api(page, 'DELETE', `/items/${id}`, { scope: 'all' })
  await page.goto(`/?item=${id}`)
  await expect(page.getByRole('status')).toContainText('Bu öğe artık yok.')
})

test('manifest ve simgeler doğru türde sunulur', async ({ page }) => {
  const manifest = await page.request.get('/manifest.webmanifest')
  expect(manifest.headers()['content-type']).toBe('application/manifest+json')
  for (const { src } of [...(await manifest.json()).icons, { src: '/apple-touch-icon.png' }]) {
    expect((await page.request.get(src)).headers()['content-type']).toBe('image/png')
  }
})
