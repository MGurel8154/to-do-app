import { useCallback, useEffect, useRef, useState } from 'react'
import { api, ApiError, entryKey, type Entry, type Patch, type Scope, type User } from './api.ts'
import { Calendar, type CalendarHandle, type Selection } from './Calendar.tsx'
import { CategoryDialog, ImportDialog, ScopeDialog } from './dialogs.tsx'
import { changedFields, copyFields, toFields, type Draft } from './draft.ts'
import { Editor } from './Editor.tsx'
import { Login } from './Login.tsx'
import { TaskList } from './TaskList.tsx'
import { clock, DAY, formatDay, fromDay, fromMinutes, monday, nowIn, toDay, toMinutes, weekday } from './time.ts'
import { errorText, tr } from './tr.ts'
import { usePlanner } from './usePlanner.ts'

const PHONE = '(max-width: 760px)'

export function App() {
  const [user, setUser] = useState<User | null | undefined>(undefined)
  const [error, setError] = useState('')
  const signOut = useCallback(() => setUser(null), [])

  useEffect(() => {
    api.me().then(setUser, (e: unknown) => {
      const code = e instanceof ApiError ? e.code : 'internal'
      if (code === 'login_required') setUser(null)
      else setError(errorText(code))
    })
  }, [])

  if (error) return <p className="fatal">{error}</p>
  if (user === undefined) return null
  if (user === null) return <Login onSignedIn={setUser} />
  return <Main user={user} onSignedOut={signOut} />
}

type Question = { deleting: boolean; allowThis: boolean; resolve: (scope: Scope | null) => void }

function blankEntry(at: number): Entry {
  return {
    id: '',
    occurrence: '',
    kind: 'task',
    title: '',
    note: '',
    priority: 0,
    categoryId: '',
    start: fromMinutes(at),
    duration: 60,
    allDay: false,
    deadline: '',
    done: false,
    overdue: false,
    subtasks: [],
    recurrence: null,
    reminders: [
      { anchor: 'start', minutes: 60, at: '' },
      { anchor: 'deadline', minutes: 2 * DAY, at: '' },
      { anchor: 'deadline', minutes: DAY, at: '' },
    ],
    version: 0,
  }
}

function Main({ user, onSignedOut }: { user: User; onSignedOut: () => void }) {
  const [now, setNow] = useState(() => toMinutes(nowIn(user.tz)))
  const [mode, setMode] = useState<'week' | 'day'>(() => (matchMedia(PHONE).matches ? 'day' : 'week'))
  const [anchor, setAnchor] = useState(() => Math.floor(now / DAY))
  const [tab, setTab] = useState<'calendar' | 'tasks'>('calendar')
  const [selection, setSelection] = useState<Selection>(null)
  const [clipboard, setClipboard] = useState<Patch | null>(null)
  const [editing, setEditing] = useState<Entry | null>(null)
  const [question, setQuestion] = useState<Question | null>(null)
  const [dialog, setDialog] = useState<'categories' | 'import' | null>(null)
  const calendar = useRef<CalendarHandle>(null)

  const firstDay = mode === 'week' ? monday(anchor) : anchor
  const dayCount = mode === 'week' ? 7 : 1
  const planner = usePlanner(fromDay(firstDay), fromDay(firstDay + dayCount), onSignedOut)
  const { view, run, undo, preview, target, refresh, toast, setToast } = planner

  useEffect(() => {
    const timer = setInterval(() => setNow(toMinutes(nowIn(user.tz))), 30_000)
    return () => clearInterval(timer)
  }, [user.tz])

  const selected = selection?.type === 'entry' ? view.entries.find((e) => entryKey(e) === selection.key) : undefined
  const slot = selection?.type === 'slot' ? selection.at : null

  /** Tek öğede sormadan, seride kullanıcıya sorarak kapsamı belirler. */
  function askScope(entry: Entry, deleting: boolean, allowThis = true): Promise<Scope | null> {
    if (!entry.recurrence) return Promise.resolve('all')
    return new Promise((resolve) => setQuestion({ deleting, allowThis, resolve }))
  }
  function answer(scope: Scope | null) {
    question?.resolve(scope)
    setQuestion(null)
  }

  async function drop(entry: Entry, start: number, duration: number) {
    const changes = { start: fromMinutes(start), duration, allDay: false }
    preview(entry, changes)
    const scope = await askScope(entry, false)
    if (scope === null) return void refresh()
    await run(() => api.edit(entry.id, target(entry, scope), changes), tr.done.moved)
  }

  async function remove(entry: Entry): Promise<boolean> {
    const scope = await askScope(entry, true)
    if (scope === null) return false
    setSelection(null)
    return run(() => api.remove(entry.id, target(entry, scope)), tr.done.removed)
  }

  function toggle(entry: Entry) {
    const done = !entry.done
    preview(entry, { done, overdue: false })
    void run(() => api.setDone(entry, done), done ? tr.done.completed : tr.done.reopened)
  }

  function toggleSubtask(entry: Entry, id: string, done: boolean) {
    preview(entry, { subtasks: entry.subtasks.map((s) => (s.id === id ? { ...s, done } : s)) })
    void run(() => api.setSubtaskDone(entry, id, done), null)
  }

  function copy(entry: Entry) {
    setClipboard(copyFields(entry))
    setToast({ text: tr.done.copied })
  }

  function paste(at: number) {
    if (!clipboard) return
    const start = clipboard.allDay ? `${fromMinutes(at).slice(0, 10)}T00:00` : fromMinutes(at)
    void run(() => api.create({ ...clipboard, start }), tr.done.pasted)
  }

  async function save(entry: Entry, draft: Draft): Promise<boolean> {
    let ok: boolean
    if (!entry.id) {
      ok = await run(() => api.create(toFields(draft)), tr.done.created)
    } else {
      const changes = changedFields(entry, draft)
      if (Object.keys(changes).length > 0) {
        const scope = await askScope(entry, false, !('recurrence' in changes))
        if (scope === null) return false
        ok = await run(() => api.edit(entry.id, target(entry, scope), changes), tr.done.saved)
      } else ok = true
    }
    if (ok) setEditing(null)
    return ok
  }

  // Kısayollar yazı alanlarında ve açık pencerelerde tarayıcının kendi davranışını bozmaz.
  const shortcut = useRef<(e: KeyboardEvent) => void>(() => {})
  shortcut.current = (e) => {
    const focus = e.target as HTMLElement
    if (editing || question || dialog || focus.closest('input, textarea, select')) return
    const key = e.key.toLowerCase()
    if ((e.ctrlKey || e.metaKey) && !e.shiftKey && !e.altKey) {
      if (key === 'c' && selected && !getSelection()?.toString()) copy(selected)
      else if (key === 'v' && clipboard && slot !== null) paste(slot)
      else if (key === 'z') void undo()
      else return
      e.preventDefault()
    } else if ((key === 'delete' || key === 'backspace') && selected) {
      e.preventDefault()
      void remove(selected)
    } else if (key === 'escape') setSelection(null)
  }
  useEffect(() => {
    const listener = (e: KeyboardEvent) => shortcut.current(e)
    window.addEventListener('keydown', listener)
    return () => window.removeEventListener('keydown', listener)
  }, [])

  const heading =
    mode === 'week'
      ? formatDay(firstDay + 3, tr.locale, { month: 'long', year: 'numeric' })
      : formatDay(anchor, tr.locale, { day: 'numeric', month: 'long', weekday: 'long' })

  return (
    <div className={`app tab-${tab}`}>
      <nav className="toolbar">
        <h1>{heading}</h1>
        <div className="group">
          <button type="button" aria-label={tr.previous} onClick={() => setAnchor(anchor - dayCount)}>
            ‹
          </button>
          <button type="button" onClick={() => setAnchor(Math.floor(now / DAY))}>
            {tr.today}
          </button>
          <button type="button" aria-label={tr.next} onClick={() => setAnchor(anchor + dayCount)}>
            ›
          </button>
        </div>
        <div className="segmented">
          {(['week', 'day'] as const).map((m) => (
            <label key={m}>
              <input type="radio" name="mode" checked={mode === m} onChange={() => setMode(m)} />
              <span>{tr[m]}</span>
            </label>
          ))}
        </div>
        <span className="spacer" />
        <button type="button" onClick={() => void undo()}>
          {tr.undo}
        </button>
        <details className="menu">
          <summary>{tr.manageMenu}</summary>
          <div onClick={(e) => e.currentTarget.parentElement!.removeAttribute('open')}>
            <button type="button" onClick={() => setDialog('import')}>
              {tr.importFile}
            </button>
            <button type="button" onClick={() => setDialog('categories')}>
              {tr.categories}
            </button>
            <button type="button" onClick={() => void api.logout().then(onSignedOut, () => setToast({ text: tr.errors.offline, error: true }))}>
              {tr.signOut}
            </button>
          </div>
        </details>
      </nav>

      <TaskList
        entries={view.entries}
        categories={view.categories}
        onAdd={(title) => run(() => api.create({ title }), tr.done.created)}
        onOpen={setEditing}
        onToggle={toggle}
        onToggleSubtask={toggleSubtask}
        onDrag={(event, entry) => calendar.current?.schedule(event, entry)}
      />
      <div className="calendar-pane">
        <Calendar
          ref={calendar}
          entries={view.entries}
          categories={view.categories}
          firstDay={firstDay}
          dayCount={dayCount}
          now={now}
          selection={selection}
          onSelect={setSelection}
          onDrop={(entry, start, duration) => void drop(entry, start, duration)}
          onOpen={setEditing}
          onCreate={(at) => setEditing(blankEntry(at))}
          onToggle={toggle}
        />
        {selected && (
          <div className="actions" role="toolbar" aria-label={selected.title}>
            <button type="button" onClick={() => setEditing(selected)}>
              {tr.edit}
            </button>
            <button type="button" onClick={() => copy(selected)}>
              {tr.copy}
            </button>
            {selected.kind === 'task' && (
              <button type="button" onClick={() => toggle(selected)}>
                {selected.done ? tr.reopen : tr.complete}
              </button>
            )}
            <button type="button" className="danger" onClick={() => void remove(selected)}>
              {tr.remove}
            </button>
          </div>
        )}
        {slot !== null && (
          <div className="actions" role="toolbar" aria-label={clock(slot)}>
            <span>
              {tr.days[weekday(toDay(fromMinutes(slot)))]} {clock(slot)}
            </span>
            <button type="button" onClick={() => setEditing(blankEntry(slot))}>
              {tr.add}
            </button>
            {clipboard && (
              <button type="button" onClick={() => paste(slot)}>
                {tr.paste}
              </button>
            )}
          </div>
        )}
      </div>

      <div className="tabs">
        {(['calendar', 'tasks'] as const).map((t) => (
          <button key={t} type="button" aria-pressed={tab === t} onClick={() => setTab(t)}>
            {tr[t]}
          </button>
        ))}
      </div>

      {editing && (
        <Editor
          key={editing.id ? entryKey(editing) : 'new'}
          entry={editing}
          isNew={!editing.id}
          categories={view.categories}
          onSave={(draft) => save(editing, draft)}
          onDelete={() => void remove(editing).then((ok) => ok && setEditing(null))}
          onToggleSubtask={(id, done) => {
            toggleSubtask(editing, id, done)
            // Karşılaştırma tabanı da güncellenir; işaretleme formu "değişmiş" yapmaz.
            setEditing({ ...editing, subtasks: editing.subtasks.map((s) => (s.id === id ? { ...s, done } : s)) })
          }}
          onManageCategories={() => setDialog('categories')}
          onClose={() => setEditing(null)}
        />
      )}
      {dialog === 'categories' && <CategoryDialog categories={view.categories} planner={planner} onClose={() => setDialog(null)} />}
      {dialog === 'import' && <ImportDialog planner={planner} onClose={() => setDialog(null)} />}
      {question && <ScopeDialog deleting={question.deleting} allowThis={question.allowThis} onPick={answer} onClose={() => answer(null)} />}

      <div className="toast-area" role="status" popover="manual" ref={(el) => void el?.togglePopover(Boolean(toast))}>
        {toast && (
          <div className={`toast ${toast.error ? 'error' : ''}`}>
            {toast.text}
            {toast.undoable && (
              <button type="button" onClick={() => void undo()}>
                {tr.undo}
              </button>
            )}
          </div>
        )}
      </div>
    </div>
  )
}
