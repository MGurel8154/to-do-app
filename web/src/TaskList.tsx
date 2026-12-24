import { useState, type PointerEvent, type ReactNode } from 'react'
import { entryKey, type Category, type Entry } from './api.ts'
import { Check } from './Check.tsx'
import { clock, formatDay, toDay, toMinutes } from './time.ts'
import { tr } from './tr.ts'

type Props = {
  entries: Entry[]
  categories: Category[]
  onAdd: (title: string) => Promise<boolean>
  onOpen: (entry: Entry) => void
  onToggle: (entry: Entry) => void
  onToggleSubtask: (entry: Entry, id: string, done: boolean) => void
  onDrag: (event: PointerEvent, entry: Entry) => void
}

const dateLabel = (value: string) => {
  const day = formatDay(toDay(value), tr.locale, { day: 'numeric', month: 'short', weekday: 'short' })
  return value.length > 10 ? `${day} ${clock(toMinutes(value))}` : day
}

const byUrgency = (a: Entry, b: Entry) =>
  b.priority - a.priority || (a.deadline || '9999').localeCompare(b.deadline || '9999')

export function TaskList(props: Props) {
  const [title, setTitle] = useState('')
  const tasks = props.entries.filter((e) => e.kind === 'task')
  const overdue = tasks.filter((e) => e.overdue).sort(byUrgency)
  const open = tasks.filter((e) => !e.start && !e.done && !e.overdue).sort(byUrgency)
  const done = tasks.filter((e) => !e.start && e.done)

  const row = (entry: Entry): ReactNode => {
    const category = props.categories.find((c) => c.id === entry.categoryId)
    const finished = entry.subtasks.filter((s) => s.done).length
    return (
      <li key={entryKey(entry)} className={`task ${entry.done ? 'done' : ''}`} data-task={entry.id}>
        <Check entry={entry} onToggle={props.onToggle} />
        <div>
          <button
            type="button"
            className="task-title"
            onClick={() => props.onOpen(entry)}
            // Telefonda liste ve takvim ayrı sekmelerde; sürükleme yalnızca fareyle anlamlı.
            onPointerDown={(e) => e.pointerType === 'mouse' && !entry.done && props.onDrag(e, entry)}
          >
            {entry.title}
          </button>
          <p>
            {entry.priority > 0 && <span className={`priority p${entry.priority}`}>{tr.priorities[entry.priority]}</span>}
            {category && <span className={`tag ${category.color}`}>{category.name}</span>}
            {entry.start && <span className="late">{dateLabel(entry.allDay ? entry.start.slice(0, 10) : entry.start)}</span>}
            {entry.deadline && (
              <span className={entry.overdue ? 'late' : ''}>
                {tr.deadline} {dateLabel(entry.deadline)}
              </span>
            )}
          </p>
          {entry.subtasks.length > 0 && (
            <details>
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
      </li>
    )
  }

  return (
    <aside className="tasks" aria-label={tr.tasks}>
      <form
        onSubmit={async (e) => {
          e.preventDefault()
          const text = title.trim()
          if (!text) return
          setTitle('')
          if (!(await props.onAdd(text))) setTitle(text)
        }}
      >
        <input value={title} maxLength={500} placeholder={tr.quickAdd} aria-label={tr.quickAdd} onChange={(e) => setTitle(e.target.value)} />
      </form>
      {overdue.length > 0 && (
        <section>
          <h2 className="late">
            {tr.overdue} <span>{overdue.length}</span>
          </h2>
          <ul>{overdue.map(row)}</ul>
        </section>
      )}
      <section>
        <h2>
          {tr.unscheduled} <span>{open.length}</span>
        </h2>
        {open.length > 0 ? <ul>{open.map(row)}</ul> : <p className="empty">{tr.noTasks}</p>}
      </section>
      {done.length > 0 && (
        <details className="completed">
          <summary>
            {tr.completed} ({done.length})
          </summary>
          <ul>{done.map(row)}</ul>
        </details>
      )}
    </aside>
  )
}
