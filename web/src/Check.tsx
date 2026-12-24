import { useEffect, useRef } from 'react'
import type { Entry } from './api.ts'
import { Icon } from './Icon.tsx'
import { tr } from './tr.ts'

/** Yüksek öncelik kenarlıkla gösterilmez: kenarlık renkleri gecikme, seçim ve sıradaki işe ayrılmıştır. */
export const isUrgent = (entry: Entry) => entry.priority === 3 && !entry.done

/** Takvimde öncelik, yer kaplamasın diye saati boyar (time.urgent). Saati yazmayan kutucukta bu simge durur. */
export function Urgent({ entry }: { entry: Entry }) {
  if (!isUrgent(entry)) return null
  return (
    <span className="urgent" role="img" aria-label={tr.highPriority} title={tr.highPriority}>
      <Icon name="urgent" size={12} />
    </span>
  )
}

/** Tamamlanan işaretin çevresine bir halka yayar. */
export function ripple(check: HTMLElement) {
  if (matchMedia('(prefers-reduced-motion: reduce)').matches) return
  const color = getComputedStyle(check).borderTopColor
  check.animate(
    [
      { transform: 'scale(1)', outline: `4px solid ${color}`, outlineOffset: '0px' },
      { transform: 'scale(1.45)', outline: `3px solid ${color}`, outlineOffset: '7px', offset: 0.4 },
      { transform: 'scale(1)', outline: '1px solid transparent', outlineOffset: '18px' },
    ],
    { duration: 650, easing: 'ease-out' },
  )
}

export function Check({ entry, onToggle }: { entry: Entry; onToggle: (entry: Entry) => void }) {
  const button = useRef<HTMLButtonElement>(null)
  const before = useRef(entry.done)
  // Yalnızca gözün önünde tamamlanınca; ay değişince ekrana gelen eski tamamlanmışlarda değil.
  useEffect(() => {
    if (entry.done && !before.current) ripple(button.current!)
    before.current = entry.done
  }, [entry.done])
  return (
    <button
      ref={button}
      type="button"
      role="checkbox"
      aria-checked={entry.done}
      aria-label={`${entry.title}: ${entry.done ? tr.reopen : tr.complete}`}
      className="check"
      title={entry.done ? tr.reopen : tr.complete}
      onPointerDown={(e) => e.stopPropagation()}
      onDoubleClick={(e) => e.stopPropagation()}
      onClick={(e) => {
        e.stopPropagation()
        onToggle(entry)
      }}
    />
  )
}
