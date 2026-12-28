import { useEffect, useId, useRef, useState, type PointerEvent as ReactPointerEvent, type ReactNode } from 'react'
import { entryKey, type Category, type Entry } from './api.ts'
import { Check, ripple } from './Check.tsx'
import { Glide } from './Glide.tsx'
import { Icon } from './Icon.tsx'
import { useStored } from './stored.ts'
import { clock, DAY, formatDay, toDay, toMinutes } from './time.ts'
import { tr } from './tr.ts'

type Props = {
  entries: Entry[]
  /** Bugüne ve yarına düşen öğeler (etkinlikler gösterilmez); takvimde açık olan dönemden bağımsızdır. */
  today: Entry[]
  tomorrow: Entry[]
  /** Açık görevlerin tamamı. Liste kapalıyken istenmez, null olur. */
  all: Entry[] | null
  allOpen: boolean
  onAllOpen: (open: boolean) => void
  now: number
  categories: Category[]
  onOpen: (entry: Entry) => void
  onToggle: (entry: Entry) => void
  onToggleSubtask: (entry: Entry, id: string, done: boolean) => void
  onDrag: (event: ReactPointerEvent, entry: Entry) => void
  /** Dokunmatikte basılı tutup takvime taşıma. */
  onCarry: (event: ReactPointerEvent, entry: Entry) => void
  /** Saatsiz görev after ile before arasına bırakıldı; uçlarda biri null olur. */
  onSort: (entry: Entry, after: Entry | null, before: Entry | null) => void
}

const dateLabel = (value: string) => {
  const day = formatDay(toDay(value), tr.locale, { day: 'numeric', month: 'short', weekday: 'short' })
  return value.length > 10 ? `${day} ${clock(toMinutes(value))}` : day
}

type Target = { dragged: string; id: string; edge: 'drop-before' | 'drop-after' | '' }

const EDGE_PX = 40

/**
 * Saatsiz listede sürükleyerek sıralama; dokunmatikte satırın tutamağından. Fareyle takvime sürükleme
 * aynı anda çalışır: nereye bırakıldığı belirler.
 */
function useSorting(open: Entry[], onSort: Props['onSort']) {
  const [target, setTarget] = useState<Target | null>(null)
  const justDragged = useRef(false)
  const stopDrag = useRef<(() => void) | null>(null)
  // Sürüklerken liste yenilenebilir; bırakınca güncel hali kullanılır.
  const latest = useRef({ open, onSort })
  latest.current = { open, onSort }
  useEffect(() => () => stopDrag.current?.(), [])

  function begin(event: ReactPointerEvent<HTMLElement>, entry: Entry) {
    if (event.button !== 0 || stopDrag.current) return
    const { pointerId } = event
    const list = event.currentTarget.closest('ul')!
    const scroller = list.closest<HTMLElement>('.sections')!
    const down = { x: event.clientX, y: event.clientY }
    let pointer = down
    let current: Target | null = null
    let frame = 0

    const update = () => {
      const box = list.getBoundingClientRect()
      const inside = pointer.x >= box.left && pointer.x <= box.right && pointer.y >= box.top - 12 && pointer.y <= box.bottom + 12
      current = { dragged: entry.id, id: '', edge: '' }
      if (inside) {
        const rows = [...list.querySelectorAll<HTMLElement>('[data-task]')].filter((r) => r.dataset.task !== entry.id)
        const below = rows.find((r) => {
          const rect = r.getBoundingClientRect()
          return pointer.y < rect.top + rect.height / 2
        })
        const last = rows.at(-1)
        if (below) current = { ...current, id: below.dataset.task!, edge: 'drop-before' }
        else if (last) current = { ...current, id: last.dataset.task!, edge: 'drop-after' }
      }
      setTarget(current)
    }
    const scroll = () => {
      const box = scroller.getBoundingClientRect()
      const inside = pointer.x >= box.left && pointer.x <= box.right
      const step = !inside ? 0 : pointer.y < box.top + EDGE_PX ? -7 : pointer.y > box.bottom - EDGE_PX ? 7 : 0
      const before = scroller.scrollTop
      scroller.scrollTop += step
      if (scroller.scrollTop !== before) update()
      frame = requestAnimationFrame(scroll)
    }
    const start = () => {
      frame = requestAnimationFrame(scroll)
      update()
    }
    const move = (e: PointerEvent) => {
      if (e.pointerId !== pointerId) return
      pointer = { x: e.clientX, y: e.clientY }
      if (current) return update()
      if (Math.hypot(pointer.x - down.x, pointer.y - down.y) >= 4) start()
    }
    const stop = () => {
      cancelAnimationFrame(frame)
      window.removeEventListener('pointermove', move)
      window.removeEventListener('pointerup', up)
      window.removeEventListener('pointercancel', cancel)
      window.removeEventListener('blur', stop)
      window.removeEventListener('keydown', key, true)
      if (current) {
        // Bırakmanın ardından gelen click düzenlemeyi açmasın.
        justDragged.current = true
        setTimeout(() => (justDragged.current = false))
      }
      stopDrag.current = null
      setTarget(null)
    }
    const up = (e: PointerEvent) => {
      if (e.pointerId !== pointerId) return
      const drop = current
      stop()
      if (!drop?.id) return
      const { open, onSort } = latest.current
      const rest = open.filter((o) => o.id !== entry.id)
      const at = rest.findIndex((o) => o.id === drop.id) + (drop.edge === 'drop-after' ? 1 : 0)
      if (at !== open.findIndex((o) => o.id === entry.id)) onSort(entry, rest[at - 1] ?? null, rest[at] ?? null)
    }
    const cancel = (e: PointerEvent) => {
      if (e.pointerId === pointerId) stop()
    }
    const key = (e: KeyboardEvent) => {
      if (e.key === 'Escape') stop()
    }
    window.addEventListener('pointermove', move)
    window.addEventListener('pointerup', up)
    window.addEventListener('pointercancel', cancel)
    window.addEventListener('blur', stop)
    window.addEventListener('keydown', key, true)
    stopDrag.current = stop
  }

  return { target, begin, justDragged }
}

const byUrgency = (a: Entry, b: Entry) =>
  b.priority - a.priority || (a.deadline || a.start || '9999').localeCompare(b.deadline || b.start || '9999')

type SectionProps = { name: string; title: string; count?: number; late?: boolean; children: ReactNode }

function Section({ closed, ...props }: SectionProps & { closed?: boolean }) {
  const [open, setOpen] = useStored(`section.${props.name}`, !closed)
  return <Fold {...props} open={open} setOpen={setOpen} />
}

function Fold({ open, setOpen, ...props }: SectionProps & { open: boolean; setOpen: (open: boolean) => void }) {
  const id = useId()
  // Yalnızca açılıp kapanırken kırpılır; yoksa kayan görevlerin kenarı kesilir.
  const [folding, setFolding] = useState(false)
  return (
    <section className={`section ${props.name} ${open ? 'open' : ''} ${folding ? 'folding' : ''}`}>
      <h2 data-glide={`section ${props.name}`}>
        <button type="button" className={props.late ? 'late' : ''} aria-expanded={open} aria-controls={id} onClick={() => {
            setOpen(!open)
            setFolding(true)
            setTimeout(() => setFolding(false), 400)
          }}
        >
          <Icon name="down" size={16} />
          {props.title}
          {props.count !== undefined && <span className="count">{props.count}</span>}
        </button>
      </h2>
      <div id={id} className="fold">
        <div>{props.children}</div>
      </div>
    </section>
  )
}

export function TaskList(props: Props) {
  const tasks = props.entries.filter((e) => e.kind === 'task')
  const overdue = tasks.filter((e) => e.overdue).sort(byUrgency)
  // Gecikenler kendi listesinde durur; aynı görev iki kez görünmez.
  // Saatsiz görev tamamlanınca Tamamlananlar'a geçer; teslim gününde ise tüm gün işi gibi en üsttedir.
  const planned = (list: Entry[]) =>
    list
      .filter((e) => e.kind === 'task' && !e.overdue && (e.start || !e.done))
      .sort((a, b) => a.start.localeCompare(b.start) || (a.start ? 0 : a.deadline.localeCompare(b.deadline) || a.position - b.position))
  const today = planned(props.today)
  const tomorrow = planned(props.tomorrow)
  const due = new Set([...today, ...tomorrow].map((e) => e.id))
  const open = tasks.filter((e) => !e.start && !e.done && !e.overdue && !due.has(e.id)).sort((a, b) => a.position - b.position)
  // Tarihsizler sonda, listedeki sıralarıyla.
  const when = (e: Entry) => e.start || e.deadline || '9999'
  const all = props.all?.toSorted((a, b) => when(a).localeCompare(when(b)) || a.position - b.position)
  const ends = (e: Entry) => toMinutes(e.start) + e.duration
  const next = today.find((e) => e.start && !e.done && !e.allDay && ends(e) > props.now)
  const { target, begin, justDragged } = useSorting(open, props.onSort)
  const done = tasks.filter((e) => !e.start && e.done)

  const row = (entry: Entry, list?: 'today' | 'tomorrow' | 'open' | 'all'): ReactNode => {
    const own = props.categories.find((c) => c.id === entry.categoryId)
    const finished = entry.subtasks.filter((s) => s.done).length
    return (
      <li
        key={entryKey(entry)}
        className={[
          'task',
          own?.color ?? 'gray',
          entry.done && 'done',
          entry === next && 'next',
          list === 'open' && target?.dragged === entry.id && 'dragged',
          list === 'open' && target?.id === entry.id && target.edge,
        ]
          .filter(Boolean)
          .join(' ')}
        data-task={entry.id}
        // Aynı öğe Tümü'nde de görünür; iki satır birbirine karışmasın.
        data-glide={list === 'all' ? `all ${entryKey(entry)}` : entryKey(entry)}
        title={list === 'open' ? tr.clickEditsDragSorts : tr.clickEdits}
        onClick={() => !justDragged.current && props.onOpen(entry)}
        onKeyDown={(e) => {
          // Alt+ok, sıralamanın klavyeyle karşılığıdır.
          const step = !e.altKey || list !== 'open' ? 0 : e.key === 'ArrowUp' ? -1 : e.key === 'ArrowDown' ? 1 : 0
          const at = open.indexOf(entry) + step
          if (!step || at < 0 || at >= open.length) return
          e.preventDefault()
          const rest = open.filter((o) => o !== entry)
          props.onSort(entry, rest[at - 1] ?? null, rest[at] ?? null)
        }}
        onPointerDown={(e) => {
          if (e.pointerType === 'touch') return void (!entry.done && props.onCarry(e, entry))
          if (list === 'open') begin(e, entry)
          if (e.pointerType === 'mouse' && !entry.done) props.onDrag(e, entry)
        }}
      >
        <Check entry={entry} onToggle={props.onToggle} />
        <div>
          <strong className="task-title">
            <span>{entry.title}</span>
          </strong>
          <p>
            {entry.priority > 0 && (
              <span className={`priority p${entry.priority}`}>
                {entry.priority === 3 && <Icon name="urgent" size={12} />}
                {tr.priorities[entry.priority]}
              </span>
            )}
            {own && <span className="tag">{own.name}</span>}
            {entry === next && <span className="badge">{toMinutes(entry.start) <= props.now ? tr.current : tr.upNext}</span>}
            {entry.start && (list === 'today' || list === 'tomorrow')
              ? toDay(entry.start) === Math.floor(props.now / DAY) + (list === 'today' ? 0 : 1) || entry.duration >= DAY
                ? <span>{entry.allDay ? tr.allDay : `${clock(toMinutes(entry.start))}–${clock(ends(entry))}`}</span>
                : <span>{dateLabel(entry.start)}</span>
              : entry.start && <span className={entry.overdue ? 'late' : ''}>{dateLabel(entry.allDay ? entry.start.slice(0, 10) : entry.start)}</span>}
            {entry.deadline && (
              <span className={entry.overdue ? 'late' : ''}>
                {tr.deadline} {dateLabel(entry.deadline)}
              </span>
            )}
          </p>
          {entry.subtasks.length > 0 && (
            <details onClick={(e) => e.stopPropagation()} onPointerDown={(e) => e.stopPropagation()}>
              <summary>{tr.subtaskCount(finished, entry.subtasks.length)}</summary>
              {entry.subtasks.map((s) => (
                <label key={s.id}>
                  <input type="checkbox" checked={s.done} onChange={(e) => props.onToggleSubtask(entry, s.id, e.target.checked)} />
                  <span>{s.title}</span>
                </label>
              ))}
            </details>
          )}
        </div>
        <button
          type="button"
          className="icon-button edit"
          aria-label={tr.editNamed(entry.title)}
          title={tr.edit}
          onClick={(e) => {
            e.stopPropagation()
            props.onOpen(entry)
          }}
        >
          <Icon name="pencil" size={15} />
        </button>
        {list === 'open' && (
          <span
            className="grip"
            aria-hidden="true"
            onClick={(e) => e.stopPropagation()}
            onPointerDown={(e) => {
              e.stopPropagation()
              begin(e, entry)
            }}
          >
            <Icon name="grip" />
          </span>
        )}
      </li>
    )
  }

  return (
    <aside className="tasks" aria-label={tr.tasks}>
      <div className="sections">
        <Glide
          select=".task, .section > h2"
          watch={props.entries}
          scope={props.all === null}
          onLeave={(key, clone) => {
            // Tamamlanan görev, üstü çizilmiş olarak ayrılır.
            if (![...props.entries, ...props.today, ...props.tomorrow].some((e) => entryKey(e) === key && e.done)) return 0
            const check = clone.querySelector<HTMLElement>('.check')!
            check.getBoundingClientRect() // tarayıcı önce eski hali görsün ki çizgi ve tik geçişle gelsin
            clone.classList.add('done')
            check.ariaChecked = 'true'
            ripple(check)
            return 650
          }}
        >
        {overdue.length > 0 && (
          <Section name="overdue" title={tr.overdue} count={overdue.length} late>
            <ul>{overdue.map((e) => row(e))}</ul>
          </Section>
        )}
        <Section name="today" title={tr.todayList} count={today.filter((e) => !e.done && (!e.start || ends(e) > props.now)).length}>
          {today.length > 0 ? <ul>{today.map((e) => row(e, 'today'))}</ul> : <p className="empty">{tr.nothingToday}</p>}
        </Section>
        <Section name="tomorrow" title={tr.tomorrowList} count={tomorrow.filter((e) => !e.done).length}>
          {tomorrow.length > 0 ? <ul>{tomorrow.map((e) => row(e, 'tomorrow'))}</ul> : <p className="empty">{tr.nothingTomorrow}</p>}
        </Section>
        <Section name="unscheduled" title={tr.unscheduled} count={open.length}>
          {open.length > 0 ? <ul className="sortable">{open.map((e) => row(e, 'open'))}</ul> : <p className="empty">{tr.noTasks}</p>}
        </Section>
        <Fold name="all" title={tr.allList} count={all?.length} open={props.allOpen} setOpen={props.onAllOpen}>
          {all && (all.length > 0 ? <ul>{all.map((e) => row(e, 'all'))}</ul> : <p className="empty">{tr.nothingAtAll}</p>)}
        </Fold>
        {done.length > 0 && (
          <Section name="completed" title={tr.completed} count={done.length} closed>
            <ul>{done.map((e) => row(e))}</ul>
          </Section>
        )}
        </Glide>
      </div>
    </aside>
  )
}
