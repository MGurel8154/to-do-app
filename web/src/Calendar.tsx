import {
  useEffect,
  useImperativeHandle,
  useLayoutEffect,
  useRef,
  useState,
  type MouseEvent as ReactMouseEvent,
  type PointerEvent as ReactPointerEvent,
  type Ref,
} from 'react'
import { entryKey, type Category, type Entry } from './api.ts'
import { Check, isUrgent, Urgent } from './Check.tsx'
import { Ghost } from './Ghost.tsx'
import { layoutDay, type Placed } from './layout.ts'
import { isSecondClick, noHover, Peek, usePeek } from './Peek.tsx'
import { defaultTuning, snapMinutes, SpeedTracker } from './snap.ts'
import { clock, DAY, formatDay, minuteOfDay, toDay, toMinutes, weekday } from './time.ts'
import { tr } from './tr.ts'

const HOUR_HEIGHT = 64
const PX_PER_MINUTE = HOUR_HEIGHT / 60
const SLOT = 15
const MIN_DURATION = 15
const DRAG_THRESHOLD_PX = 3
const SIDE_EDGE_PX = 28
const SIDE_STEP_PX = 6
export const LONG_PRESS_MS = 350
export const LONG_PRESS_SLOP_PX = 8
const SCROLL_EDGE_PX = 48
const SCROLL_MAX_PX = 12
const NO_ORIGIN = -1e9

export type DragKind = 'move' | 'start' | 'end' | 'schedule' | 'create'
export type Selection = { type: 'entry'; key: string } | { type: 'slot'; at: number } | null
/** held: öğe zaten elde; eşik veya basılı tutma beklenmez. */
export type Grab = Pick<ReactPointerEvent, 'button' | 'pointerId' | 'pointerType' | 'clientX' | 'clientY'> & { stopPropagation?: () => void; held?: boolean }

export type CalendarHandle = {
  schedule: (event: Grab, entry: Entry) => void
  /** Süren sürüklemeyi bırakmadan bitirir. */
  cancel: () => void
}

type Drag = { kind: DragKind; entry: Entry; start: number; end: number; over: boolean; x: number; y: number }
type Segment = { entry: Entry; start: number; end: number; first: boolean; last: boolean }

type Props = {
  ref: Ref<CalendarHandle>
  entries: Entry[]
  categories: Category[]
  firstDay: number
  dayCount: number
  now: number
  /** Aralık çizilirken önizlemede gösterilecek boş öğe. */
  blank: (at: number) => Entry
  selection: Selection
  onSelect: (selection: Selection) => void
  onDrop: (entry: Entry, start: number, duration: number) => void
  onOpen: (entry: Entry) => void
  /** duration yalnızca aralık sürüklenerek seçildiyse gelir. */
  onCreate: (at: number, duration?: number) => void
  onToggle: (entry: Entry) => void
}

const clamp = (value: number, min: number, max: number) => Math.min(max, Math.max(min, value))
const span = (e: Entry) => ({ start: toMinutes(e.start), end: toMinutes(e.start) + e.duration })
const top = (minutes: number) => minutes * PX_PER_MINUTE

/** Başlık veya saat kutucuğa sığmıyor ya da saat yer olmadığı için hiç yazılmıyor. */
const textClipped = (node: HTMLElement) =>
  [...node.querySelectorAll<HTMLElement>('.text > *')].some(
    (e) => e.offsetWidth === 0 || e.scrollWidth > e.clientWidth || (!node.matches('.short') && e.getBoundingClientRect().bottom > node.getBoundingClientRect().bottom),
  )

export function Calendar(props: Props) {
  const { entries, categories, firstDay, dayCount, now, selection, onSelect } = props
  const scroller = useRef<HTMLDivElement>(null)
  const header = useRef<HTMLElement>(null)
  const hours = useRef<HTMLDivElement>(null)
  const columns = useRef<HTMLDivElement>(null)
  const stopDrag = useRef<(() => void) | null>(null)
  const dragging = useRef(false)
  const justDragged = useRef(false)
  const [drag, setDrag] = useState<Drag | null>(null)
  const { peek, close: closePeek, closed: peekClosed, remove: removePeek, dismiss: dismissPeek, ...peeking } = usePeek(stopDrag, dragging)

  useImperativeHandle(props.ref, () => ({ schedule: (event, entry) => begin(event, entry, 'schedule'), cancel: () => stopDrag.current?.() }))

  useLayoutEffect(() => {
    scroller.current!.scrollTop = 8 * HOUR_HEIGHT
  }, [])

  useEffect(() => {
    // Basılı tutup taşırken sayfanın kaymasını yalnızca pasif olmayan dinleyici engelleyebilir.
    const box = scroller.current!
    const block = (e: TouchEvent) => dragging.current && e.preventDefault()
    box.addEventListener('touchmove', block, { passive: false })
    return () => {
      box.removeEventListener('touchmove', block)
      stopDrag.current?.()
    }
  }, [])

  function begin(event: Grab, entry: Entry, kind: DragKind) {
    if (event.button !== 0 || stopDrag.current) return
    event.stopPropagation?.()

    const pointerId = event.pointerId
    const longPress = event.pointerType === 'touch' && kind === 'move'
    const down = { x: event.clientX, y: event.clientY }
    const origin = kind === 'schedule' ? { start: 0, end: entry.allDay ? 60 : entry.duration } : span(entry)
    const edge = kind === 'end' ? origin.end : origin.start
    const edgeDay = Math.floor((kind === 'end' ? edge - 1 : edge) / DAY)
    const tracker = new SpeedTracker()
    let pointer = down
    let current: Drag | null = null
    let frame = 0
    let timer = 0

    const inside = () => {
      const box = scroller.current!.getBoundingClientRect()
      const roof = kind === 'schedule' ? box.top + header.current!.offsetHeight : box.top
      return pointer.x >= hours.current!.getBoundingClientRect().right && pointer.x <= box.right && pointer.y >= roof && pointer.y <= box.bottom
    }
    /** İmlecin gösterdiği an. Boyutlandırmada gün sabittir; yana kayan el süreyi 24 saat değiştirmez. */
    const pointed = () => {
      const rect = columns.current!.getBoundingClientRect()
      const column = clamp(Math.floor(((pointer.x - rect.left) / rect.width) * dayCount), 0, dayCount - 1)
      const day = kind === 'start' || kind === 'end' || kind === 'create' ? edgeDay : firstDay + column
      return day * DAY + clamp((pointer.y - rect.top) / PX_PER_MINUTE, 0, DAY)
    }
    const grab = kind === 'schedule' ? 6 : kind === 'create' ? 0 : pointed() - edge

    const update = () => {
      const raw = pointed() - grab
      const anchor = kind === 'schedule' ? NO_ORIGIN : edge + Math.round((raw - edge) / DAY) * DAY
      const at = snapMinutes(raw, tracker.fine, defaultTuning.strongRadius, anchor)
      let { start, end } = origin
      if (kind === 'start') start = Math.min(at, end - MIN_DURATION)
      else if (kind === 'create') {
        // Aşağı çekince bitiş, yukarı çekince başlangıç açılır; ilk kare hep seçimin içindedir.
        if (at > start) end = Math.max(at, end)
        else start = at
      } else if (kind === 'end') end = Math.max(at, start + MIN_DURATION)
      else [start, end] = [at, at + end - start]
      current = { kind, entry, start, end, over: kind !== 'schedule' || inside(), x: pointer.x, y: pointer.y }
      setDrag(current)
    }

    const autoScroll = () => {
      const box = scroller.current!
      const rect = box.getBoundingClientRect()
      const above = rect.top + header.current!.offsetHeight + SCROLL_EDGE_PX - pointer.y
      const below = pointer.y - (rect.bottom - SCROLL_EDGE_PX)
      const overshoot = !current?.over ? 0 : above > 0 ? -above : Math.max(0, below)
      if (overshoot !== 0) {
        const before = box.scrollTop
        box.scrollTop += clamp(overshoot / 4, -SCROLL_MAX_PX, SCROLL_MAX_PX)
        if (box.scrollTop !== before) update()
      }
      // Telefonda hafta ekrana sığmaz; kenarda durunca yana da kayar.
      const side = !current?.over || (kind !== 'schedule' && kind !== 'move') ? 0 : pointer.x < hours.current!.getBoundingClientRect().right + SIDE_EDGE_PX ? -1 : pointer.x > rect.right - SIDE_EDGE_PX ? 1 : 0
      if (side !== 0) {
        const before = box.scrollLeft
        box.scrollLeft += side * SIDE_STEP_PX
        if (box.scrollLeft !== before) update()
      }
      frame = requestAnimationFrame(autoScroll)
    }

    const start = () => {
      dragging.current = true
      if (kind === 'create') onSelect(null)
      else if (kind !== 'schedule') onSelect({ type: 'entry', key: entryKey(entry) })
      frame = requestAnimationFrame(autoScroll)
      update()
    }
    const move = (e: PointerEvent) => {
      if (e.pointerId !== pointerId) return
      pointer = { x: e.clientX, y: e.clientY }
      tracker.move(e.timeStamp, pointer.x, pointer.y, defaultTuning.slowSpeed)
      if (dragging.current) return update()
      const distance = Math.hypot(pointer.x - down.x, pointer.y - down.y)
      if (longPress) {
        if (distance > LONG_PRESS_SLOP_PX) stop()
      } else if (distance >= DRAG_THRESHOLD_PX) start()
    }
    const stop = () => {
      clearTimeout(timer)
      cancelAnimationFrame(frame)
      window.removeEventListener('pointermove', move)
      window.removeEventListener('pointerup', up)
      window.removeEventListener('pointercancel', cancel)
      window.removeEventListener('blur', stop)
      window.removeEventListener('keydown', key, true)
      if (dragging.current) {
        // Bırakmanın ardından gelen click, altındaki kareyi seçmesin.
        justDragged.current = true
        setTimeout(() => (justDragged.current = false))
        // Sürüklerken yalnızca gizlenir: dokunulan tutamaç silinirse dokunma olayları kesilir.
        removePeek()
      }
      dragging.current = false
      stopDrag.current = null
      setDrag(null)
    }
    const up = (e: PointerEvent) => {
      if (e.pointerId !== pointerId) return
      const result = dragging.current ? current : null
      stop()
      if (kind === 'create') {
        if (result) props.onCreate(result.start, result.end - result.start)
      } else if (result?.over && (result.start !== origin.start || result.end !== origin.end)) {
        props.onDrop(entry, result.start, result.end - result.start)
      }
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
    if (event.held) start()
    else if (longPress) timer = window.setTimeout(start, LONG_PRESS_MS)
  }

  /** Boş yerde fareyle aralık çizer. Dokunmatikte aynı hareket sayfayı kaydırır. */
  function draw(event: ReactPointerEvent) {
    if (event.pointerType === 'touch' || (event.target as Element).closest('.item, .deadline-line')) return
    begin(event, props.blank(slotAt(event)), 'create')
  }

  function slotAt(event: ReactMouseEvent) {
    const rect = columns.current!.getBoundingClientRect()
    const column = clamp(Math.floor(((event.clientX - rect.left) / rect.width) * dayCount), 0, dayCount - 1)
    const minute = Math.floor((event.clientY - rect.top) / PX_PER_MINUTE / SLOT) * SLOT
    return (firstDay + column) * DAY + clamp(minute, 0, DAY - SLOT)
  }

  const days = Array.from({ length: dayCount }, (_, i) => firstDay + i)
  const today = Math.floor(now / DAY)
  const color = (e: Entry) => categories.find((c) => c.id === e.categoryId)?.color ?? 'gray'
  const timed = entries.filter((e) => e.start && !e.allDay)
  const allDay = entries.filter((e) => e.start && e.allDay)
  const guide = drag?.over ? minuteOfDay(drag.kind === 'end' || (drag.kind === 'create' && drag.end - drag.start > SLOT && drag.start === toMinutes(drag.entry.start)) ? drag.end : drag.start) : null
  const draggedKey = drag && drag.kind !== 'schedule' && drag.kind !== 'create' ? entryKey(drag.entry) : null

  function segments(day: number): Segment[] {
    const from = day * DAY
    return timed.flatMap((entry) => {
      const { start, end } = span(entry)
      if (start >= from + DAY || end <= from) return []
      return [
        {
          entry,
          start: Math.max(start - from, 0),
          end: Math.min(end - from, DAY),
          first: start >= from,
          last: end <= from + DAY,
        },
      ]
    })
  }

  function box(start: number, end: number, column = 0, count = 1) {
    return {
      top: top(start),
      height: top(end - start) - 1,
      left: `${(column / count) * 100}%`,
      width: `calc(${100 / count}% - 3px)`,
    }
  }

  /** Kutucuğun ve öne çıkan kopyasının ortak davranışı. */
  const actions = (entry: Entry) => ({
    onPointerDown: (e: ReactPointerEvent) => begin(e, entry, 'move'),
    onContextMenu: (e: ReactMouseEvent) => e.preventDefault(),
    onClick: (e: ReactMouseEvent) => {
      e.stopPropagation()
      if (justDragged.current) return
      onSelect({ type: 'entry', key: entryKey(entry) })
      if (!isSecondClick(entryKey(entry))) return
      removePeek()
      props.onOpen(entry)
    },
    onDoubleClick: (e: ReactMouseEvent) => e.stopPropagation(),
  })

  /** short: kutucuk tek satırlıktır, bitiş saati yazılmaz. */
  const content = ({ entry, first, last }: Segment, short: boolean) => {
    const { start, end } = span(entry)
    return (
      <>
        <div className="text">
          <strong>
            {short && <Urgent entry={entry} />}
            {entry.title}
          </strong>
          <time className={isUrgent(entry) && !short ? 'urgent' : ''}>{short ? clock(start) : `${clock(start)}–${clock(end)}`}</time>
        </div>
        {entry.kind === 'task' && <Check entry={entry} onToggle={props.onToggle} />}
        {first && <span className="handle start" title={tr.resizeStart} onPointerDown={(e) => begin(e, entry, 'start')} />}
        {last && <span className="handle end" title={tr.resizeEnd} onPointerDown={(e) => begin(e, entry, 'end')} />}
      </>
    )
  }

  const look = (entry: Entry) => [
    'item',
    color(entry),
    selection?.type === 'entry' && selection.key === entryKey(entry) && 'selected',
    entry.done && 'done',
    entry.overdue && 'overdue',
  ]

  function renderSegment({ item, column, columns: count }: Placed<Segment>, day: number) {
    const { entry, start, end } = item
    const key = entryKey(entry)
    const { start: from, end: to } = span(entry)
    const short = top(end - start) < 38
    const target = (node: HTMLElement) => ({ id: key, day, node })
    const className = [...look(entry), short && 'short', key === draggedKey && 'origin', peek?.id === key && peek.day === day && !peek.closing && 'peeked']
    return (
      <div
        key={key}
        data-id={entry.id}
        data-occurrence={entry.occurrence}
        role="button"
        tabIndex={0}
        aria-label={`${entry.title}, ${clock(from)}–${clock(to)}${entry.priority === 3 ? `, ${tr.highPriority}` : ''}`}
        className={className.filter(Boolean).join(' ')}
        style={box(start, end, column, count)}
        {...actions(entry)}
        onClick={(e) => {
          const opening = noHover && !justDragged.current
          actions(entry).onClick(e)
          if (opening && textClipped(e.currentTarget)) peeking.tap(target(e.currentTarget))
        }}
        onPointerEnter={(e) => e.pointerType !== 'touch' && peeking.hover(target(e.currentTarget), textClipped)}
        onPointerLeave={peeking.leave}
        onFocus={(e) => {
          onSelect({ type: 'entry', key })
          if (e.currentTarget.matches(':focus-visible')) peeking.hover(target(e.currentTarget), textClipped)
        }}
        onBlur={peeking.blur}
        onKeyDown={(e) => e.key === 'Enter' && e.target === e.currentTarget && props.onOpen(entry)}
      >
        {content(item, short)}
      </div>
    )
  }

  const peeked = peek && segments(peek.day).find((s) => entryKey(s.entry) === peek.id)
  const peekSelected = peeked && selection?.type === 'entry' && selection.key === peek.id
  useEffect(() => {
    if (noHover && peeked && !peekSelected) closePeek()
  }, [peeked, peekSelected, closePeek])

  const chip = (entry: Entry, deadline: boolean) => (
    <div
      key={`${entryKey(entry)}${deadline ? '!' : ''}`}
      // Tüm gün öğesi ızgaraya sürüklenince saat kazanır.
      onPointerDown={(e) => !deadline && e.pointerType === 'mouse' && begin(e, entry, 'schedule')}
      className={`chip ${color(entry)} ${entry.done ? 'done' : ''} ${deadline ? 'deadline' : ''} ${entry.overdue ? 'overdue' : ''}`}
    >
      {entry.kind === 'task' && <Check entry={entry} onToggle={props.onToggle} />}
      <Urgent entry={entry} />
      <button type="button" title={`${deadline ? `${tr.deadline}: ` : ''}${entry.title}`} onClick={() => props.onOpen(entry)}>
        {entry.title}
      </button>
    </div>
  )

  return (
    <section className={`calendar ${drag ? `is-dragging ${drag.kind}` : ''}`} aria-label={tr.calendar} style={{ ['--days' as string]: dayCount }}>
      <div className="scroller" ref={scroller}>
        <header ref={header}>
          <div className="day-names">
            <span />
            {days.map((day) => (
              <div key={day} className={day === today ? 'today' : ''}>
                {tr.days[weekday(day)]} <b>{formatDay(day, tr.locale, { day: 'numeric' })}</b>
              </div>
            ))}
          </div>
          <div className="all-day">
            <span>{tr.allDay}</span>
            <div className="all-day-cells">
              {days.map((day) => (
                <div key={day}>
                  {allDay
                    .filter((e) => toDay(e.start) <= day && day < toDay(e.start) + e.duration / DAY)
                    .map((e) => chip(e, false))}
                  {entries.filter((e) => e.deadline.length === 10 && toDay(e.deadline) === day).map((e) => chip(e, true))}
                </div>
              ))}
            </div>
          </div>
        </header>
        <div className="body" style={{ height: 24 * HOUR_HEIGHT, ['--hour' as string]: `${HOUR_HEIGHT}px` }}>
          <div className="hours" ref={hours}>
            {Array.from({ length: 23 }, (_, i) => (
              <span key={i} style={{ top: top((i + 1) * 60) }}>
                {clock((i + 1) * 60)}
              </span>
            ))}
            {guide !== null && (
              <span className={`guide-label ${guide % SLOT ? 'weak' : ''}`} style={{ top: top(guide) }}>
                {clock(guide)}
              </span>
            )}
          </div>
          <div
            className="columns"
            ref={columns}
            onPointerDown={draw}
            onClick={(e) => !justDragged.current && onSelect({ type: 'slot', at: slotAt(e) })}
            onDoubleClick={(e) => props.onCreate(slotAt(e))}
          >
            {days.map((day) => {
              const from = day * DAY
              const showDrag = drag?.over && drag.start < from + DAY && drag.end > from
              return (
                <div key={day} className="day" data-day={day}>
                  {selection?.type === 'slot' && Math.floor(selection.at / DAY) === day && (
                    <div className="slot" style={box(selection.at - from, selection.at - from + SLOT)} />
                  )}
                  {layoutDay(segments(day)).map((placed) => renderSegment(placed, day))}
                  {showDrag && (
                    <div
                      className={`item preview ${color(drag.entry)} ${top(drag.end - drag.start) < 34 ? 'short' : ''}`}
                      style={box(Math.max(drag.start - from, 0), Math.min(drag.end - from, DAY))}
                    >
                      <div className="text">
                        <strong>{drag.entry.title || tr.newItem}</strong>
                        <time>
                          {clock(drag.start)}–{clock(drag.end)}
                        </time>
                      </div>
                    </div>
                  )}
                  {entries
                    .filter((e) => e.deadline.length > 10 && toDay(e.deadline) === day)
                    .map((e) => (
                      <div
                        key={entryKey(e)}
                        className={`deadline-line ${e.done ? 'done' : ''} ${e.overdue ? 'overdue' : ''}`}
                        style={{ top: top(toMinutes(e.deadline) - from) }}
                        onClick={(event) => event.stopPropagation()}
                        onDoubleClick={(event) => event.stopPropagation()}
                      >
                        <span>
                          <Check entry={e} onToggle={props.onToggle} />
                          <button type="button" title={`${tr.deadline}: ${e.title}`} onClick={() => props.onOpen(e)}>
                            {clock(toMinutes(e.deadline))} {e.title}
                          </button>
                        </span>
                      </div>
                    ))}
                  {day === today && <i className="now" style={{ top: top(now - from) }} />}
                </div>
              )
            })}
            {guide !== null && <i className={`guide ${guide % SLOT ? 'weak' : ''}`} style={{ top: top(guide) }} />}
          </div>
        </div>
      </div>
      {peek && peeked && (
        <Peek key={`${peek.id} ${peek.day}`} node={peek.node} className={`${look(peeked.entry).filter(Boolean).join(' ')} ${drag ? 'held' : ''}`}
          closing={peek.closing} onClose={dismissPeek} onClosed={peekClosed} actions={{ ...actions(peeked.entry), onPointerLeave: peeking.leave }}
        >
          {content(peeked, false)}
        </Peek>
      )}
      {drag && !drag.over && <Ghost x={drag.x} y={drag.y} title={drag.entry.title} />}
    </section>
  )
}
