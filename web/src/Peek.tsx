import { useEffect, useLayoutEffect, useRef, type HTMLAttributes, type ReactNode } from 'react'
import { createPortal } from 'react-dom'

const MAX_WIDTH = 360
const EDGE = 8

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
    style.fontSize = matchMedia('(hover: none)').matches ? '14px' : getComputedStyle(node).fontSize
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
