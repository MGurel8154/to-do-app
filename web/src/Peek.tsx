import { useCallback, useEffect, useLayoutEffect, useRef, useState, type FocusEvent, type HTMLAttributes, type PointerEvent, type ReactNode, type RefObject } from 'react'
import { createPortal } from 'react-dom'

const MAX_WIDTH = 360
const EDGE = 8
/** Fare takvimde gezerken kutular açılıp kapanmasın. */
const DELAY_MS = 150
const DOUBLE_CLICK_MS = 450

export const noHover = matchMedia('(hover: none)').matches

let lastClick = { key: '', at: 0 }
/**
 * Çift tık elle sayılır: iOS çift dokunuşta dblclick olayını her zaman göndermez, farede de ilk tık
 * kutucuğa, ikincisi öne çıkan kopyasına düşebilir.
 */
export function isSecondClick(key: string) {
  const at = performance.now()
  const second = lastClick.key === key && at - lastClick.at < DOUBLE_CLICK_MS
  lastClick = { key: second ? '' : key, at }
  return second
}

type Target = { id: string; day: number; node: HTMLElement }

/** Sığmayan kutucuğun ne zaman açılıp kapanacağı. Bir öğe tutulurken açılmaz, sürüklenirken kendiliğinden kapanmaz. */
export function usePeek(held: RefObject<unknown>, dragging: RefObject<boolean>) {
  const [peek, setPeek] = useState<(Target & { closing: boolean }) | null>(null)
  const timer = useRef(0)
  /** Açılan ya da açılmayı bekleyen kutucuk. */
  const waiting = useRef<HTMLElement | null>(null)
  const quietUntil = useRef(0)
  useEffect(() => () => clearTimeout(timer.current), [])

  const close = useCallback(() => {
    clearTimeout(timer.current)
    if (dragging.current) return
    waiting.current = null
    setPeek((p) => p && { ...p, closing: true })
  }, [dragging])
  const remove = useCallback(() => {
    clearTimeout(timer.current)
    waiting.current = null
    setPeek(null)
  }, [])
  /** Esc ve kaydırma: kutu kalkınca altında kalan fare, onu hemen yeniden açmasın. */
  const dismiss = useCallback(() => {
    quietUntil.current = performance.now() + 250
    close()
  }, [close])

  /** Kapanış bitti. Bu arada başka kutucuğun üzerine gelindiyse onun beklemesi sürer. */
  const closed = useCallback(() => setPeek(null), [])

  return {
    peek,
    close,
    closed,
    remove,
    dismiss,
    /** Bekledikten sonra, kutucuk o an sığmıyorsa açar. */
    hover(target: Target, clipped: (node: HTMLElement) => boolean) {
      if (performance.now() < quietUntil.current) return
      clearTimeout(timer.current)
      waiting.current = target.node
      timer.current = window.setTimeout(() => {
        if (clipped(target.node) && !held.current) setPeek({ ...target, closing: false })
      }, DELAY_MS)
    },
    /** Dokunmatikte üzerine gelinmez: dokunulan kutucuk açılır ve seçili kaldıkça açık durur. */
    tap(target: Target) {
      waiting.current = target.node
      setPeek({ ...target, closing: false })
    },
    leave(e: PointerEvent) {
      // Parmak kalkınca da gelir, üstelik tıktan önce; dokunmatikte kutu seçim bitince kapanır.
      if (e.pointerType === 'touch') return
      // Öne çıkan kutu farenin altına gelince de asıl kutucuktan çıkılmış olur.
      const to = e.relatedTarget
      if (!(to instanceof Element && to.closest('.peek:not(.closing)'))) close()
    },
    blur(e: FocusEvent) {
      const hovered = e.currentTarget.matches(':hover') || document.querySelector('.peek:hover')
      if (waiting.current === e.currentTarget && !hovered) close()
    },
  }
}

type Props = {
  /** Üstüne çizilen, adı kesilmiş kutucuk. */
  node: HTMLElement
  className: string
  children: ReactNode
  /** Asıl kutucuğun fare davranışları; kopya da aynı şekilde tıklanır ve sürüklenir. */
  actions: HTMLAttributes<HTMLElement>
  closing: boolean
  onClose: () => void
  /** Kapanış bitti ya da asıl kutucuk ekrandan kalktı. */
  onClosed: () => void
}

/**
 * Kesilen kutucuğun adını bütün gösteren kopyası. Takvim taşanı kestiği için sayfanın en üstünde
 * çizilir. Klavye ve ekran okuyucu asıl kutucuğu kullanır.
 */
export function Peek({ node, className, children, actions, closing, onClose, onClosed }: Props) {
  const box = useRef<HTMLDivElement>(null)

  // Her çizimde yeniden ölçülür: seçim veya kayıt, asıl kutucuğun yerini değiştirmiş olabilir.
  useLayoutEffect(() => {
    if (!node.isConnected) return onClosed()
    const { style } = box.current!
    const rect = node.getBoundingClientRect()
    style.setProperty('--w', `${rect.width}px`)
    style.setProperty('--h', `${rect.height}px`)
    // Telefonda hücredeki yazı küçüktür; açılan kopya okunur boyda olur.
    style.fontSize = noHover ? '14px' : getComputedStyle(node).fontSize
    style.maxWidth = `${Math.min(Math.max(MAX_WIDTH, rect.width), innerWidth - 2 * EDGE)}px`
    const { offsetWidth, offsetHeight } = box.current!
    const left = Math.max(EDGE, Math.min(rect.left, innerWidth - EDGE - offsetWidth))
    const top = Math.max(EDGE, Math.min(rect.top, innerHeight - EDGE - offsetHeight))
    style.left = `${left}px`
    style.top = `${top}px`
    style.setProperty('--x', `${rect.left - left}px`)
    style.setProperty('--y', `${rect.top - top}px`)
    // Kapalı hâl, ölçüler yazıldıktan sonra bir kez hesaplanmalı; geçiş oradan başlar.
    void getComputedStyle(box.current!).clipPath
    box.current!.dataset.open = ''
    for (const button of box.current!.querySelectorAll('button')) button.tabIndex = -1
  })

  // Hareket kapalıysa beklenecek geçiş yoktur, hemen kalkar.
  useEffect(() => {
    if (!closing) return
    let stale = false
    void Promise.allSettled(box.current!.getAnimations().map((a) => a.finished)).then(() => stale || onClosed())
    return () => void (stale = true)
  }, [closing, onClosed])

  useEffect(() => {
    const key = (e: KeyboardEvent) => e.key === 'Escape' && onClose()
    window.addEventListener('keydown', key)
    window.addEventListener('scroll', onClose, true)
    window.addEventListener('resize', onClose)
    return () => {
      window.removeEventListener('keydown', key)
      window.removeEventListener('scroll', onClose, true)
      window.removeEventListener('resize', onClose)
    }
  }, [onClose])

  return createPortal(
    <div
      ref={box}
      className={`${className} peek ${closing ? 'closing' : ''}`}
      aria-hidden="true"
      {...actions}
      onMouseDown={(e) => {
        // Odak kopyaya değil, asıl kutucuğa gider.
        e.preventDefault()
        if (!(e.target as Element).closest('.check')) node.focus({ preventScroll: true })
      }}
    >
      {children}
    </div>,
    document.body,
  )
}
