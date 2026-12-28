import type { Entry, User, View } from './api.ts'
import { fromDay, nowLocal, toDay, toMinutes } from './time.ts'

/** İnternet yokken gösterilen, son görülen takvimin salt okunur kopyası. */
export type Snapshot = { user: User; view: View; from: string; to: string; savedAt: string }

const CACHE = 'takvim-data'
const PATH = '/offline/snapshot'
const PAST_DAYS = 14
const DAYS = 62 // sunucunun tek istekte verdiği en geniş aralık

export const snapshotRange = () => {
  const today = toDay(nowLocal())
  return { from: fromDay(today - PAST_DAYS), to: fromDay(today - PAST_DAYS + DAYS) }
}

// Çıkıştan önce başlamış bir kayıt, çıkıştan sonra tamamlanıp kopyayı geri getirmesin.
let session = 0
export const currentSession = () => session

export async function saveSnapshot(snapshot: Snapshot, started: number): Promise<void> {
  if (!('caches' in window)) return
  const cache = await caches.open(CACHE)
  if (started !== session) return
  await cache.put(PATH, new Response(JSON.stringify(snapshot)))
  if (started !== session) await caches.delete(CACHE)
}

export async function loadSnapshot(): Promise<Snapshot | null> {
  if (!('caches' in window)) return null
  const saved = await caches.match(PATH, { cacheName: CACHE })
  if (!saved) return null
  const snapshot = (await saved.json()) as Snapshot
  const { entries, all = null } = snapshot.view // eski sürümün kopyasında all yoktur
  const today = toDay(nowLocal())
  return { ...snapshot, view: { ...snapshot.view, all, today: planned(entries, fromDay(today)), tomorrow: planned(entries, fromDay(today + 1)) } }
}

export async function clearSnapshot(): Promise<void> {
  session++
  if ('caches' in window) await caches.delete(CACHE)
}

/** Kopya dünden kalmış olabilir; bugünün ve yarının listesi kopyadaki öğelerden yeniden çıkarılır. */
export function planned(entries: Entry[], day: string): Entry[] {
  const from = toMinutes(`${day}T00:00`)
  return entries.filter((e) => {
    if (e.deadline.startsWith(day)) return true
    if (!e.start) return false
    const start = toMinutes(e.start)
    return start < from + 1440 && start + e.duration > from
  })
}
