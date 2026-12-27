import { useLayoutEffect, useRef, type ReactNode } from 'react'

/** Seçimin düğmeleri. Seçim kalkınca bir kopyası kısa süre kalıp aşağı doğru solar. */
export function Actions({ label, children }: { label: string; children: ReactNode }) {
  const bar = useRef<HTMLDivElement>(null)
  useLayoutEffect(() => {
    const node = bar.current!
    return () => {
      const rect = node.getBoundingClientRect()
      if (!rect.width || matchMedia('(prefers-reduced-motion: reduce)').matches) return
      const clone = node.cloneNode(true) as HTMLElement
      clone.classList.add('leaving')
      clone.inert = true
      clone.ariaHidden = 'true'
      Object.assign(clone.style, { left: `${rect.left}px`, top: `${rect.top}px`, width: `${rect.width}px`, height: `${rect.height}px` })
      document.body.append(clone)
      clone
        .animate([{ opacity: 1, translate: '0 0' }, { opacity: 0, translate: '0 14px' }], { duration: 120, easing: 'ease-out', fill: 'both' })
        .finished.finally(() => clone.remove())
    }
  }, [])
  return (
    <div className="actions" role="toolbar" aria-label={label} ref={bar}>
      {children}
    </div>
  )
}
