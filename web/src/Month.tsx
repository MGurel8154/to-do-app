import {
  useEffect,
  useImperativeHandle,
  useLayoutEffect,
  useRef,
  useState,
  type PointerEvent as ReactPointerEvent,
  type Ref,
} from 'react'
import { entryKey, type Category, type Entry } from './api.ts'
import type { CalendarHandle, Selection } from './Calendar.tsx'
import { Check, isUrgent, Urgent } from './Check.tsx'
import { Glide } from './Glide.tsx'
import { Icon } from './Icon.tsx'
import { monthGrid, monthRows, type MonthRow } from './month.ts'
import { clock, DAY, formatDay, toDay, toMinutes, weekday } from './time.ts'
import { tr } from './tr.ts'

const DRAG_THRESHOLD_PX = 4
const DOUBLE_CLICK_MS = 450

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
  const cell = document.elementFromPoint(x, y)?.closest<HTMLElement>('.month [data-day]')
  return cell ? Number(cell.dataset.day) : null
}

export function Month(props: Props) {
  const { entries, categories, selection, onSelect } = props
  const { from, to, first, weeks } = monthGrid(props.anchor)
  const today = Math.floor(props.now / DAY)
  const body = useRef<HTMLDivElement>(null)
  const stopDrag = useRef<(() => void) | null>(null)
  const justDragged = useRef(false)
  const lastClick = useRef({ key: '', at: 0 })
  const [drag, setDrag] = useState<Drag | null>(null)
  const [capacity, setCapacity] = useState(3)
  const [expanded, setExpanded] = useState<number | null>(null)

  useImperativeHandle(props.ref, () => ({ schedule: (event, entry) => begin(event, entry, null) }))
  useEffect(() => () => stopDrag.current?.(), [])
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

  function begin(event: ReactPointerEvent, entry: Entry, grabbed: number | null) {
    if (event.button !== 0 || event.pointerType === 'touch' || stopDrag.current) return
    const { pointerId, clientX, clientY } = event
    let current: Drag | null = null
    const move = (e: PointerEvent) => {
      if (e.pointerId !== pointerId) return
      if (!current) {
        if (Math.hypot(e.clientX - clientX, e.clientY - clientY) < DRAG_THRESHOLD_PX) return
        setExpanded(null)
        if (grabbed !== null) onSelect({ type: 'entry', key: entryKey(entry) })
      }
      current = { entry, day: dayAt(e.clientX, e.clientY), x: e.clientX, y: e.clientY }
      setDrag(current)
    }
    const stop = () => {
      window.removeEventListener('pointermove', move)
      window.removeEventListener('pointerup', up)
      window.removeEventListener('pointercancel', stop)
      window.removeEventListener('blur', stop)
      window.removeEventListener('keydown', key, true)
      if (current) {
        // Bırakmanın ardından gelen click seçimi değiştirmesin.
        justDragged.current = true
        setTimeout(() => (justDragged.current = false))
      }
      stopDrag.current = null
      setDrag(null)
    }
    const up = (e: PointerEvent) => {
      if (e.pointerId !== pointerId) return
      const day = current?.day ?? null
      stop()
      if (day !== null && day !== grabbed) props.onDrop(entry, day, grabbed)
    }
    const key = (e: KeyboardEvent) => {
      if (e.key !== 'Escape') return
      e.stopPropagation()
      stop()
    }
    window.addEventListener('pointermove', move)
    window.addEventListener('pointerup', up)
    window.addEventListener('pointercancel', stop)
    window.addEventListener('blur', stop)
    window.addEventListener('keydown', key, true)
    stopDrag.current = stop
  }

  /** Çift tık elle sayılır: iOS çift dokunuşta dblclick olayını her zaman göndermez. */
  function isSecondClick(key: string) {
    const at = performance.now()
    const second = lastClick.current.key === key && at - lastClick.current.at < DOUBLE_CLICK_MS
    lastClick.current = { key: second ? '' : key, at }
    return second
  }

  const color = (e: Entry) => categories.find((c) => c.id === e.categoryId)?.color ?? 'gray'

  const row = ({ entry, deadline }: MonthRow, day: number) => {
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
    return (
      <div
        key={`${key}${deadline ? '!' : ''}`}
        className={className.filter(Boolean).join(' ')}
        data-id={entry.id}
        data-occurrence={entry.occurrence}
        data-glide={`${key}${deadline ? '!' : ''}${entry.start && !deadline ? `+${day - toDay(entry.start)}` : ''}`}
        role="button"
        tabIndex={0}
        title={`${deadline ? `${tr.deadline}: ` : ''}${entry.title}\n${tr.doubleClickEdits}`}
        aria-label={`${deadline ? `${tr.deadline}: ` : ''}${entry.title}${time ? `, ${time}` : ''}${entry.priority === 3 ? `, ${tr.highPriority}` : ''}`}
        // Deadline, planı değil teslim tarihini gösterir; sürüklenerek yanlışlıkla değişmesin.
        onPointerDown={(e) => !deadline && begin(e, entry, day)}
        onFocus={() => onSelect({ type: 'entry', key })}
        onClick={(e) => {
          e.stopPropagation()
          if (justDragged.current) return
          onSelect({ type: 'entry', key })
          if (isSecondClick(key)) props.onOpen(entry)
        }}
        onKeyDown={(e) => e.key === 'Enter' && e.target === e.currentTarget && props.onOpen(entry)}
      >
        {entry.kind === 'task' ? <Check entry={entry} onToggle={props.onToggle} /> : <i className="dot" />}
        {deadline && <Icon name="flag" size={12} />}
        {time ? <time className={isUrgent(entry) ? 'urgent' : ''}>{time}</time> : <Urgent entry={entry} />}
        <strong>{entry.title}</strong>
      </div>
    )
  }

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
      {drag && (
        <div className="ghost" style={{ left: drag.x, top: drag.y }}>
          {drag.entry.title}
        </div>
      )}
    </section>
  )
}
