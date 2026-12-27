import { api } from './api.ts'

/** install: iPhone bildirime yalnızca ana ekrana eklenmiş uygulamada izin verir. */
export type PushState = 'unsupported' | 'install' | 'denied' | 'off' | 'on'

const supported = 'serviceWorker' in navigator && 'PushManager' in window && 'Notification' in window
// iPad kendini Mac olarak tanıtır; dokunmatik ekranından anlaşılır.
const apple = /iPhone|iPad/.test(navigator.userAgent) || (navigator.userAgent.includes('Macintosh') && navigator.maxTouchPoints > 1)

/** Çevrimdışı açılış bildirimlerden bağımsızdır; service worker her durumda kurulur. */
export const installWorker = () => navigator.serviceWorker?.register('/sw.js').catch(console.error)

async function worker(): Promise<ServiceWorkerRegistration> {
  await navigator.serviceWorker.register('/sw.js')
  return navigator.serviceWorker.ready
}

const encode = (key: ArrayBuffer | null) =>
  btoa(String.fromCharCode(...new Uint8Array(key!))).replaceAll('+', '-').replaceAll('/', '_').replaceAll('=', '')

export async function pushState(): Promise<PushState> {
  if (!supported) return apple && !matchMedia('(display-mode: standalone)').matches ? 'install' : 'unsupported'
  if (Notification.permission === 'denied') return 'denied'
  const subscription = await (await worker()).pushManager.getSubscription()
  return subscription && Notification.permission === 'granted' ? 'on' : 'off'
}

/** Cihazı sunucuya kaydeder. Sunucunun anahtarı değiştiyse eski abonelik işe yaramaz, yenisi alınır. */
async function connect() {
  const { pushManager } = await worker()
  const { key } = await api.pushKey()
  let subscription = await pushManager.getSubscription()
  if (subscription && encode(subscription.options.applicationServerKey) !== key) {
    await subscription.unsubscribe()
    subscription = null
  }
  subscription ??= await pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: key })
  await api.subscribe({
    endpoint: subscription.endpoint,
    p256dh: encode(subscription.getKey('p256dh')),
    auth: encode(subscription.getKey('auth')),
  })
}

/** Tarayıcı izni yalnızca dokunuşun hemen ardından sorar; bu yüzden ilk iş odur. */
export async function enablePush(): Promise<void> {
  if ((await Notification.requestPermission()) === 'granted') await connect()
}

/** Yeniden giriş yapılınca, bu cihazda açık olan bildirimleri yeni oturuma bağlar. */
export async function resumePush(): Promise<void> {
  if ((await pushState()) === 'on') await connect()
}

export async function disablePush(): Promise<void> {
  const subscription = await (await worker()).pushManager.getSubscription()
  if (!subscription) return
  await api.unsubscribe(subscription.endpoint)
  await subscription.unsubscribe()
}

export async function testPush(): Promise<void> {
  const subscription = await (await worker()).pushManager.getSubscription()
  if (subscription) await api.testPush(subscription.endpoint)
}
