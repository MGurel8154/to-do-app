import {
  useCallback,
  useEffect,
  useImperativeHandle,
  useLayoutEffect,
  useRef,
  useState,
  type MouseEvent,
  type PointerEvent as ReactPointerEvent,
  type Ref,
} from 'react'
import { entryKey, type Category, type Entry } from './api.ts'
import { LONG_PRESS_MS, LONG_PRESS_SLOP_PX, type CalendarHandle, type Grab, type Selection } from './Calendar.tsx'
import { Check, isUrgent, Urgent } from './Check.tsx'
import { Ghost } from './Ghost.tsx'
import { Glide } from './Glide.tsx'
import { Icon } from './Icon.tsx'
import { monthGrid, monthRows, type MonthRow } from './month.ts'
import { Peek } from './Peek.tsx'
import { clock, DAY, formatDay, toDay, toMinutes, weekday } from './time.ts'
import { tr } from './tr.ts'

const DRAG_THRESHOLD_PX = 4
const DOUBLE_CLICK_MS = 450
/** Fare takvimde gezerken kutular açılıp kapanmasın. */
const PEEK_DELAY_MS = 150

const noHover = matchMedia('(hover: none)').matches

type Drag = { entry: Entry; day: number | null; x: number; y: number }

type Props = {
  ref: Ref<CalendarHandle>
  entries: Entry[]
  categories: Category[]
  /** Gösterilen aydaki herhangi bir gün. */
  anchor: number
  now: number
  selection: Selection
  onSelect: (selection: Selection) => void
  /** Öğe, tutulduğu günden (listeden geliyorsa null) başka bir güne bırakıldı. */
  onDrop: (entry: Entry, day: number, grabbed: number | null) => void
  onOpen: (entry: Entry) => void
  onCreate: (day: number) => void
  onToggle: (entry: Entry) => void
  /** Farenin üzerinde durduğu gün; Ctrl+V buraya yapıştırır. */
  onHover: (day: number | null) => void
  /** Aramada seçilen öğe; hücreye sığmayıp gizlendiyse gün listesi açılır. */
  reveal: string | null
  onRevealed: () => void
}

const dayAt = (x: number, y: number) => {
  // Sürüklemenin ilk anında öne çıkan kutu hâlâ üstte olabilir.
  const top = document.elementsFromPoint(x, y).find((e) => !e.closest('.peek'))
  const cell = top?.closest<HTMLElement>('.month [data-day]')
  return cell ? Number(cell.dataset.day) : null
}

export function Month(props: Props) {
  const { entries, categories, selection, onSelect } = props
  const { from, to, first, weeks } = monthGrid(props.anchor)
  const today = Math.floor(props.now / DAY)
  const body = useRef<HTMLDivElement>(null)
  const stopDrag = useRef<(() => void) | null>(null)
  const dragging = useRef(false)
  const justDragged = useRef(false)
  const lastClick = useRef({ key: '', at: 0 })
  const [drag, setDrag] = useState<Drag | null>(null)
  const [capacity, setCapacity] = useState(3)
  const [expanded, setExpanded] = useState<number | null>(null)
  const [peek, setPeek] = useState<{ id: string; day: number; node: HTMLElement; closing: boolean } | null>(null)
  const peekTimer = useRef(0)
  /** Açılan ya da açılmayı bekleyen kutucuk. */
  const peekFor = useRef<HTMLElement | null>(null)
  const peekQuietUntil = useRef(0)
  const closePeek = useCallback(() => {
    clearTimeout(peekTimer.current)
    peekFor.current = null
    setPeek((p) => p && { ...p, closing: true })
  }, [])
  const removePeek = useCallback(() => {
    closePeek()
    setPeek(null)
  }, [closePeek])
  /** Esc ve kaydırma: kutu kalkınca altında kalan fare, onu hemen yeniden açmasın. */
  const dismissPeek = useCallback(() => {
    peekQuietUntil.current = performance.now() + 250
    closePeek()
  }, [closePeek])
  useEffect(() => () => clearTimeout(peekTimer.current), [])

  useImperativeHandle(props.ref, () => ({ schedule: (event, entry) => begin(event, entry, null), cancel: () => stopDrag.current?.() }))
  useEffect(() => {
    // Basılı tutup taşırken tarayıcı sayfayı kaydırmaya başlamasın. React'in dokunma dinleyicisi pasiftir, bunu yapamaz.
    const element = body.current!
    const block = (e: TouchEvent) => dragging.current && e.preventDefault()
    element.addEventListener('touchmove', block, { passive: false })
    return () => {
      element.removeEventListener('touchmove', block)
      stopDrag.current?.()
    }
  }, [])
  useEffect(() => setExpanded(null), [first])

  useEffect(() => {
    if (!props.reveal) return
    for (let day = first; day < first + weeks * 7; day++) {
      const at = monthRows(entries, day).findIndex((r) => entryKey(r.entry) === props.reveal)
      if (at < 0) continue
      setExpanded(at >= shownCount(monthRows(entries, day).length) ? day : null)
      return props.onRevealed()
    }
  }, [props.reveal, entries, first, capacity])

  /** Sığmıyorsa son satır "+N daha" düğmesine ayrılır. */
  const shownCount = (total: number) => (total > capacity ? capacity - 1 : total)

  // Hücreye kaç satır sığdığı, ekran boyu ve yazı boyutuyla değişir; ölçülür.
  useLayoutEffect(() => {
    const element = body.current!
    const measure = () => {
      const style = getComputedStyle(element)
      const row = parseFloat(style.getPropertyValue('--row'))
      const head = parseFloat(style.getPropertyValue('--head'))
      setCapacity(Math.max(1, Math.floor((element.clientHeight / weeks - head) / row)))
    }
    measure()
    const observer = new ResizeObserver(measure)
    observer.observe(element)
    return () => observer.disconnect()
  }, [weeks])

  useEffect(() => {
    if (expanded === null) return
    const close = (e: Event) => {
      if (e instanceof KeyboardEvent ? e.key === 'Escape' : !(e.target as Element).closest('.more-panel')) setExpanded(null)
    }
    window.addEventListener('pointerdown', close)
    window.addEventListener('keydown', close)
    return () => {
      window.removeEventListener('pointerdown', close)
      window.removeEventListener('keydown', close)
    }
  }, [expanded])

  function begin(event: Grab, entry: Entry, grabbed: number | null) {
    if (event.button !== 0 || stopDrag.current) return
    const { pointerId, clientX, clientY } = event
    const longPress = event.pointerType === 'touch'
    let current: Drag | null = null
    let timer = 0
    const update = (x: number, y: number) => {
      current = { entry, day: dayAt(x, y), x, y }
      setDrag(current)
    }
    const start = (x: number, y: number) => {
      dragging.current = true
      removePeek()
      if (grabbed !== null) onSelect({ type: 'entry', key: entryKey(entry) })
      update(x, y)
    }
    const move = (e: PointerEvent) => {
      if (e.pointerId !== pointerId) return
      if (current) return update(e.clientX, e.clientY)
      const distance = Math.hypot(e.clientX - clientX, e.clientY - clientY)
      if (longPress) {
        if (distance > LONG_PRESS_SLOP_PX) stop()
      } else if (distance >= DRAG_THRESHOLD_PX) start(e.clientX, e.clientY)
    }
    const stop = () => {
      clearTimeout(timer)
      window.removeEventListener('pointermove', move)
      window.removeEventListener('pointerup', up)
      window.removeEventListener('pointercancel', cancel)
      window.removeEventListener('blur', stop)
      window.removeEventListener('keydown', key, true)
      if (current) {
        // Gün listesi sürüklerken yalnızca gizlenir: dokunulan kutucuk silinirse dokunma olayları kesilir.
        setExpanded(null)
        // Bırakmanın ardından gelen click seçimi değiştirmesin.
        justDragged.current = true
        setTimeout(() => (justDragged.current = false))
      }
      dragging.current = false
      stopDrag.current = null
      setDrag(null)
    }
    const up = (e: PointerEvent) => {
      if (e.pointerId !== pointerId) return
      const day = current?.day ?? null
      stop()
      if (day !== null && day !== grabbed) props.onDrop(entry, day, grabbed)
    }
    const cancel = (e: PointerEvent) => {
      if (e.pointerId === pointerId) stop()
    }
    const key = (e: KeyboardEvent) => {
      if (e.key !== 'Escape') return
      e.stopPropagation()
      stop()
    }
    window.addEventListener('pointermove', move)
    window.addEventListener('pointerup', up)
    window.addEventListener('pointercancel', cancel)
    window.addEventListener('blur', stop)
    window.addEventListener('keydown', key, true)
    stopDrag.current = stop
    if (event.held) start(clientX, clientY)
    else if (longPress) timer = window.setTimeout(() => start(clientX, clientY), LONG_PRESS_MS)
  }

  /** Çift tık elle sayılır: iOS çift dokunuşta dblclick olayını her zaman göndermez. */
  function isSecondClick(key: string) {
    const at = performance.now()
    const second = lastClick.current.key === key && at - lastClick.current.at < DOUBLE_CLICK_MS
    lastClick.current = { key: second ? '' : key, at }
    return second
  }

  const color = (e: Entry) => categories.find((c) => c.id === e.categoryId)?.color ?? 'gray'

  const rowId = ({ entry, deadline }: MonthRow) => `${entryKey(entry)}${deadline ? '!' : ''}`

  /** Adı kesilmiş kutucuğu, bekledikten sonra bütün adıyla öne çıkarır. */
  function openPeek(r: MonthRow, day: number, node: HTMLElement) {
    if (performance.now() < peekQuietUntil.current) return
    clearTimeout(peekTimer.current)
    peekFor.current = node
    peekTimer.current = window.setTimeout(() => {
      const name = node.querySelector('strong')
      if (name && name.scrollWidth > name.clientWidth && !stopDrag.current) setPeek({ id: rowId(r), day, node, closing: false })
    }, PEEK_DELAY_MS)
  }

  /** Dokunmatikte üzerine gelinmez: dokunulan kutucuk açılır ve seçili kaldıkça açık durur. */
  function tapPeek(r: MonthRow, day: number, node: HTMLElement) {
    const name = node.querySelector('strong')!
    // Ay hücresindeki yazı küçük ve saatsizdir, ad sığsa da açılır; gün listesinde yalnızca kesilen ad.
    if (node.closest('.more-panel') && name.scrollWidth <= name.clientWidth) return
    peekFor.current = node
    setPeek({ id: rowId(r), day, node, closing: false })
  }

  /** Kutucuğun ve öne çıkan kopyasının ortak görünümü. */
  const look = ({ entry, deadline }: MonthRow, day: number) => {
    const key = entryKey(entry)
    const time = deadline
      ? entry.deadline.length > 10 && clock(toMinutes(entry.deadline))
      : !entry.allDay && toDay(entry.start) === day && clock(toMinutes(entry.start))
    const className = [
      'pill',
      color(entry),
      deadline && 'deadline',
      (entry.allDay || deadline) && 'filled',
      entry.done && 'done',
      entry.overdue && 'overdue',
      isUrgent(entry) && 'has-urgent',
      selection?.type === 'entry' && selection.key === key && 'selected',
      drag && entryKey(drag.entry) === key && 'origin',
    ]
    return {
      time,
      className: className.filter(Boolean).join(' '),
      content: (
        <>
          {entry.kind === 'task' ? <Check entry={entry} onToggle={props.onToggle} /> : <i className="dot" />}
          {deadline && <Icon name="flag" size={12} />}
          {time ? <time className={isUrgent(entry) ? 'urgent' : ''}>{time}</time> : <Urgent entry={entry} />}
          <strong>{entry.title}</strong>
        </>
      ),
    }
  }

  const actions = ({ entry, deadline }: MonthRow, day: number) => {
    const key = entryKey(entry)
    return {
      // Deadline, planı değil teslim tarihini gösterir; sürüklenerek yanlışlıkla değişmesin.
      onPointerDown: (e: ReactPointerEvent) => void (!deadline && begin(e, entry, day)),
      // Android'de basılı tutmak sağ tık menüsünü açıp taşımayı keser.
      onContextMenu: (e: MouseEvent) => stopDrag.current && e.preventDefault(),
      onClick: (e: MouseEvent) => {
        e.stopPropagation()
        if (justDragged.current) return
        onSelect({ type: 'entry', key })
        if (!isSecondClick(key)) return
        removePeek()
        props.onOpen(entry)
      },
    }
  }

  const row = (r: MonthRow, day: number) => {
    const { entry, deadline } = r
    const key = entryKey(entry)
    const { time, className, content } = look(r, day)
    return (
      <div
        key={rowId(r)}
        className={className}
        data-id={entry.id}
        data-occurrence={entry.occurrence}
        data-glide={`${rowId(r)}${entry.start && !deadline ? `+${day - toDay(entry.start)}` : ''}`}
        role="button"
        tabIndex={0}
        aria-label={`${deadline ? `${tr.deadline}: ` : ''}${entry.title}${time ? `, ${time}` : ''}${entry.priority === 3 ? `, ${tr.highPriority}` : ''}`}
        {...actions(r, day)}
        onClick={(e) => {
          const opening = noHover && !justDragged.current
          actions(r, day).onClick(e)
          if (opening) tapPeek(r, day, e.currentTarget)
        }}
        onPointerEnter={(e) => e.pointerType !== 'touch' && openPeek(r, day, e.currentTarget)}
        onPointerLeave={(e) => {
          // Öne çıkan kutu farenin altına gelince de asıl kutucuktan çıkılmış olur.
          const to = e.relatedTarget
          if (!(to instanceof Element && to.closest('.peek:not(.closing)'))) closePeek()
        }}
        onFocus={(e) => {
          onSelect({ type: 'entry', key })
          if (e.currentTarget.matches(':focus-visible')) openPeek(r, day, e.currentTarget)
        }}
        onBlur={(e) => {
          const hovered = e.currentTarget.matches(':hover') || document.querySelector('.peek:hover')
          if (peekFor.current === e.currentTarget && !hovered) closePeek()
        }}
        onKeyDown={(e) => e.key === 'Enter' && e.target === e.currentTarget && props.onOpen(entry)}
      >
        {content}
      </div>
    )
  }

  const peeked = peek && monthRows(entries, peek.day).find((r) => rowId(r) === peek.id)
  const peekLook = peeked && look(peeked, peek.day)
  const peekSelected = peeked && selection?.type === 'entry' && selection.key === entryKey(peeked.entry)
  useEffect(() => {
    if (noHover && peeked && !peekSelected) closePeek()
  }, [peeked, peekSelected, closePeek])

  return (
    <section className={`month ${drag ? 'is-dragging' : ''}`} aria-label={tr.calendar}>
      <header>
        {tr.days.map((name) => (
          <span key={name}>{name}</span>
        ))}
      </header>
      <div className="month-body" ref={body} style={{ gridTemplateRows: `repeat(${weeks}, minmax(0, 1fr))` }}>
        <Glide select=".cell > .pill" watch={entries} scope={first} still={() => justDragged.current}>
        {Array.from({ length: weeks * 7 }, (_, i) => first + i).map((day) => {
          const rows = monthRows(entries, day)
          const shown = shownCount(rows.length)
          const label = formatDay(day, tr.locale, { day: 'numeric', month: 'long', weekday: 'long' })
          const classes = [
            'cell',
            (day < from || day >= to) && 'outside',
            weekday(day) > 4 && 'weekend',
            day === today && 'today',
            drag?.day === day && 'target',
            peek?.day === day && !peek.closing && 'peeked',
          ]
          return (
            <div
              key={day}
              className={classes.filter(Boolean).join(' ')}
              data-day={day}
              role="group"
              aria-label={label}
              onPointerEnter={() => props.onHover(day)}
              onPointerLeave={() => props.onHover(null)}
              onClick={() => {
                if (justDragged.current) return
                onSelect(null)
                if (isSecondClick(`day ${day}`)) props.onCreate(day)
              }}
            >
              <b>{formatDay(day, tr.locale, { day: 'numeric' })}</b>
              {rows.slice(0, shown).map((r) => row(r, day))}
              {shown < rows.length && (
                <button
                  type="button"
                  className="more"
                  aria-expanded={expanded === day}
                  aria-label={tr.moreItems(rows.length - shown)}
                  onClick={(e) => {
                    e.stopPropagation()
                    setExpanded(day)
                  }}
                >
                  +{rows.length - shown} <span>{tr.more}</span>
                </button>
              )}
              {expanded === day && (
                <div
                  className={`more-panel ${weekday(day) > 3 ? 'from-right' : ''} ${day - first >= (weeks * 7) / 2 ? 'from-bottom' : ''}`}
                  role="dialog"
                  aria-label={label}
                  onClick={(e) => e.stopPropagation()}
                >
                  <h3>{label}</h3>
                  {rows.map((r) => row(r, day))}
                </div>
              )}
            </div>
          )
        })}
        </Glide>
      </div>
      {peek && peekLook && (
        <Peek key={`${peek.id} ${peek.day}`} node={peek.node} className={peekLook.className} closing={peek.closing} onClose={dismissPeek} onClosed={removePeek}
          actions={{
            ...actions(peeked, peek.day),
            onPointerEnter: () => props.onHover(peek.day),
            onPointerLeave: () => {
              props.onHover(null)
              closePeek()
            },
          }}
        >
          {peekLook.content}
        </Peek>
      )}
      {drag && <Ghost x={drag.x} y={drag.y} title={drag.entry.title} />}
    </section>
  )
}
