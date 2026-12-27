import { useCallback, useEffect, useRef, useState } from 'react'
import { api, ApiError, entryKey, type Entry, type Result, type Scope, type User, type View } from './api.ts'
import { currentSession, loadSnapshot, saveSnapshot, snapshotRange, type Snapshot } from './offline.ts'
import { nowLocal } from './time.ts'
import { errorText, tr } from './tr.ts'

export type Toast = { text: string; error?: boolean; undoable?: boolean }

const POLL_MS = 60_000
const SNAPSHOT_MS = 5 * 60_000

/**
 * Görünen aralığın verisini tutar. Değişiklikler sıraya girer: hızlı art arda sürüklemede
 * her istek bir öncekinin ürettiği sürümü kullanır.
 */
export function usePlanner(user: User, from: string, to: string, all: boolean, onSignedOut: () => void) {
  const [view, setView] = useState<View>({ entries: [], today: [], tomorrow: [], all: null, categories: [], lastCategoryId: '', lastReminders: [] })
  const [toast, setToast] = useState<Toast | null>(null)
  const [offline, setOffline] = useState<Snapshot | null>(null)
  const snapshotDue = useRef(0) // çevrimdışı kopyanın yenileneceği an; değişiklik olunca hemen
  const queue = useRef<Promise<unknown>>(Promise.resolve())
  const pending = useRef(0)
  const request = useRef(0)
  const versions = useRef<Record<string, number>>({})
  const undoStack = useRef<number[]>([])
  const redoStack = useRef<number[]>([])
  const [history, setHistory] = useState({ undo: false, redo: false })
  const range = useRef({ from, to, all })
  range.current = { from, to, all }

  const fail = useCallback(
    (error: unknown) => {
      const code = error instanceof ApiError ? error.code : 'internal'
      if (!(error instanceof ApiError)) console.error(error)
      if (code === 'login_required') onSignedOut()
      else setToast({ text: errorText(code), error: true })
    },
    [onSignedOut],
  )

  const refresh = useCallback(async () => {
    const id = ++request.current
    try {
      const next = await api.view(range.current.from, range.current.to, range.current.all)
      next.categories.sort((a, b) => a.name.localeCompare(b.name, tr.locale))
      // Bu arada yeni istek veya değişiklik başladıysa eski yanıt ekrandakini ezmesin.
      if (id !== request.current || pending.current > 0) return
      setView(next)
      setOffline(null)
    } catch (error) {
      if (id !== request.current) return
      const saved = error instanceof ApiError && error.code === 'offline' ? await loadSnapshot().catch(() => null) : null
      if (id !== request.current) return
      if (!saved) return fail(error)
      setView(saved.view)
      setOffline(saved)
      return
    }
    if (Date.now() < snapshotDue.current) return
    snapshotDue.current = Date.now() + SNAPSHOT_MS
    const session = currentSession()
    const wide = snapshotRange()
    try {
      await saveSnapshot({ user, view: await api.view(wide.from, wide.to, true), ...wide, savedAt: nowLocal() }, session)
    } catch (error) {
      console.error(error) // kopya alınamaması kullanımı engellemez
    }
  }, [fail, user])

  const hadAll = useRef(all)
  useEffect(() => {
    // Tümü kapanırken veri yerinde kalır; liste boşalıp zıplamadan toplanır.
    const closing = hadAll.current && !all
    hadAll.current = all
    if (!closing) void refresh()
  }, [refresh, from, to, all])

  useEffect(() => {
    const onVisible = () => document.visibilityState === 'visible' && void refresh()
    const timer = setInterval(onVisible, POLL_MS)
    document.addEventListener('visibilitychange', onVisible)
    window.addEventListener('focus', onVisible)
    window.addEventListener('online', onVisible)
    return () => {
      clearInterval(timer)
      document.removeEventListener('visibilitychange', onVisible)
      window.removeEventListener('focus', onVisible)
      window.removeEventListener('online', onVisible)
    }
  }, [refresh])

  useEffect(() => {
    if (!toast) return
    const timer = setTimeout(() => setToast(null), 6000)
    return () => clearTimeout(timer)
  }, [toast])

  /** İşlemi sıraya alır, geri alma yığınına ekler ve başarılı olup olmadığını döndürür. */
  const run = useCallback(
    (action: () => Promise<Result | void>, text: string | null): Promise<boolean> => {
      pending.current++
      const step = queue.current.then(async () => {
        try {
          const result = await action()
          snapshotDue.current = 0
          if (result) {
            Object.assign(versions.current, result.versions)
            if (result.undoId) {
              undoStack.current.push(result.undoId)
              redoStack.current = []
            }
          }
          if (text) setToast({ text, undoable: Boolean(result?.undoId) })
          return true
        } catch (error) {
          fail(error)
          return false
        } finally {
          pending.current--
          setHistory({ undo: undoStack.current.length > 0, redo: redoStack.current.length > 0 })
          if (pending.current === 0) await refresh()
        }
      })
      queue.current = step
      return step
    },
    [fail, refresh],
  )

  /** Sunucuda geri alma da bir işlemdir: dönen kimlik karşı yöndeki yığına girer. */
  const step = useCallback(
    (back: boolean) =>
      run(async () => {
        const [source, opposite] = back ? [undoStack.current, redoStack.current] : [redoStack.current, undoStack.current]
        const id = source.pop()
        if (id === undefined) {
          setToast({ text: back ? tr.done.nothingToUndo : tr.done.nothingToRedo })
          return
        }
        const result = await api.undo(id).catch((error: unknown) => {
          // Bağlantı yoksa işlem yığında kalır; bağlantı gelince yeniden denenebilir.
          if (error instanceof ApiError && error.code === 'offline') source.push(id)
          throw error
        })
        opposite.push(result.undoId)
        setToast({ text: back ? tr.done.undone : tr.done.redone })
        return { undoId: 0, versions: result.versions }
      }, null),
    [run],
  )
  const undo = useCallback(() => step(true), [step])
  const redo = useCallback(() => step(false), [step])

  /** Sunucu yanıtını beklemeden ekrandaki öğeyi günceller. */
  const preview = useCallback((entry: Entry, changes: Partial<Entry>) => {
    const key = entryKey(entry)
    const apply = (list: Entry[]) => list.map((e) => (entryKey(e) === key ? { ...e, ...changes } : e))
    setView((v) => ({ ...v, entries: apply(v.entries), today: apply(v.today), tomorrow: apply(v.tomorrow), all: v.all && apply(v.all) }))
  }, [])

  const target = (entry: Entry, scope: Scope) => ({
    occurrence: entry.occurrence,
    scope,
    version: Math.max(entry.version, versions.current[entry.id] ?? 0),
  })

  return { view, offline, toast, setToast, refresh, run, undo, redo, history, preview, target }
}

export type Planner = ReturnType<typeof usePlanner>
