import { useCallback, useEffect, useRef, useState } from 'react'
import { api, ApiError, entryKey, type Entry, type Result, type Scope, type View } from './api.ts'
import { errorText, tr } from './tr.ts'

export type Toast = { text: string; error?: boolean; undoable?: boolean }

const POLL_MS = 60_000

/**
 * Görünen aralığın verisini tutar. Değişiklikler sıraya girer: hızlı art arda sürüklemede
 * her istek bir öncekinin ürettiği sürümü kullanır.
 */
export function usePlanner(from: string, to: string, onSignedOut: () => void) {
  const [view, setView] = useState<View>({ entries: [], categories: [] })
  const [toast, setToast] = useState<Toast | null>(null)
  const queue = useRef<Promise<unknown>>(Promise.resolve())
  const pending = useRef(0)
  const request = useRef(0)
  const versions = useRef<Record<string, number>>({})
  const undoStack = useRef<number[]>([])
  const range = useRef({ from, to })
  range.current = { from, to }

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
      const next = await api.view(range.current.from, range.current.to)
      // Bu arada yeni istek veya değişiklik başladıysa eski yanıt ekrandakini ezmesin.
      if (id === request.current && pending.current === 0) setView(next)
    } catch (error) {
      if (id === request.current) fail(error)
    }
  }, [fail])

  useEffect(() => {
    void refresh()
  }, [refresh, from, to])

  useEffect(() => {
    const onVisible = () => document.visibilityState === 'visible' && void refresh()
    const timer = setInterval(onVisible, POLL_MS)
    document.addEventListener('visibilitychange', onVisible)
    window.addEventListener('focus', onVisible)
    return () => {
      clearInterval(timer)
      document.removeEventListener('visibilitychange', onVisible)
      window.removeEventListener('focus', onVisible)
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
          if (result) {
            Object.assign(versions.current, result.versions)
            if (result.undoId) undoStack.current.push(result.undoId)
          }
          if (text) setToast({ text, undoable: Boolean(result?.undoId) })
          return true
        } catch (error) {
          fail(error)
          return false
        } finally {
          pending.current--
          if (pending.current === 0) await refresh()
        }
      })
      queue.current = step
      return step
    },
    [fail, refresh],
  )

  const undo = useCallback(
    () =>
      run(async () => {
        const id = undoStack.current.pop()
        if (id === undefined) {
          setToast({ text: tr.done.nothingToUndo })
          return
        }
        const result = await api.undo(id).catch((error: unknown) => {
          // Bağlantı yoksa işlem yığında kalır; bağlantı gelince yeniden denenebilir.
          if (error instanceof ApiError && error.code === 'offline') undoStack.current.push(id)
          throw error
        })
        setToast({ text: tr.done.undone })
        return { undoId: 0, versions: result.versions }
      }, null),
    [run],
  )

  /** Sunucu yanıtını beklemeden ekrandaki öğeyi günceller. */
  const preview = useCallback((entry: Entry, changes: Partial<Entry>) => {
    const key = entryKey(entry)
    setView((v) => ({ ...v, entries: v.entries.map((e) => (entryKey(e) === key ? { ...e, ...changes } : e)) }))
  }, [])

  const target = (entry: Entry, scope: Scope) => ({
    occurrence: entry.occurrence,
    scope,
    version: Math.max(entry.version, versions.current[entry.id] ?? 0),
  })

  return { view, toast, setToast, refresh, run, undo, preview, target }
}

export type Planner = ReturnType<typeof usePlanner>
