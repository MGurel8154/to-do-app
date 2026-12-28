import { useCallback, useEffect, useLayoutEffect, useRef, useState } from 'react'
import { AccountDialog, InviteDialog } from './account.tsx'
import { Actions } from './Actions.tsx'
import { AddForm } from './AddForm.tsx'
import { api, ApiError, entryKey, type Entry, type Patch, type Reminder, type Scope, type User } from './api.ts'
import { useCarry } from './carry.ts'
import { Calendar, type CalendarHandle, type Selection } from './Calendar.tsx'
import { CategoryDialog, ImportDialog, ScopeDialog, TrashDialog } from './dialogs.tsx'
import { Consent } from './Consent.tsx'
import { changedFields, copyFields, toFields, type Draft } from './draft.ts'
import { Editor } from './Editor.tsx'
import { Icon } from './Icon.tsx'
import { Login } from './Login.tsx'
import { addMonths, monthGrid } from './month.ts'
import { Month } from './Month.tsx'
import { NotificationDialog } from './Notifications.tsx'
import { clearSnapshot, loadSnapshot } from './offline.ts'
import { installWorker, resumePush } from './push.ts'
import { SearchDialog } from './Search.tsx'
import { FilterDialog, Sidebar } from './Sidebar.tsx'
import { useStored } from './stored.ts'
import { TaskList } from './TaskList.tsx'
import { clock, DAY, formatDay, fromDay, fromMinutes, minuteOfDay, monday, nowLocal, toDay, toMinutes, weekday } from './time.ts'
import { errorText, tr } from './tr.ts'
import { usePlanner } from './usePlanner.ts'

type Mode = 'month' | 'week' | 'day'
type Clipboard = { fields: Patch; minute: number }

export function App() {
  const [user, setUser] = useState<User | null | undefined>(undefined)
  const [error, setError] = useState('')
  const signOut = useCallback(() => {
    clearSnapshot().catch(console.error)
    setUser(null)
  }, [])

  useEffect(() => {
    void installWorker()
    api.me().then(setUser, async (e: unknown) => {
      const code = e instanceof ApiError ? e.code : 'internal'
      if (code === 'login_required') return signOut()
      const saved = code === 'offline' ? await loadSnapshot().catch(() => null) : null
      if (saved) setUser(saved.user)
      else setError(errorText(code))
    })
  }, [signOut])

  if (error) return <p className="fatal">{error}</p>
  if (user === undefined) return null
  if (user === null) return <Login onSignedIn={setUser} />
  if (location.pathname === '/oauth/authorize') return <Consent user={user} onSignedOut={signOut} />
  return <Main user={user} onSignedOut={signOut} />
}

const shortDate = (local: string) => formatDay(toDay(local), tr.locale, { day: 'numeric', month: 'short' })

type Question = { deleting: boolean; allowThis: boolean; resolve: (scope: Scope | null) => void }

function blankEntry(at: number, categoryId: string, reminders: Reminder[], duration = 60): Entry {
  return {
    id: '',
    occurrence: '',
    kind: 'task',
    title: '',
    note: '',
    priority: 0,
    categoryId,
    start: fromMinutes(at),
    duration,
    allDay: false,
    deadline: '',
    done: false,
    overdue: false,
    subtasks: [],
    recurrence: null,
    reminders,
    position: 0,
    version: 0,
  }
}

function Main({ user, onSignedOut }: { user: User; onSignedOut: () => void }) {
  const [now, setNow] = useState(() => toMinutes(nowLocal()))
  const [mode, setMode] = useState<Mode>('month')
  const [anchor, setAnchor] = useState(() => Math.floor(now / DAY))
  const [tab, setTab] = useState<'calendar' | 'add' | 'tasks'>('calendar')
  const [selection, setSelection] = useState<Selection>(null)
  const [clipboard, setClipboard] = useState<Clipboard | null>(null)
  const [editing, setEditing] = useState<Entry | null>(null)
  const [question, setQuestion] = useState<Question | null>(null)
  const [dialog, setDialog] = useState<'categories' | 'import' | 'notifications' | 'invites' | 'account' | 'search' | 'trash' | 'filter' | null>(null)
  const [hidden, setHidden] = useStored<string[]>('hidden', [])
  const [sidebar, setSidebar] = useStored('sidebar', true)
  const [allOpen, setAllOpen] = useStored('section.all', false)
  const [reveal, setReveal] = useState<Entry | null>(null)
  const calendar = useRef<CalendarHandle>(null)
  const pane = useRef<HTMLDivElement>(null)
  const hoverDay = useRef<number | null>(null)
  const menu = useRef<HTMLDetailsElement>(null)
  const side = useRef<HTMLDivElement>(null)

  const today = Math.floor(now / DAY)
  const month = monthGrid(anchor)
  const firstDay = mode === 'month' ? month.first : mode === 'week' ? monday(anchor) : anchor
  const dayCount = mode === 'month' ? month.weeks * 7 : mode === 'week' ? 7 : 1
  const cameFrom = useRef(tab)
  const carry = useCarry({
    calendar,
    source: side,
    shown: `${mode} ${firstDay}`,
    onStart: () => {
      cameFrom.current = tab
      setSelection(null)
      setTab('calendar')
    },
    onReturn: () => setTab(cameFrom.current),
  })
  const planner = usePlanner(user, fromDay(firstDay), fromDay(firstDay + dayCount), allOpen, onSignedOut)
  const { view, offline, run, undo, redo, history, preview, target, refresh, toast, setToast } = planner

  useEffect(() => {
    const timer = setInterval(() => setNow(toMinutes(nowLocal())), 30_000)
    return () => clearInterval(timer)
  }, [])

  // Yeni dönem, gidilen yönden kayarak gelir; görünüm değişince yalnızca belirir.
  const shown = useRef({ mode, firstDay })
  useLayoutEffect(() => {
    const before = shown.current
    shown.current = { mode, firstDay }
    if (before.mode === mode && before.firstDay === firstDay) return
    if (matchMedia('(prefers-reduced-motion: reduce)').matches) return
    const shift = before.mode === mode ? Math.sign(firstDay - before.firstDay) * 70 : 0
    const from = shift ? `translateX(${shift}px)` : 'scale(0.94)'
    pane.current!.animate([{ opacity: 0, transform: from }, { opacity: 1, transform: 'none' }], { duration: 340, easing: 'cubic-bezier(0.2, 0.8, 0.2, 1)' })
  }, [mode, firstDay])

  useEffect(() => {
    const close = (e: PointerEvent) => !menu.current?.contains(e.target as Node) && menu.current?.removeAttribute('open')
    window.addEventListener('pointerdown', close)
    return () => window.removeEventListener('pointerdown', close)
  }, [])

  const known = new Set(view.categories.map((c) => c.id))
  const categoryOf = (id = '') => (known.has(id) ? id : '')
  const visible = (e: Entry) => !hidden.includes(categoryOf(e.categoryId))
  const entries = view.entries.filter(visible)
  // Sunucu dönemin birer gün dışını da verir; ekranda görünmeyen etkinlik sayılmaz.
  const inPeriod = (e: Entry) => toMinutes(e.start) < (firstDay + dayCount) * DAY && toMinutes(e.start) + e.duration > firstDay * DAY
  const counted = view.entries.filter((e) => e.kind === 'task' || inPeriod(e))
  // Silinmiş kategorilerin kimlikleri `hidden` içinde kalabilir; onlar sayılmaz.
  const hiddenCount = hidden.filter((id) => id === '' || known.has(id)).length
  const hiddenNote = hiddenCount > 0 ? ` (${tr.hiddenCategories(hiddenCount)})` : ''
  const sidebarNote = sidebar ? '' : hiddenNote
  const lastCategoryId = categoryOf(view.lastCategoryId)

  const selected = selection?.type === 'entry' ? entries.find((e) => entryKey(e) === selection.key) : undefined
  const slot = selection?.type === 'slot' ? selection.at : null

  function changeMode(next: Mode) {
    if (next === mode) return
    // Aydan daha dar görünüme geçerken seçili öğenin günü, yoksa bugün, yoksa ayın ilk günü açılır.
    if (mode === 'month') {
      if (selected?.start) setAnchor(toDay(selected.start))
      else setAnchor(today >= month.from && today < month.to ? today : month.from)
    }
    if (slot !== null) setSelection(null)
    setMode(next)
  }
  const move = (direction: 1 | -1) => setAnchor(mode === 'month' ? addMonths(anchor, direction) : anchor + direction * dayCount)

  /** Yeni öğe gizli bir kategorideyse eklenince kaybolmuş gibi görünmesin. */
  async function create(fields: Patch, text: string): Promise<boolean> {
    const ok = await run(() => api.create(fields), text)
    const id = categoryOf(fields.categoryId)
    if (ok && hidden.includes(id)) setHidden(hidden.filter((h) => h !== id))
    return ok
  }

  /** Aramada seçileni takvimde gösterir; takvimde yeri yoksa düzenleme penceresini açar. */
  function show(entry: Entry) {
    setDialog(null)
    // Bildirimden açılışta kategoriler henüz gelmemiş olabilir; öğenin kendi kategorisi de gösterilir.
    const ids = [categoryOf(entry.categoryId), entry.categoryId]
    if (hidden.some((h) => ids.includes(h))) setHidden(hidden.filter((h) => !ids.includes(h)))
    const at = entry.start || entry.deadline
    if (!at) return setEditing(entry)
    setTab('calendar')
    setAnchor(toDay(at))
    setSelection({ type: 'entry', key: entryKey(entry) })
    setReveal(entry)
    setTimeout(() => setReveal(null), 5000) // gelmezse (ör. bu arada silindiyse) beklemeyi bırakır
  }
  // Öğe, gidilen dönemin verisi gelince ekrana çıkar; o zaman görünür yere kaydırılır.
  useEffect(() => {
    if (!reveal || mode === 'month') return
    const element = pane.current!.querySelector(`[data-id="${reveal.id}"][data-occurrence="${reveal.occurrence}"]`)
    if (!element) return
    element.scrollIntoView({ block: 'center', inline: 'nearest' })
    setReveal(null)
  })

  /** Bildirime dokununca: uygulama kapalıysa öğe adreste, açıksa service worker'ın mesajında gelir. */
  const openItem = useRef<(item: { id: string; occurrence: string }) => void>(() => {})
  openItem.current = ({ id, occurrence }) =>
    void api.item(id, occurrence).then(show, (e: unknown) => setToast({ text: errorText(e instanceof ApiError ? e.code : 'internal'), error: true }))
  useEffect(() => {
    const query = new URLSearchParams(location.search)
    const id = query.get('item')
    if (id) {
      window.history.replaceState(null, '', '/')
      openItem.current({ id, occurrence: query.get('occurrence') ?? '' })
    }
    resumePush().catch(console.error)
    const listener = (e: MessageEvent) => e.data?.open && openItem.current(e.data.open)
    navigator.serviceWorker?.addEventListener('message', listener)
    return () => navigator.serviceWorker?.removeEventListener('message', listener)
  }, [])

  /** Saatsiz listede öğeyi after'ın altına (null ise en üste) taşır. */
  function sort(entry: Entry, after: Entry | null, before: Entry | null) {
    const low = after?.position ?? 0
    preview(entry, { position: before ? (low + before.position) / 2 : low + 1 })
    void run(() => api.move(entry.id, after?.id ?? ''), tr.done.sorted)
  }

  function openNew(at: number, duration?: number) {
    setEditing(blankEntry(at, lastCategoryId, view.lastReminders, duration))
  }
  function openNewOn(day: number) {
    const nextHour = Math.min(23, Math.floor(minuteOfDay(now) / 60) + 1)
    openNew(day * DAY + (day === today ? nextHour : 9) * 60)
  }

  /** Tek öğede sormadan, seride kullanıcıya sorarak kapsamı belirler. */
  function askScope(entry: Entry, deleting: boolean, allowThis = true): Promise<Scope | null> {
    if (!entry.recurrence) return Promise.resolve('all')
    return new Promise((resolve) => setQuestion({ deleting, allowThis, resolve }))
  }
  function answer(scope: Scope | null) {
    question?.resolve(scope)
    setQuestion(null)
  }

  /** Ay görünümünde gün değişir, saat aynı kalır. Saatsiz görev o güne tüm gün olarak konur. */
  function dropOnDay(entry: Entry, day: number, grabbed: number | null) {
    if (!entry.start) return reschedule(entry, { start: `${fromDay(day)}T00:00`, duration: DAY, allDay: true })
    const start = toMinutes(entry.start) + (day - (grabbed ?? toDay(entry.start))) * DAY
    if (fromMinutes(start) !== entry.start) return reschedule(entry, { start: fromMinutes(start) })
  }

  async function reschedule(entry: Entry, changes: Pick<Patch, 'start' | 'duration' | 'allDay'>) {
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

  async function removeEdited(entry: Entry) {
    if (await remove(entry)) setEditing(null)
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
    setClipboard({ fields: copyFields(entry), minute: entry.start ? minuteOfDay(toMinutes(entry.start)) : 9 * 60 })
    setToast({ text: mode === 'month' && matchMedia('(hover: hover)').matches ? tr.done.copiedInMonth : tr.done.copied })
  }

  function paste(at: number) {
    if (!clipboard) return
    const start = clipboard.fields.allDay ? `${fromMinutes(at).slice(0, 10)}T00:00` : fromMinutes(at)
    void create({ ...clipboard.fields, start }, tr.done.pasted)
  }

  async function save(entry: Entry, draft: Draft): Promise<boolean> {
    let ok: boolean
    if (!entry.id) {
      ok = await create(toFields(draft), tr.done.created)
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
    if (editing?.id && !question && !dialog && e.key === 'Delete' && !e.repeat) {
      // Yazı yazılan kutuda Delete harf siler.
      if (focus.closest('textarea, select, input:not([type=checkbox], [type=radio])')) return
      e.preventDefault()
      return void removeEdited(editing)
    }
    if (editing || question || dialog) return
    if ((e.ctrlKey || e.metaKey) && !e.shiftKey && !e.altKey && e.key.toLowerCase() === 'k') {
      e.preventDefault()
      return setDialog('search')
    }
    if (focus.closest('input, textarea, select')) return
    const key = e.key.toLowerCase()
    if ((e.ctrlKey || e.metaKey) && !e.altKey) {
      if (e.shiftKey) {
        if (key !== 'z') return
        void redo()
      } else if (key === 'c' && selected && !getSelection()?.toString()) copy(selected)
      else if (key === 'v' && clipboard && slot !== null) paste(slot)
      else if (key === 'v' && clipboard && mode === 'month' && hoverDay.current !== null) paste(hoverDay.current * DAY + clipboard.minute)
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
    mode !== 'day'
      ? formatDay(mode === 'month' ? month.from : firstDay + 3, tr.locale, { month: 'long', year: 'numeric' })
      : formatDay(anchor, tr.locale, { day: 'numeric', month: 'long' })

  return (
    <div className={`app tab-${tab} ${sidebar ? '' : 'sidebar-closed'}`}>
      <nav className="toolbar">
        <button
          type="button"
          className="icon-button sidebar-toggle"
          aria-label={tr.sidebar + sidebarNote}
          aria-expanded={sidebar}
          aria-controls="sidebar"
          title={(sidebar ? tr.hideSidebar : tr.showSidebar) + sidebarNote}
          onClick={() => setSidebar(!sidebar)}
        >
          <Icon name="sidebar" />
          {sidebarNote && <i />}
        </button>
        <div className="group">
          <button type="button" className="icon-button" aria-label={tr.previous} title={tr.previous} onClick={() => move(-1)}>
            <Icon name="left" />
          </button>
          <button type="button" onClick={() => setAnchor(today)}>
            {tr.today}
          </button>
          <button type="button" className="icon-button" aria-label={tr.next} title={tr.next} onClick={() => move(1)}>
            <Icon name="right" />
          </button>
        </div>
        <h1>
          {heading}
          {mode === 'day' && <span> {formatDay(anchor, tr.locale, { weekday: 'long' })}</span>}
        </h1>
        <span className="spacer" />
        <div className="segmented" style={{ ['--at' as string]: (['month', 'week', 'day'] as string[]).indexOf(mode), ['--count' as string]: 3 }}>
          {(['month', 'week', 'day'] as const).map((m) => (
            <label key={m}>
              <input type="radio" name="mode" checked={mode === m} onChange={() => changeMode(m)} />
              <span>{tr[m]}</span>
            </label>
          ))}
        </div>
        <button type="button" className="icon-button filter-button" aria-label={tr.shownCategories + hiddenNote} title={tr.shownCategories + hiddenNote} onClick={() => setDialog('filter')}>
          <Icon name="filter" />
          {hiddenNote && <i />}
        </button>
        <button type="button" className="search-button" title={`${tr.search} (Ctrl+K)`} aria-label={tr.search} onClick={() => setDialog('search')}>
          <Icon name="search" />
          <kbd>Ctrl K</kbd>
        </button>
        <div className="history">
          <button type="button" className="icon-button" aria-label={tr.undo} title={`${tr.undo} (Ctrl+Z)`} disabled={!history.undo} onClick={() => void undo()}>
            <Icon name="undo" />
          </button>
          <button type="button" className="icon-button" aria-label={tr.redo} title={`${tr.redo} (Ctrl+Shift+Z)`} disabled={!history.redo} onClick={() => void redo()}>
            <Icon name="redo" />
          </button>
        </div>
        <details className="menu" ref={menu}>
          <summary aria-label={`${tr.account}: ${user.email}`}>
            <span className="avatar">{user.email[0].toLocaleUpperCase(tr.locale)}</span>
            <span className="email">{user.email}</span>
            <Icon name="down" size={16} />
          </summary>
          <div onClick={(e) => e.currentTarget.parentElement!.removeAttribute('open')}>
            <p>{user.email}</p>
            <button type="button" onClick={() => setDialog('categories')}>
              <Icon name="tag" size={16} />
              {tr.categories}
            </button>
            <button type="button" onClick={() => setDialog('notifications')}>
              <Icon name="bell" size={16} />
              {tr.push.title}
            </button>
            <button type="button" onClick={() => setDialog('import')}>
              <Icon name="upload" size={16} />
              {tr.importFile}
            </button>
            <button type="button" onClick={() => setDialog('trash')}>
              <Icon name="trash" size={16} />
              {tr.trash}
            </button>
            {user.owner && (
              <button type="button" onClick={() => setDialog('invites')}>
                <Icon name="invite" size={16} />
                {tr.invites.title}
              </button>
            )}
            <button type="button" onClick={() => setDialog('account')}>
              <Icon name="settings" size={16} />
              {tr.accountSettings.title}
            </button>
            <button type="button" onClick={() => void api.logout().then(onSignedOut, () => setToast({ text: tr.errors.offline, error: true }))}>
              <Icon name="exit" size={16} />
              {tr.signOut}
            </button>
          </div>
        </details>
        {offline && (
          <p className="offline" role="alert">
            <Icon name="offline" size={16} />
            {tr.offline(shortDate(offline.savedAt), clock(toMinutes(offline.savedAt)), shortDate(offline.from), shortDate(fromDay(toDay(offline.to) - 1)))}
          </p>
        )}
      </nav>

      <Sidebar categories={view.categories} entries={counted} hidden={hidden} onHide={setHidden} onManage={() => setDialog('categories')} />
      <div className="calendar-pane" ref={pane}>
        {mode === 'month' ? (
          <Month
            ref={calendar}
            entries={entries}
            categories={view.categories}
            anchor={anchor}
            now={now}
            selection={selection}
            onSelect={setSelection}
            onDrop={(entry, day, grabbed) => {
              carry.onDropped()
              void dropOnDay(entry, day, grabbed)
            }}
            onOpen={setEditing}
            onCreate={openNewOn}
            onToggle={toggle}
            onHover={(day) => (hoverDay.current = day)}
            reveal={reveal && entryKey(reveal)}
            onRevealed={() => setReveal(null)}
          />
        ) : (
          <Calendar
            ref={calendar}
            entries={entries}
            categories={view.categories}
            firstDay={firstDay}
            dayCount={dayCount}
            now={now}
            selection={selection}
            onSelect={setSelection}
            onDrop={(entry, start, duration) => {
              carry.onDropped()
              void reschedule(entry, { start: fromMinutes(start), duration, allDay: false })
            }}
            onOpen={setEditing}
            onCreate={openNew}
            blank={(at) => blankEntry(at, lastCategoryId, view.lastReminders, 15)}
            onToggle={toggle}
          />
        )}
      </div>
      {selected && (
        <Actions label={selected.title}>
          <button type="button" onClick={() => setEditing(selected)}>
            <Icon name="pencil" size={16} />
            {tr.edit}
          </button>
          <button type="button" onClick={() => copy(selected)}>
            <Icon name="copy" size={16} />
            {tr.copy}
          </button>
          {selected.kind === 'task' && (
            <button type="button" onClick={() => toggle(selected)}>
            <Icon name="check" size={16} />
              {selected.done ? tr.reopen : tr.complete}
            </button>
          )}
          <button type="button" className="danger" onClick={() => void remove(selected)}>
            <Icon name="trash" size={16} />
            {tr.remove}
          </button>
          <button type="button" className="close" onClick={() => setSelection(null)}>
            <Icon name="close" size={16} />
            {tr.close}
          </button>
        </Actions>
      )}
      {slot !== null && (
        <Actions label={clock(slot)}>
          <span>
            {tr.days[weekday(toDay(fromMinutes(slot)))]} {clock(slot)}
          </span>
          <button type="button" onClick={() => openNew(slot)}>
            <Icon name="plus" size={16} />
            {tr.add}
          </button>
          {clipboard && (
            <button type="button" onClick={() => paste(slot)}>
            <Icon name="paste" size={16} />
              {tr.paste}
            </button>
          )}
          <button type="button" className="close" onClick={() => setSelection(null)}>
            <Icon name="close" size={16} />
            {tr.close}
          </button>
        </Actions>
      )}

      <div className="side" ref={side}>
        <section className="add" aria-label={tr.add}>
          <AddForm categories={view.categories} lastCategoryId={lastCategoryId} onAdd={(fields) => create(fields, tr.done.created)} />
        </section>
        <TaskList
          entries={entries}
          today={view.today.filter(visible)}
          tomorrow={view.tomorrow.filter(visible)}
          all={view.all && view.all.filter(visible)}
          allOpen={allOpen}
          onAllOpen={setAllOpen}
          now={now}
          onSort={sort}
          categories={view.categories}
          onOpen={(entry) => !carry.active.current && setEditing(entry)}
          onToggle={toggle}
          onToggleSubtask={toggleSubtask}
          onDrag={(event, entry) => calendar.current?.schedule(event, entry)}
          onCarry={carry.begin}
        />
      </div>

      <div className="tabs">
        {(['calendar', 'add', 'tasks'] as const).map((t) => (
          <button key={t} type="button" aria-pressed={tab === t} onClick={() => setTab(t)}>
            <Icon name={({ calendar: 'calendar', add: 'plus', tasks: 'list' } as const)[t]} size={20} />
            {tr[t]}
          </button>
        ))}
      </div>

      {carry.carrying && (
        <p className="carry-cancel">
          <Icon name="close" size={16} />
          {tr.carryCancel}
        </p>
      )}

      {editing && (
        <Editor
          key={editing.id ? entryKey(editing) : 'new'}
          entry={editing}
          isNew={!editing.id}
          categories={view.categories}
          onSave={(draft) => save(editing, draft)}
          onDelete={() => void removeEdited(editing)}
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
      {dialog === 'notifications' && <NotificationDialog planner={planner} onClose={() => setDialog(null)} />}
      {dialog === 'invites' && <InviteDialog onClose={() => setDialog(null)} />}
      {dialog === 'account' && <AccountDialog onClose={() => setDialog(null)} onDeleted={onSignedOut} />}
      {dialog === 'search' && <SearchDialog categories={view.categories} onPick={show} onClose={() => setDialog(null)} />}
      {dialog === 'filter' && (
        <FilterDialog categories={view.categories} entries={counted} hidden={hidden} onHide={setHidden} onManage={() => setDialog('categories')} onClose={() => setDialog(null)} />
      )}
      {dialog === 'trash' && <TrashDialog planner={planner} onClose={() => setDialog(null)} />}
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
