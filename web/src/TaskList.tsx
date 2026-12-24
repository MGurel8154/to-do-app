import { useEffect, useId, useRef, useState, type PointerEvent as ReactPointerEvent, type ReactNode } from 'react'
import { entryKey, type Category, type Entry, type Kind, type Patch } from './api.ts'
import { Check, ripple } from './Check.tsx'
import { Glide } from './Glide.tsx'
import { Icon } from './Icon.tsx'
import { useStored } from './stored.ts'
import { clock, DAY, formatDay, nowLocal, toDay, toMinutes } from './time.ts'
import { tr } from './tr.ts'
import { addTime, durationUntil } from './when.ts'
import { DateInput, TimeInput } from './WhenInput.tsx'

type Props = {
  entries: Entry[]
  /** Bugüne düşen öğeler; takvimde açık olan dönemden bağımsızdır. */
  today: Entry[]
  now: number
  categories: Category[]
  lastCategoryId: string
  onAdd: (fields: Patch) => Promise<boolean>
  onOpen: (entry: Entry) => void
  onToggle: (entry: Entry) => void
  onToggleSubtask: (entry: Entry, id: string, done: boolean) => void
  onDrag: (event: ReactPointerEvent, entry: Entry) => void
  /** Saatsiz görev after ile before arasına bırakıldı; uçlarda biri null olur. */
  onSort: (entry: Entry, after: Entry | null, before: Entry | null) => void
}

const dateLabel = (value: string) => {
  const day = formatDay(toDay(value), tr.locale, { day: 'numeric', month: 'short', weekday: 'short' })
  return value.length > 10 ? `${day} ${clock(toMinutes(value))}` : day
}

type Target = { dragged: string; id: string; edge: 'drop-before' | 'drop-after' | '' }

const LONG_PRESS_MS = 350
const EDGE_PX = 40

/** Saatsiz listede sürükleyerek sıralama. Fareyle takvime sürükleme aynı anda çalışır: nereye bırakıldığı belirler. */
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
    const touch = event.pointerType === 'touch'
    const list = event.currentTarget.parentElement!
    const scroller = list.closest<HTMLElement>('.sections')!
    const down = { x: event.clientX, y: event.clientY }
    let pointer = down
    let current: Target | null = null
    let frame = 0
    let timer = 0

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
      const distance = Math.hypot(pointer.x - down.x, pointer.y - down.y)
      if (touch) {
        if (distance > 8) stop() // basılı tutmadan kaydırma
      } else if (distance >= 4) start()
    }
    const stop = () => {
      clearTimeout(timer)
      cancelAnimationFrame(frame)
      window.removeEventListener('pointermove', move)
      window.removeEventListener('pointerup', up)
      window.removeEventListener('pointercancel', cancel)
      window.removeEventListener('blur', stop)
      window.removeEventListener('keydown', key, true)
      list.removeEventListener('touchmove', block)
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
    // Tarayıcı kaydırmaya başlamasın diye dinleyici en baştan ve pasif olmadan eklenir.
    const block = (e: TouchEvent) => {
      if (current) e.preventDefault()
    }

    window.addEventListener('pointermove', move)
    window.addEventListener('pointerup', up)
    window.addEventListener('pointercancel', cancel)
    window.addEventListener('blur', stop)
    window.addEventListener('keydown', key, true)
    list.addEventListener('touchmove', block, { passive: false })
    stopDrag.current = stop
    if (touch) timer = window.setTimeout(start, LONG_PRESS_MS)
  }

  return { target, begin, justDragged }
}

const byUrgency = (a: Entry, b: Entry) =>
  b.priority - a.priority || (a.deadline || a.start || '9999').localeCompare(b.deadline || b.start || '9999')

function Section(props: { name: string; title: string; count: number; late?: boolean; closed?: boolean; children: ReactNode }) {
  const [open, setOpen] = useStored(`section.${props.name}`, !props.closed)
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
          <span className="count">{props.count}</span>
        </button>
      </h2>
      <div id={id} className="fold">
        <div>{props.children}</div>
      </div>
    </section>
  )
}

export function TaskList(props: Props) {
  const [title, setTitle] = useState('')
  const [kind, setKind] = useState<Kind>('task')
  const [date, setDate] = useState('')
  const [time, setTime] = useState('')
  const [duration, setDuration] = useState(60)
  const [allDay, setAllDay] = useState(false)
  // Kullanıcı başka kategori seçmediyse son eklenen öğeninki geçerlidir.
  const [chosen, setChosen] = useState<string | null>(null)
  const category = props.categories.find((c) => c.id === (chosen ?? props.lastCategoryId))
  const tasks = props.entries.filter((e) => e.kind === 'task')
  const overdue = tasks.filter((e) => e.overdue).sort(byUrgency)
  const open = tasks.filter((e) => !e.start && !e.done && !e.overdue).sort((a, b) => a.position - b.position)
  // Gecikenler kendi listesinde durur; aynı görev iki kez görünmez.
  const today = props.today.filter((e) => !e.overdue).sort((a, b) => a.start.localeCompare(b.start))
  const ends = (e: Entry) => toMinutes(e.start) + e.duration
  const next = today.find((e) => !e.done && !e.allDay && ends(e) > props.now)
  const { target, begin, justDragged } = useSorting(open, props.onSort)
  const done = tasks.filter((e) => !e.start && e.done)

  /** Etkinliğin zamanı olmak zorundadır; bugün ve sıradaki tam saat önerilir. */
  function chooseKind(next: Kind) {
    setKind(next)
    if (next === 'task' || date) return
    const now = nowLocal()
    setDate(now.slice(0, 10))
    setTime(`${String(Math.min(23, Number(now.slice(11, 13)) + 1)).padStart(2, '0')}:00`)
  }
  const when: Patch = kind === 'task' ? {} : allDay ? { start: `${date}T00:00`, allDay, duration: DAY } : { start: `${date}T${time}`, duration }

  const row = (entry: Entry, list?: 'today' | 'open'): ReactNode => {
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
          list === 'today' && entry.kind === 'event' && ends(entry) <= props.now && 'past',
          target?.dragged === entry.id && 'dragged',
          target?.id === entry.id && target.edge,
        ]
          .filter(Boolean)
          .join(' ')}
        data-task={entry.id}
        data-glide={entryKey(entry)}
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
        // Telefonda liste ve takvim ayrı sekmelerde; sürükleme yalnızca fareyle anlamlı.
        onPointerDown={(e) => {
          if (list === 'open') begin(e, entry)
          if (e.pointerType === 'mouse' && !entry.done) props.onDrag(e, entry)
        }}
      >
        {entry.kind === 'task' ? <Check entry={entry} onToggle={props.onToggle} /> : <i className="dot" />}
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
            {list === 'today'
              ? toDay(entry.start) === Math.floor(props.now / DAY) || entry.duration >= DAY
                ? <span>{entry.allDay ? tr.allDay : `${clock(toMinutes(entry.start))}–${clock(ends(entry))}`}</span>
                : <span>{dateLabel(entry.start)}</span>
              : entry.start && <span className="late">{dateLabel(entry.allDay ? entry.start.slice(0, 10) : entry.start)}</span>}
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
      </li>
    )
  }

  return (
    <aside className="tasks" aria-label={tr.tasks}>
      <form
        className="quick-add"
        onSubmit={async (e) => {
          e.preventDefault()
          const text = title.trim()
          if (!text) return
          setTitle('')
          if (await props.onAdd({ title: text, kind, categoryId: category?.id ?? '', ...when })) setChosen(null)
          else setTitle(text)
        }}
      >
        <input value={title} maxLength={500} placeholder={tr.quickAdd[kind]} aria-label={tr.quickAdd[kind]} onChange={(e) => setTitle(e.target.value)} />
        <div>
          <div className="segmented" role="radiogroup" aria-label={tr.kind} style={{ ['--at' as string]: (['task', 'event'] as string[]).indexOf(kind), ['--count' as string]: 2 }}>
            {(['task', 'event'] as const).map((k) => (
              <label key={k}>
                <input type="radio" name="new-kind" checked={kind === k} onChange={() => chooseKind(k)} />
                <span>{tr[k]}</span>
              </label>
            ))}
          </div>
        </div>
        {kind === 'event' && (
          <div className="when">
            <DateInput aria-label={tr.date} value={date} required onChange={setDate} />
            <label className="inline">
              <input type="checkbox" checked={allDay} onChange={(e) => setAllDay(e.target.checked)} />
              {tr.allDay}
            </label>
            {!allDay && (
              <div className="span">
                <TimeInput aria-label={tr.startTime} value={time} required onChange={setTime} />
                <span>–</span>
                <TimeInput
                  aria-label={tr.endTime}
                  value={time && addTime(time, duration)}
                  required
                  onChange={(end) => end && time && setDuration(durationUntil(time, end, 0))}
                />
                {time && addTime(time, duration) <= time && <span className="hint">{tr.nextDay}</span>}
              </div>
            )}
          </div>
        )}
        <div>
          <label className={`category-pick ${category?.color ?? 'gray'}`}>
            <i className="dot" />
            <select aria-label={tr.newTaskCategory} value={category?.id ?? ''} onChange={(e) => setChosen(e.target.value)}>
              <option value="">{tr.noCategory}</option>
              {props.categories.map((c) => (
                <option key={c.id} value={c.id}>
                  {c.name}
                </option>
              ))}
            </select>
          </label>
          <button type="submit" className="primary" disabled={!title.trim()}>
            <Icon name="plus" size={16} />
            {tr.add}
          </button>
        </div>
      </form>
      <div className="sections">
        <Glide
          select=".task, .section > h2"
          watch={props.entries}
          onLeave={(key, clone) => {
            // Tamamlanan görev, üstü çizilmiş olarak ayrılır.
            if (![...props.entries, ...props.today].some((e) => entryKey(e) === key && e.done)) return 0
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
        <Section name="today" title={tr.todayList} count={today.filter((e) => !e.done && ends(e) > props.now).length}>
          {today.length > 0 ? <ul>{today.map((e) => row(e, 'today'))}</ul> : <p className="empty">{tr.nothingToday}</p>}
        </Section>
        <Section name="unscheduled" title={tr.unscheduled} count={open.length}>
          {open.length > 0 ? <ul className="sortable">{open.map((e) => row(e, 'open'))}</ul> : <p className="empty">{tr.noTasks}</p>}
        </Section>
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
