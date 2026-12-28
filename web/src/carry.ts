import { useEffect, useLayoutEffect, useRef, useState, type PointerEvent as ReactPointerEvent, type RefObject } from 'react'
import type { Entry } from './api.ts'
import { LONG_PRESS_MS, LONG_PRESS_SLOP_PX, type CalendarHandle } from './Calendar.tsx'

/** Tutulan görevle üzerinde durunca (veya ikinci parmakla dokununca) çalışan düğmeler. */
const BUTTONS = '.toolbar .group button, .toolbar .segmented label'
const DWELL_MS = 500
const REPEAT_MS = 900
/** Sekmenin ve dönemin kayması bitince parmağın altındaki yer yeniden hesaplanır. */
const SETTLE_MS = 420

type Props = {
  calendar: RefObject<CalendarHandle | null>
  /** Listeleri saran öğe; parmak buradan kalkmadan sürükler. */
  source: RefObject<HTMLElement | null>
  /** Takvimin gösterdiği dönem; değişince sürükleme yeni görünümde sürer. */
  shown: string
  onStart: () => void
  /** Görev takvime bırakılmadı. */
  onReturn: () => void
}

/**
 * Listedeki göreve basılı tutunca onu takvime taşır. Sürüklemeyi takvim görünümleri kendileri yürütür;
 * burası parmağı izler, düğmeleri çalıştırır ve görünüm değiştikçe işi yenisine devreder.
 */
export function useCarry(props: Props) {
  const [carrying, setCarrying] = useState<Entry | null>(null)
  const latest = useRef(props)
  latest.current = props
  const active = useRef(false)
  const dropped = useRef(false)
  const point = useRef({ pointerId: 0, x: 0, y: 0 })
  const stop = useRef<(() => void) | null>(null)

  useEffect(() => {
    // Dinleyici dokunmadan önce ve pasif olmadan durmalı; yoksa iPhone sayfayı kaydırmaya başlar.
    const element = latest.current.source.current!
    const block = (e: TouchEvent) => active.current && e.preventDefault()
    element.addEventListener('touchmove', block, { passive: false })
    return () => {
      element.removeEventListener('touchmove', block)
      stop.current?.()
    }
  }, [])

  useLayoutEffect(() => {
    if (!carrying) return
    const place = () => {
      const { pointerId, x, y } = point.current
      const view = latest.current.calendar.current
      view?.cancel()
      view?.schedule({ pointerId, button: 0, pointerType: 'touch', clientX: x, clientY: y, held: true }, carrying)
    }
    place()
    const timer = setTimeout(place, SETTLE_MS)
    return () => clearTimeout(timer)
  }, [carrying, props.shown])

  function begin(event: ReactPointerEvent, entry: Entry) {
    if (event.button !== 0 || stop.current) return
    const { pointerId, clientX, clientY } = event
    const lifted = { x: clientX, y: clientY }
    point.current = { pointerId, ...lifted }
    let moved = false
    let over: HTMLElement | null = null
    let due = 0
    let ticker = 0

    const press = (button: Element) => (button.querySelector('input') ?? (button as HTMLElement)).click()
    const tick = () => {
      const element = document.elementFromPoint(point.current.x, point.current.y)?.closest<HTMLElement>(`${BUTTONS}, .carry-cancel`) ?? null
      const now = performance.now()
      if (element !== over) {
        over?.removeAttribute('data-over')
        over = element
        over?.setAttribute('data-over', '')
        due = now + DWELL_MS
      } else if (over?.matches(BUTTONS) && now >= due) {
        press(over)
        // İleri ve geri, üzerinde durdukça sürer; diğerleri bir kez çalışır.
        due = over.matches('.icon-button') ? now + REPEAT_MS : Infinity
      }
    }
    const start = () => {
      active.current = true
      dropped.current = false
      ticker = window.setInterval(tick, 80)
      window.addEventListener('touchstart', second, { passive: false, capture: true })
      window.addEventListener('touchmove', hold, { passive: false })
      latest.current.onStart()
      setCarrying(entry)
    }
    const timer = window.setTimeout(start, LONG_PRESS_MS)

    /** İkinci parmak: tarayıcı iki parmakta tıklama üretmez, ayrıca yakınlaştırmaya kalkışır. */
    const second = (e: TouchEvent) => {
      e.preventDefault()
      for (const touch of e.changedTouches) {
        const button = (touch.target as Element).closest?.(BUTTONS)
        if (button) press(button)
      }
    }
    /** İkinci parmak kayarsa tarayıcı yakınlaştırmaya başlayıp sürüklemeyi keserdi. */
    const hold = (e: TouchEvent) => e.preventDefault()
    const move = (e: PointerEvent) => {
      if (e.pointerId !== pointerId) return
      point.current = { pointerId, x: e.clientX, y: e.clientY }
      const distance = Math.hypot(e.clientX - lifted.x, e.clientY - lifted.y)
      if (active.current) moved ||= distance > LONG_PRESS_SLOP_PX
      else if (distance > LONG_PRESS_SLOP_PX) finish()
    }
    const finish = () => {
      clearTimeout(timer)
      clearInterval(ticker)
      over?.removeAttribute('data-over')
      window.removeEventListener('pointermove', move)
      window.removeEventListener('pointerup', up)
      window.removeEventListener('pointercancel', cancel)
      window.removeEventListener('blur', cancel)
      window.removeEventListener('contextmenu', menu, true)
      window.removeEventListener('touchstart', second, true)
      window.removeEventListener('touchmove', hold)
      stop.current = null
      if (!active.current) return
      setCarrying(null)
      // Bırakmayı takvim aynı olayda işler; sonucu ondan sonra belli olur.
      setTimeout(() => {
        active.current = false
        if (!dropped.current) latest.current.onReturn()
      })
    }
    const up = (e: PointerEvent) => {
      if (e.pointerId !== pointerId) return
      // Kıpırdatmadan bırakılan görev, parmağın altına rastlayan güne konmasın.
      if (active.current && !moved) latest.current.calendar.current?.cancel()
      finish()
    }
    const cancel = (e: Event) => {
      if (e instanceof PointerEvent && e.pointerId !== pointerId) return
      latest.current.calendar.current?.cancel()
      finish()
    }
    const menu = (e: Event) => e.preventDefault()

    window.addEventListener('pointermove', move)
    window.addEventListener('pointerup', up)
    window.addEventListener('pointercancel', cancel)
    window.addEventListener('blur', cancel)
    window.addEventListener('contextmenu', menu, true)
    stop.current = finish
  }

  return { carrying, begin, active, onDropped: () => void (dropped.current = true) }
}
