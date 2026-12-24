import { useState } from 'react'

/** Bu cihaza özgü görünüm tercihi. Depolama kapalıysa yalnızca sayfa açıkken geçerlidir. */
export function useStored<T>(key: string, initial: T): [T, (value: T) => void] {
  const name = `takvim.${key}`
  const [value, setValue] = useState<T>(() => {
    try {
      const saved = localStorage.getItem(name)
      return saved === null ? initial : (JSON.parse(saved) as T)
    } catch {
      return initial
    }
  })
  return [
    value,
    (next) => {
      setValue(next)
      try {
        localStorage.setItem(name, JSON.stringify(next))
      } catch {
        // Tercih yazılamadıysa yalnızca bu oturumda geçerli kalır.
      }
    },
  ]
}
